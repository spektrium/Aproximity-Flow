package engine

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/identity"
)

const (
	ProtocolVersion = 1
	EnrollmentTTL   = 15 * time.Minute
	CredentialTTL   = 24 * time.Hour
	HeartbeatTTL    = 45 * time.Second
)

// CreateEnrollment stores an offline runner and a one-time enrollment token.
func (s *Store) CreateEnrollment(ctx context.Context, actor, orgID uuid.UUID, name string, tags []string, concurrency int, protected bool, requestID string) (Runner, string, time.Time, error) {
	if err := s.orgAdmin(ctx, actor, orgID); err != nil {
		return Runner{}, "", time.Time{}, err
	}
	if concurrency < 1 || concurrency > 20 || name == "" || len(name) > 80 {
		return Runner{}, "", time.Time{}, ErrInvalid
	}
	token, err := identity.RandomToken(32)
	if err != nil {
		return Runner{}, "", time.Time{}, err
	}
	now := s.now()
	expires := now.Add(EnrollmentTTL)
	runner := Runner{ID: uuid.New(), Organization: orgID, Name: name, Tags: nonNil(tags), Concurrency: concurrency, Status: "offline", Executor: "docker", Protected: protected}
	rawTags, _ := json.Marshal(runner.Tags)
	err = s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO runners (id, organization_id, name, tags, concurrency, status, executor, protected, draining, created_at)
			VALUES ($1, $2, $3, $4::jsonb, $5, 'offline', 'docker', $6, false, $7)`,
			runner.ID, orgID, name, string(rawTags), concurrency, protected, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO runner_enrollments (id, runner_id, token_hash, expires_at, created_at)
			VALUES ($1, $2, $3, $4, $5)`, uuid.New(), runner.ID, identity.TokenHash(token), expires, now); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "runner.enrollment.create", runner.ID.String(), requestID, now)
	})
	if err != nil {
		return Runner{}, "", time.Time{}, err
	}
	return runner, token, expires, nil
}

// Enroll exchanges a live enrollment token for a credential. A second use is rejected.
func (s *Store) Enroll(ctx context.Context, enrollmentToken, version string, protocol int) (string, Runner, error) {
	if protocol != ProtocolVersion {
		return "", Runner{}, ErrUnsupported
	}
	if enrollmentToken == "" {
		return "", Runner{}, ErrUnauthenticated
	}
	credential, err := identity.RandomToken(32)
	if err != nil {
		return "", Runner{}, err
	}
	var runner Runner
	err = s.tx(ctx, func(tx pgx.Tx) error {
		var enrollmentID, runnerID uuid.UUID
		var expires time.Time
		var consumed *time.Time
		err := tx.QueryRow(ctx, `
			SELECT id, runner_id, expires_at, consumed_at FROM runner_enrollments
			WHERE token_hash = $1 FOR UPDATE`, identity.TokenHash(enrollmentToken)).Scan(&enrollmentID, &runnerID, &expires, &consumed)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrUnauthenticated
		}
		if err != nil {
			return err
		}
		now := s.now()
		if consumed != nil || !expires.After(now) {
			return ErrConflict
		}
		if _, err := tx.Exec(ctx, `UPDATE runner_enrollments SET consumed_at = $2 WHERE id = $1`, enrollmentID, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM runner_credentials WHERE runner_id = $1`, runnerID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO runner_credentials (runner_id, token_hash, expires_at, created_at)
			VALUES ($1, $2, $3, $4)`, runnerID, identity.TokenHash(credential), now.Add(CredentialTTL), now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE runners SET status = 'online', version = $2, last_heartbeat = $3 WHERE id = $1 AND status <> 'revoked'`, runnerID, version, now); err != nil {
			return err
		}
		loaded, err := s.runnerByID(ctx, tx, runnerID)
		if err != nil {
			return err
		}
		runner = loaded
		return nil
	})
	if err != nil {
		return "", Runner{}, err
	}
	return credential, runner, nil
}

// Heartbeat records that the runner is connected and negotiates the protocol.
func (s *Store) Heartbeat(ctx context.Context, token, version string, protocol int) error {
	if protocol != ProtocolVersion {
		return ErrUnsupported
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		runner, err := s.runner(ctx, tx, token)
		if err != nil {
			return err
		}
		if runner.Status == "revoked" {
			return ErrForbidden
		}
		now := s.now()
		status := runner.Status
		if status == "offline" {
			status = "online"
		}
		if _, err := tx.Exec(ctx, `UPDATE runners SET last_heartbeat = $2, version = $3, status = $4 WHERE id = $1`, runner.ID, now, version, status); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE runner_credentials SET expires_at = $2 WHERE runner_id = $1 AND expires_at IS NOT NULL`, runner.ID, now.Add(CredentialTTL))
		return err
	})
}

