package artifacts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/identity"
)

const cacheQuota = 128 << 20

func (s *Store) cacheKeep() time.Duration {
	if s.CacheKeep > 0 {
		return s.CacheKeep
	}
	return 7 * 24 * time.Hour
}

// PutCache publishes a mutable name by replacing its pointer after storing a new immutable blob.
func (s *Store) PutCache(ctx context.Context, actor, projectID uuid.UUID, name, sum string, body []byte) error {
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !project.Allows(identity.PermPipelineWrite) {
		return identity.ErrForbidden
	}
	if s.Root == nil {
		return ErrUnavailable
	}
	if !cacheName(name) || len(body) == 0 || len(body) > MaxFile || sha256.Sum256(body) != parseSHA(sum) {
		return ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, privateTimeout)
	defer cancel()
	id := uuid.New()
	backend := s.backend()
	physical := s.privateBackend(backend)
	if physical == nil {
		return ErrUnavailable
	}
	if _, err := s.Pool.Exec(ctx, `INSERT INTO storage_blob_reap (backend,object_key,delete_after)
		VALUES ($1,$2,clock_timestamp()+interval '1 hour')`, backend, id.String()); err != nil {
		return err
	}
	n, digest, err := physical.Put(ctx, id.String(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	if n != int64(len(body)) || digest != sum {
		return ErrUnavailable
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var projectLock uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM projects WHERE id=$1 FOR NO KEY UPDATE`, projectID).Scan(&projectLock); err != nil {
		return err
	}
	var remaining int64
	if err := tx.QueryRow(ctx, `SELECT coalesce(sum(bytes),0) FROM caches WHERE project_id=$1 AND name<>$2`, projectLock, name).Scan(&remaining); err != nil {
		return err
	}
	if remaining+n > cacheQuota {
		return ErrTooLarge
	}
	var oldID uuid.UUID
	var oldBackend, oldKey string
	err = tx.QueryRow(ctx, `SELECT id,backend,coalesce(nullif(object_key,''),id::text) FROM caches WHERE project_id=$1 AND name=$2 FOR UPDATE`, projectID, name).Scan(&oldID, &oldBackend, &oldKey)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if oldID != uuid.Nil {
		if _, err := tx.Exec(ctx, `INSERT INTO storage_blob_reap (backend,object_key,delete_after)
			VALUES ($1,$2,clock_timestamp()+interval '10 minutes') ON CONFLICT DO NOTHING`, oldBackend, oldKey); err != nil {
			return err
		}
	}
	deleted, err := tx.Exec(ctx, `DELETE FROM storage_blob_reap WHERE backend=$1 AND object_key=$2 AND claim_until IS NULL
		AND delete_after>clock_timestamp()`, backend, id.String())
	if err != nil {
		return err
	}
	if deleted.RowsAffected() != 1 {
		return ErrConflict
	}
	_, err = tx.Exec(ctx, `INSERT INTO caches (id,project_id,name,bytes,sha256,created_at,backend,expires_at,object_key)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (project_id,name) DO UPDATE SET id=EXCLUDED.id,bytes=EXCLUDED.bytes,sha256=EXCLUDED.sha256,
			created_at=EXCLUDED.created_at,backend=EXCLUDED.backend,expires_at=EXCLUDED.expires_at,object_key=EXCLUDED.object_key`,
		id, projectID, name, n, sum, s.now(), backend, s.now().Add(s.cacheKeep()), id.String())
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) OpenCache(ctx context.Context, actor, projectID uuid.UUID, name string) (Cache, io.ReadCloser, error) {
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return Cache{}, nil, err
	}
	if !project.Allows(identity.PermArtifactRead) {
		return Cache{}, nil, identity.ErrForbidden
	}
	var item Cache
	var key, backend string
	err = s.Pool.QueryRow(ctx, `SELECT coalesce(nullif(object_key,''),id::text),name,bytes,sha256,backend FROM caches
		WHERE project_id=$1 AND name=$2 AND expires_at>$3`, projectID, name, s.now()).Scan(&key, &item.Name, &item.Bytes, &item.SHA256, &backend)
	if errors.Is(err, pgx.ErrNoRows) {
		return Cache{}, nil, ErrNotFound
	}
	if err != nil {
		return Cache{}, nil, err
	}
	physical := s.privateBackend(backend)
	if physical == nil {
		return Cache{}, nil, ErrUnavailable
	}
	body, err := physical.Open(ctx, key)
	if err != nil {
		return Cache{}, nil, ErrNotFound
	}
	body, err = verifyStored(body, File{SHA256: item.SHA256, Bytes: item.Bytes})
	if err != nil {
		return Cache{}, nil, err
	}
	return item, body, nil
}
