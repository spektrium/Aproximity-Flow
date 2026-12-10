package artifacts

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Sweep moves expired metadata into a durable deletion queue and drains a bounded batch.
func (s *Store) Sweep(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, `WITH expired AS (
		SELECT id FROM caches WHERE expires_at<=$1 ORDER BY expires_at LIMIT 100 FOR UPDATE SKIP LOCKED
	), removed AS (
		DELETE FROM caches c USING expired WHERE c.id=expired.id RETURNING c.backend,coalesce(nullif(c.object_key,''),c.id::text) AS key
	)
	INSERT INTO storage_blob_reap (backend,object_key,delete_after) SELECT backend,key,$1 FROM removed
	ON CONFLICT DO NOTHING`, s.now())
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `WITH expired AS (
		SELECT a.id FROM artifacts a JOIN job_runs j ON j.id=a.job_id JOIN pipeline_runs p ON p.id=j.pipeline_id
		WHERE a.expires_at<=$1 AND p.finished_at IS NOT NULL ORDER BY a.expires_at
		LIMIT 100 FOR UPDATE OF a SKIP LOCKED FOR SHARE OF p SKIP LOCKED
	), removed AS (
		DELETE FROM artifacts a USING expired WHERE a.id=expired.id
		RETURNING a.backend,CASE WHEN a.backend='s3' THEN coalesce(nullif(a.object_key,''),a.id::text) ELSE a.id::text END AS key
	)
	INSERT INTO storage_blob_reap (backend,object_key,delete_after) SELECT backend,key,$1 FROM removed
	ON CONFLICT DO NOTHING`, s.now())
	if err != nil {
		return err
	}
	for range 50 {
		var backend, key string
		var claim time.Time
		err = s.Pool.QueryRow(ctx, `WITH candidate AS (
			SELECT backend,object_key FROM storage_blob_reap WHERE delete_after<=clock_timestamp()
			AND (claim_until IS NULL OR claim_until<clock_timestamp())
			ORDER BY delete_after LIMIT 1 FOR UPDATE SKIP LOCKED
		)
		UPDATE storage_blob_reap r SET claim_until=clock_timestamp()+interval '10 minutes'
		FROM candidate c WHERE r.backend=c.backend AND r.object_key=c.object_key
		RETURNING r.backend,r.object_key,r.claim_until`).Scan(&backend, &key, &claim)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		physical := s.privateBackend(backend)
		if physical == nil {
			return ErrUnavailable
		}
		if err := physical.Delete(ctx, key); err != nil {
			return err
		}
		if _, err := s.Pool.Exec(ctx, `DELETE FROM storage_blob_reap WHERE backend=$1 AND object_key=$2 AND claim_until=$3`, backend, key, claim); err != nil {
			return err
		}
	}
	return nil
}