// Sweep marks runners offline when their heartbeat is stale and loses their leases.
func (s *Store) Sweep(ctx context.Context) (int, error) {
	var count int
	err := s.tx(ctx, func(tx pgx.Tx) error {
		now := s.now()
		rows, err := tx.Query(ctx, `
			SELECT id FROM runners
			WHERE status = 'online' AND last_heartbeat IS NOT NULL AND last_heartbeat < $1
			FOR UPDATE`, now.Add(-HeartbeatTTL))
		if err != nil {
			return err
		}
		defer rows.Close()
		var ids []uuid.UUID
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, id := range ids {
			if _, err := tx.Exec(ctx, `UPDATE runners SET status = 'offline' WHERE id = $1`, id); err != nil {
				return err
			}
			if err := s.loseRunner(ctx, tx, id, now); err != nil {
				return err
			}
			count++
		}
		return nil
	})
	return count, err
}

// Reenroll replaces any outstanding enrollment token. The new token is shown once.
func (s *Store) Reenroll(ctx context.Context, actor, runnerID uuid.UUID, requestID string) (string, time.Time, error) {
	var orgID uuid.UUID
	var status string
	err := s.Pool.QueryRow(ctx, `SELECT organization_id, status FROM runners WHERE id = $1`, runnerID).Scan(&orgID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", time.Time{}, ErrNotFound
	}
	if err != nil {
		return "", time.Time{}, err
	}
	if status == "revoked" {
		return "", time.Time{}, ErrConflict
	}
	if err := s.orgAdmin(ctx, actor, orgID); err != nil {
		return "", time.Time{}, err
	}
	token, err := identity.RandomToken(32)
	if err != nil {
		return "", time.Time{}, err
	}
	now := s.now()
	expires := now.Add(EnrollmentTTL)
	err = s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE runner_enrollments SET consumed_at = $2 WHERE runner_id = $1 AND consumed_at IS NULL`, runnerID, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO runner_enrollments (id, runner_id, token_hash, expires_at, created_at)
			VALUES ($1, $2, $3, $4, $5)`, uuid.New(), runnerID, identity.TokenHash(token), expires, now); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "runner.enrollment.create", runnerID.String(), requestID, now)
	})
	return token, expires, err
}

