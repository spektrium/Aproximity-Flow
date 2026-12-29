package engine

import (
	"aproximity.dev/flow/internal/compiler"
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const SourceSQL = compiler.SourceSQL

func WithGitSource(ctx context.Context, source string) context.Context {
	return compiler.WithGitSource(ctx, source)
}

func GitSource(ctx context.Context) string {
	return compiler.GitSource(ctx)
}

func (s *Store) resolveSource(ctx context.Context, project uuid.UUID, ref string, meta *RunMeta) (string, string, error) {
	err := s.Pool.QueryRow(ctx, `SELECT `+SourceSQL+` FROM repositories r WHERE project_id=$1 AND integration_id IS NOT NULL`, project).Scan(&meta.GitSource)
	if err != nil && (!errors.Is(err, pgx.ErrNoRows) || s.Checkout != nil) {
		return "", "", ErrRefUnresolved
	}
	return s.Resolve(WithGitSource(ctx, meta.GitSource), project, ref)
}

func matchSource(ctx context.Context, tx pgx.Tx, project uuid.UUID, source, clone string) error {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `SELECT r.id FROM repositories r JOIN git_integrations i ON i.id=r.integration_id
 WHERE r.project_id=$1 AND `+SourceSQL+`=$2 AND r.clone_url=$3 AND r.removed_at IS NULL AND NOT r.archived AND i.status='active'
 FOR SHARE OF r,i`, project, source, clone).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrConflict
	}
	return err
}
