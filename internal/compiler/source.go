package compiler

import (
	"context"
	"errors"

	"aproximity.dev/flow/internal/identity"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// SourceSQL is evaluated with alias r. Using the activation UUID (legacy binding UUID)
// prevents a delete/reimport of the same pair from reviving an old grant.
const SourceSQL = "(coalesce(r.source_epoch,r.id)::text || '/' || r.integration_id::text || '/' || r.external_id)"

type sourceKey struct{}

func WithGitSource(ctx context.Context, source string) context.Context {
	return context.WithValue(ctx, sourceKey{}, source)
}

func GitSource(ctx context.Context) string {
	source, _ := ctx.Value(sourceKey{}).(string)
	return source
}

type definitionWriter interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func (s *Store) writer() definitionWriter {
	if s.gitTx != nil {
		return s.gitTx
	}
	return s.Pool
}

// The remote read has already finished. Pin all writes, including missing
// files and schedule changes, to that activation in one short transaction.
func (s *Store) withSource(ctx context.Context, project uuid.UUID, fn func(*Store) error) error {
	source := GitSource(ctx)
	if source == "" {
		return fn(s)
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var id uuid.UUID
		err := tx.QueryRow(ctx, `SELECT r.id FROM repositories r JOIN git_integrations i ON i.id=r.integration_id
 WHERE r.project_id=$1 AND `+SourceSQL+`=$2 AND r.removed_at IS NULL AND NOT r.archived AND i.status='active'
 FOR SHARE OF r,i`, project, source).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return identity.ErrConflict
		}
		if err != nil {
			return err
		}
		scoped := *s
		scoped.gitTx = tx
		return fn(&scoped)
	})
}