// ListRunners returns the organization's runners.
func (s *Store) ListRunners(ctx context.Context, actor, orgID uuid.UUID) ([]Runner, error) {
	if err := s.orgReader(ctx, actor, orgID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, runnerRecordsSQL+` WHERE r.organization_id = $1 ORDER BY r.name`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Runner
	for rows.Next() {
		runner, err := scanRunner(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, runner)
	}
	if items == nil {
		items = []Runner{}
	}
	return items, rows.Err()
}

// Pause stops a runner from taking work.
func (s *Store) Pause(ctx context.Context, actor, runnerID uuid.UUID, requestID string) error {
	return s.setRunner(ctx, actor, runnerID, requestID, "runner.pause", `UPDATE runners SET status = 'paused', draining = false WHERE id = $1 AND status <> 'revoked'`)
}

// Resume lets a paused or offline runner take work again.
func (s *Store) Resume(ctx context.Context, actor, runnerID uuid.UUID, requestID string) error {
	return s.setRunner(ctx, actor, runnerID, requestID, "runner.resume", `UPDATE runners SET status = 'online', draining = false WHERE id = $1 AND status <> 'revoked'`)
}

// Drain keeps current leases and refuses new ones.
func (s *Store) Drain(ctx context.Context, actor, runnerID uuid.UUID, requestID string) error {
	return s.setRunner(ctx, actor, runnerID, requestID, "runner.drain", `UPDATE runners SET draining = true WHERE id = $1 AND status = 'online'`)
}

// Revoke removes the credential and loses active leases.
func (s *Store) Revoke(ctx context.Context, actor, runnerID uuid.UUID, requestID string) error {
	var orgID uuid.UUID
	err := s.Pool.QueryRow(ctx, `SELECT organization_id FROM runners WHERE id = $1`, runnerID).Scan(&orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := s.orgAdmin(ctx, actor, orgID); err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		now := s.now()
		tag, err := tx.Exec(ctx, `UPDATE runners SET status = 'revoked', draining = false WHERE id = $1`, runnerID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrNotFound
		}
		if _, err := tx.Exec(ctx, `DELETE FROM runner_credentials WHERE runner_id = $1`, runnerID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE runner_enrollments SET consumed_at = coalesce(consumed_at, $2) WHERE runner_id = $1`, runnerID, now); err != nil {
			return err
		}
		if err := s.loseRunner(ctx, tx, runnerID, now); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "runner.revoke", runnerID.String(), requestID, now)
	})
}

func (s *Store) loseRunner(ctx context.Context, tx pgx.Tx, runnerID uuid.UUID, now time.Time) error {
	rows, err := tx.Query(ctx, `
		SELECT a.id FROM job_attempts a
		JOIN leases l ON l.attempt_id = a.id
		WHERE l.runner_id = $1 AND l.released_at IS NULL AND a.status IN ('leased', 'running')
		FOR UPDATE OF a`, runnerID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		attempt, err := s.attempt(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := s.lose(ctx, tx, attempt, now); err != nil && !errors.Is(err, ErrStale) {
			return err
		}
	}
	return nil
}

func (s *Store) setRunner(ctx context.Context, actor, runnerID uuid.UUID, requestID, action, query string) error {
	var orgID uuid.UUID
	err := s.Pool.QueryRow(ctx, `SELECT organization_id FROM runners WHERE id = $1`, runnerID).Scan(&orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := s.orgAdmin(ctx, actor, orgID); err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, query, runnerID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrConflict
		}
		return s.audit(ctx, tx, actor, action, runnerID.String(), requestID, s.now())
	})
}

func (s *Store) orgAdmin(ctx context.Context, actor, orgID uuid.UUID) error {
	var role string
	err := s.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE organization_id = $1 AND user_id = $2`, orgID, actor).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !identity.CanManageOrgMembers(role) {
		return identity.ErrForbidden
	}
	return nil
}

func (s *Store) orgReader(ctx context.Context, actor, orgID uuid.UUID) error {
	var role string
	err := s.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE organization_id = $1 AND user_id = $2`, orgID, actor).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

const runnerRecordsSQL = `
	SELECT r.id, r.organization_id, r.name, r.tags, r.concurrency, r.status, r.version, r.executor, r.protected, r.draining, r.last_heartbeat,
	       coalesce(r.last_heartbeat > c.created_at, false)
	FROM runners r LEFT JOIN runner_credentials c ON c.runner_id = r.id`

func (s *Store) runnerByID(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Runner, error) {
	return scanRunner(tx.QueryRow(ctx, runnerRecordsSQL+` WHERE r.id = $1`, id))
}

type runnerScanner interface {
	Scan(dest ...any) error
}

func scanRunner(row runnerScanner) (Runner, error) {
	var runner Runner
	var tags []byte
	err := row.Scan(&runner.ID, &runner.Organization, &runner.Name, &tags, &runner.Concurrency, &runner.Status, &runner.Version, &runner.Executor, &runner.Protected, &runner.Draining, &runner.LastHeartbeat, &runner.HeartbeatReceived)
	if errors.Is(err, pgx.ErrNoRows) {
		return Runner{}, ErrNotFound
	}
	if err != nil {
		return Runner{}, err
	}
	if err := json.Unmarshal(tags, &runner.Tags); err != nil {
		return Runner{}, err
	}
	return runner, nil
}
