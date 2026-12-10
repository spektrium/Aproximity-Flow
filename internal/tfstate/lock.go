package tfstate

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/identity"
)

func lockID(payload []byte) (uuid.UUID, error) {
	var lock struct{ ID uuid.UUID }
	if err := json.Unmarshal(payload, &lock); err != nil || lock.ID == uuid.Nil {
		return uuid.Nil, ErrInvalid
	}
	return lock.ID, nil
}

func (s *Store) Lock(ctx context.Context, c Credential, payload []byte, request string) error {
	id, err := lockID(payload)
	if err != nil {
		return err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	cur, err := lockRow(ctx, tx, c.State)
	if err != nil {
		return err
	}
	if err := liveWriter(ctx, tx, c); err != nil {
		return err
	}
	if cur.lockID != nil {
		return cur.checkLock(c.ID, id.String())
	}
	var stalePlan bool
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM infrastructure_state_credentials c
		JOIN infrastructure_plan_consumers p ON p.attempt_id=c.attempt_id
		JOIN infrastructure_states s ON s.id=c.state_id
		WHERE c.id=$1 AND (p.state_id<>s.id OR p.state_version IS DISTINCT FROM s.current_id
			OR p.state_lineage IS DISTINCT FROM s.lineage OR p.state_serial IS DISTINCT FROM s.serial))`, c.ID).Scan(&stalePlan)
	if err != nil {
		return err
	}
	if stalePlan {
		return ErrConflict
	}
	tag, err := tx.Exec(ctx, `INSERT INTO infrastructure_state_lock_ids (state_id,lock_id)
		VALUES ($1,$2) ON CONFLICT DO NOTHING`, c.State, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrConflict
	}
	_, err = tx.Exec(ctx, `UPDATE infrastructure_states SET lock_id=$2,lock_credential_id=$3,lock_payload=$4
		WHERE id=$1`, c.State, id.String(), c.ID, json.RawMessage(payload))
	if err != nil {
		return err
	}
	if err := audit(ctx, tx, c.Actor, c.State, "lock", request); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) Unlock(ctx context.Context, c Credential, payload []byte, request string) error {
	id, err := lockID(payload)
	if err != nil {
		return err
	}
	return s.clearLock(ctx, c, id.String(), false, request)
}

func (s *Store) ForceUnlock(ctx context.Context, actor, project uuid.UUID, name string, lock uuid.UUID, request string) error {
	if err := s.project(ctx, actor, project, identity.PermStateForceUnlock); err != nil {
		return err
	}
	state, err := lookup(ctx, s.Pool, project, name)
	if err != nil {
		return err
	}
	return s.clearLock(ctx, Credential{State: state, Actor: actor}, lock.String(), true, request)
}

func (s *Store) clearLock(ctx context.Context, c Credential, id string, force bool, request string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	cur, err := lockRow(ctx, tx, c.State)
	if err != nil {
		return err
	}
	action := "unlock"
	if force {
		if cur.lockID == nil || *cur.lockID != id {
			return ErrConflict
		}
		action = "force_unlock"
	} else {
		if err := liveWriter(ctx, tx, c); err != nil {
			return err
		}
		if err := cur.checkLock(c.ID, id); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `UPDATE infrastructure_states SET lock_id=NULL,lock_credential_id=NULL,lock_payload=NULL
		WHERE id=$1`, c.State)
	if err != nil {
		return err
	}
	if err := audit(ctx, tx, c.Actor, c.State, action, request); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) Delete(ctx context.Context, c Credential, lockID, request string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	cur, err := lockRow(ctx, tx, c.State)
	if err != nil {
		return err
	}
	if err := liveWriter(ctx, tx, c); err != nil {
		return err
	}
	if err := cur.checkLock(c.ID, lockID); err != nil {
		return err
	}
	if cur.version == nil {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE infrastructure_states SET current_id=NULL WHERE id=$1`, c.State); err != nil {
		return err
	}
	if err := audit(ctx, tx, c.Actor, c.State, "delete", request); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) Revoke(ctx context.Context, actor, project uuid.UUID, name string, credential uuid.UUID, request string) error {
	if err := s.project(ctx, actor, project, identity.PermStateManage); err != nil {
		return err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	state, err := lookup(ctx, tx, project, name)
	if err != nil {
		return err
	}
	if _, err := lockRow(ctx, tx, state); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE infrastructure_state_credentials SET revoked_at=clock_timestamp() WHERE id=$1 AND state_id=$2 AND revoked_at IS NULL`, credential, state)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return identity.ErrNotFound
	}
	if err := audit(ctx, tx, actor, state, "credential.revoke", request); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Sweep recovers interrupted publications, leaving committed history intact.
func (s *Store) Sweep(ctx context.Context) error {
	for range 50 {
		err := s.sweepOne(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			break
		}
		if err != nil {
			return err
		}
	}
	_, err := s.Pool.Exec(ctx, `DELETE FROM infrastructure_state_credentials WHERE id IN
		(SELECT id FROM infrastructure_state_credentials WHERE expires_at<now() LIMIT 1000)`)
	return err
}

func (s *Store) sweepOne(ctx context.Context) error {
	var id uuid.UUID
	var backend string
	var claim time.Time
	err := s.Pool.QueryRow(ctx, `WITH candidate AS (
		SELECT v.id FROM infrastructure_state_versions v JOIN infrastructure_states st ON st.id=v.state_id
		WHERE st.current_id IS DISTINCT FROM v.id
		  AND (v.cleanup_claim_until IS NULL OR v.cleanup_claim_until<clock_timestamp())
		  AND ((v.published_at IS NULL AND v.created_at<clock_timestamp()-interval '1 hour')
		       OR (v.published_at<$1
		           AND (SELECT count(*) FROM infrastructure_state_versions newer WHERE newer.state_id=v.state_id
		               AND (newer.published_at,newer.id)>(v.published_at,v.id))>=20
		           AND NOT EXISTS (
		               SELECT FROM infrastructure_plan_origins p
		               JOIN job_attempts a ON a.id=p.attempt_id JOIN job_runs j ON j.id=a.job_id
		               JOIN pipeline_runs r ON r.id=j.pipeline_id WHERE p.state_version=v.id AND r.finished_at IS NULL)))
		ORDER BY v.created_at LIMIT 1 FOR UPDATE OF st,v SKIP LOCKED
	)
	UPDATE infrastructure_state_versions v SET cleanup_claim_until=clock_timestamp()+interval '10 minutes'
	FROM candidate WHERE v.id=candidate.id RETURNING v.id,v.backend,v.cleanup_claim_until`,
		time.Now().UTC().Add(-s.historyKeep())).Scan(&id, &backend, &claim)
	if err != nil {
		return err
	}
	b := s.storage(backend)
	if b == nil {
		return ErrUnavailable
	}
	deleteCtx, cancel := context.WithTimeout(ctx, blobTimeout)
	err = b.Delete(deleteCtx, objectKey(id))
	cancel()
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `DELETE FROM infrastructure_state_versions
		WHERE id=$1 AND cleanup_claim_until=$2`, id, claim)
	return err
}

func (s *Store) historyKeep() time.Duration {
	if s.HistoryKeep > 0 {
		return s.HistoryKeep
	}
	return 90 * 24 * time.Hour
}

// Archive changes state availability without deleting its current version or history.
func (s *Store) Archive(ctx context.Context, actor, project uuid.UUID, name string, archive bool, request string) error {
	if err := s.project(ctx, actor, project, identity.PermStateManage); err != nil {
		return err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	id, err := lookup(ctx, tx, project, name)
	if err != nil {
		return err
	}
	cur, err := lockRow(ctx, tx, id)
	if err != nil {
		return err
	}
	if cur.lockID != nil {
		return &Locked{Payload: cur.payload}
	}
	if (cur.archived != nil) == archive {
		return nil
	}
	action := "unarchive"
	if archive {
		action = "archive"
		if _, err := tx.Exec(ctx, `UPDATE infrastructure_state_credentials SET revoked_at=clock_timestamp()
			WHERE state_id=$1 AND revoked_at IS NULL`, id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE infrastructure_states SET archived_at=CASE WHEN $2 THEN clock_timestamp() ELSE NULL END WHERE id=$1`,
		id, archive); err != nil {
		return err
	}
	if err := audit(ctx, tx, actor, id, action, request); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
