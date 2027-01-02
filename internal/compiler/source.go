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

// A catalog write requires a generation captured before the first remote read.
// xmin is an opaque compare-and-swap token, never an ordering of commits.
type catalogKey struct{}
type catalogPin struct{ revision, integration, branch, sha string }

func (s *Store) withProject(ctx context.Context, project uuid.UUID, fn func(*Store) error) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var id uuid.UUID
		if err := tx.QueryRow(ctx, "SELECT id FROM projects WHERE id=$1 FOR NO KEY UPDATE", project).Scan(&id); err != nil {
			return err
		}
		scoped := *s
		scoped.gitTx = tx
		return fn(&scoped)
	})
}

func (s *Store) withSource(ctx context.Context, project uuid.UUID, sha string, fn func(*Store) error) error {
	pin, ok := ctx.Value(catalogKey{}).(catalogPin)
	if !ok || GitSource(ctx) == "" || sha == "" || pin.sha != sha {
		return identity.ErrConflict
	}
	return s.withProject(ctx, project, func(st *Store) error {
		var id uuid.UUID
		err := st.gitTx.QueryRow(ctx, `SELECT r.id FROM repositories r JOIN git_integrations i ON i.id=r.integration_id
 WHERE r.project_id=$1 AND `+SourceSQL+`=$2 AND r.removed_at IS NULL AND NOT r.archived AND i.status='active'
 AND r.xmin::text=$3 AND i.xmin::text=$4 AND r.default_branch=$5
 FOR UPDATE OF r FOR SHARE OF i`, project, GitSource(ctx), pin.revision, pin.integration, pin.branch).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return identity.ErrConflict
		}
		if err != nil {
			return err
		}
		// Advance the token even for an empty discovery.
		if _, err = st.gitTx.Exec(ctx, "UPDATE repositories SET updated_at=$2 WHERE id=$1", id, s.now()); err != nil {
			return err
		}
		return fn(st)
	})
}
