package health

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"aproximity.dev/flow/internal/platform/db/sqlc"
)

// PGStore is the PostgreSQL readiness adapter.
type PGStore struct {
	pool *pgxpool.Pool
	q    *sqlc.Queries
}

// NewPGStore binds readiness checks to a pool.
func NewPGStore(pool *pgxpool.Pool) *PGStore {
	return &PGStore{pool: pool, q: sqlc.New(pool)}
}

// Ping checks that the pool can reach PostgreSQL.
func (s *PGStore) Ping(ctx context.Context) error {
	if s == nil || s.pool == nil {
		return errors.New("database pool is not configured")
	}
	return s.pool.Ping(ctx)
}

// SchemaPhase returns the applied platform schema phase.
func (s *PGStore) SchemaPhase(ctx context.Context) (string, error) {
	if s == nil || s.q == nil {
		return "", errors.New("database pool is not configured")
	}
	row, err := s.q.GetPlatformMeta(ctx)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", errors.New("platform metadata is missing")
		}
		return "", err
	}
	return row.SchemaPhase, nil
}
