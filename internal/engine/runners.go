package engine

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/runnerauth"
)

const (
	ProtocolVersion        = 1
	CurrentProtocolVersion = 2
	// ModuleABIMax is the highest module ABI this server can ask a runner to advertise.
	ModuleABIMax  = 3
	EnrollmentTTL = 15 * time.Minute
	CredentialTTL = 24 * time.Hour
	HeartbeatTTL  = 45 * time.Second
)

func (s *Store) heartbeatFor() time.Duration {
	if s.HeartbeatFor > 0 {
		return s.HeartbeatFor
	}
	return HeartbeatTTL
}

func (s *Store) heartbeatEvery() time.Duration {
	if s.HeartbeatEvery > 0 {
		return s.HeartbeatEvery
	}
	return 10 * time.Second
}

// CreateEnrollment stores an offline runner and a one-time enrollment token.
func (s *Store) CreateEnrollment(ctx context.Context, actor, orgID uuid.UUID, name string, tags []string, concurrency int, protected bool, requestID string) (Runner, string, time.Time, error) {
	return s.CreateEnrollmentForEndpoint(ctx, actor, orgID, name, tags, concurrency, protected, requestID, "")
}

func (s *Store) CreateEnrollmentForEndpoint(ctx context.Context, actor, orgID uuid.UUID, name string, tags []string, concurrency int, protected bool, requestID, endpoint string) (Runner, string, time.Time, error) {
	if err := s.runnerWriteAccess(ctx, actor, orgID, requestID); err != nil {
		return Runner{}, "", time.Time{}, err
	}
	if concurrency != 1 || name == "" || len(name) > 80 {
		return Runner{}, "", time.Time{}, ErrInvalid
	}
	token, err := identity.RandomToken(32)
	if err != nil {
		return Runner{}, "", time.Time{}, err
	}
	now := s.now()
	expires := now.Add(EnrollmentTTL)
	runner := Runner{ID: uuid.New(), Organization: orgID, Name: name, Tags: nonNil(tags), Concurrency: concurrency, Status: "offline", Executor: "docker", Protected: protected, ServerEndpoint: endpoint}
	rawTags, _ := json.Marshal(runner.Tags)
	err = s.runnerMutation(ctx, actor, orgID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO runners (id, organization_id, name, tags, concurrency, status, executor, protected, draining, created_at, server_endpoint)
			VALUES ($1, $2, $3, $4::jsonb, $5, 'offline', 'docker', $6, false, $7, $8)`,
			runner.ID, orgID, name, string(rawTags), concurrency, protected, now, endpoint); err != nil {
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

// Enroll exchanges a live enrollment token using the legacy protocol.
func (s *Store) Enroll(ctx context.Context, enrollmentToken, version string, protocol int) (string, Runner, error) {
	return s.EnrollWithProof(ctx, enrollmentToken, version, protocol, uuid.Nil, "")
}

// EnrollWithProof can replay a committed enrollment during the original token's lifetime.
func (s *Store) EnrollWithProof(ctx context.Context, token, version string, protocol int, requestID uuid.UUID, proof string) (string, Runner, error) {
	var credential string
	var err error
	switch protocol {
	case ProtocolVersion:
		if requestID != uuid.Nil || proof != "" {
			return "", Runner{}, ErrInvalid
		}
		credential, err = identity.RandomToken(32)
	case CurrentProtocolVersion:
		key, decodeErr := base64.RawURLEncoding.DecodeString(proof)
		if requestID == uuid.Nil || decodeErr != nil || len(key) != 32 {
			return "", Runner{}, ErrInvalid
		}
		mac := hmac.New(sha256.New, []byte(token))
		mac.Write([]byte("aproximity-runner-enrollment-v2"))
		mac.Write(requestID[:])
		mac.Write(key)
		credential = base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	default:
		return "", Runner{}, ErrUnsupported
	}
	if token == "" {
		return "", Runner{}, ErrUnauthenticated
	}
	if err != nil {
		return "", Runner{}, err
	}
	var runner Runner
	err = s.tx(ctx, func(tx pgx.Tx) error {
		tokenHash := identity.TokenHash(token)
		var runnerID uuid.UUID
		var status string
		err := tx.QueryRow(ctx, `SELECT r.id, r.status FROM runners r JOIN runner_enrollments e ON e.runner_id = r.id
			WHERE e.token_hash = $1 FOR UPDATE OF r`, tokenHash).Scan(&runnerID, &status)
		if errors.Is(err, pgx.ErrNoRows) || status == "revoked" {
			return ErrUnauthenticated
		}
		if err != nil {
			return err
		}
		var enrollmentID uuid.UUID
		var expires time.Time
		var consumed *time.Time
		var previousRequest *uuid.UUID
		err = tx.QueryRow(ctx, `SELECT id, expires_at, consumed_at, registration_request_id FROM runner_enrollments
			WHERE token_hash = $1 FOR UPDATE`, tokenHash).Scan(&enrollmentID, &expires, &consumed, &previousRequest)
		if err != nil {
			return err
		}
		now := s.now()
		if !expires.After(now) {
			return ErrConflict
		}
		credentialHash := identity.TokenHash(credential)
		if consumed != nil {
			var currentHash string
			err = tx.QueryRow(ctx, `SELECT token_hash FROM runner_credentials WHERE runner_id = $1`, runnerID).Scan(&currentHash)
			if errors.Is(err, pgx.ErrNoRows) || previousRequest == nil || *previousRequest != requestID || !hmac.Equal([]byte(currentHash), []byte(credentialHash)) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
			runner, err = s.runnerByID(ctx, tx, runnerID)
			return err
		}
		busy, err := s.runnerHasLease(ctx, tx, runnerID, now)
		if err != nil {
			return err
		}
		if busy {
			return ErrConflict
		}
		var claimID *uuid.UUID
		var credentialExpiry, lastHeartbeat *time.Time
		switch protocol {
		case ProtocolVersion:
			until := now.Add(CredentialTTL)
			credentialExpiry, lastHeartbeat = &until, &now
			if status != "paused" {
				status = "online"
			}
		case CurrentProtocolVersion:
			claimID = &requestID
			if status != "paused" {
				status = "offline"
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE runner_enrollments SET consumed_at = $2, registration_request_id = $3 WHERE id = $1`, enrollmentID, now, claimID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO runner_credentials (runner_id, token_hash, expires_at, created_at)
			VALUES ($1, $2, $3, $4) ON CONFLICT (runner_id) DO UPDATE SET
			token_hash = excluded.token_hash, expires_at = excluded.expires_at, created_at = excluded.created_at`, runnerID, credentialHash, credentialExpiry, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE runners SET status = $2, version = $3, last_heartbeat = $4,
			session_id = NULL, session_draining = false, protocol_floor = $5, executor_healthy = NULL,
			concurrency = CASE WHEN $5::int >= $6::int THEN 1 ELSE concurrency END WHERE id = $1`, runnerID, status, version, lastHeartbeat, protocol, CurrentProtocolVersion); err != nil {
			return err
		}
		runner, err = s.runnerByID(ctx, tx, runnerID)
		return err
	})
	if err != nil {
		return "", Runner{}, err
	}
	return credential, runner, nil
}

func (s *Store) runnerHasLease(ctx context.Context, tx pgx.Tx, runnerID uuid.UUID, now time.Time) (bool, error) {
	var busy bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM leases WHERE runner_id = $1 AND released_at IS NULL AND expires_at > $2)`, runnerID, now).Scan(&busy)
	return busy, err
}

// ReleaseSession relinquishes the current incarnation once all live leases have closed.
func (s *Store) ReleaseSession(ctx context.Context, token string) error {
	if runnerauth.Session(ctx) == uuid.Nil {
		return ErrInvalid
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		runner, err := s.runner(ctx, tx, token)
		if err != nil {
			return err
		}
		busy, err := s.runnerHasLease(ctx, tx, runner.ID, s.now())
		if err != nil {
			return err
		}
		if busy {
			return ErrConflict
		}
		_, err = tx.Exec(ctx, `UPDATE runners SET session_id = NULL, session_draining = false,
			status = CASE WHEN status = 'online' THEN 'offline' ELSE status END WHERE id = $1`, runner.ID)
		return err
	})
}

// Heartbeat records connectivity for v1 runners.
func (s *Store) Heartbeat(ctx context.Context, token, version string, protocol int) error {
	return s.HeartbeatSession(ctx, token, version, protocol, false, nil, nil, nil)
}

// HeartbeatSession claims or renews a live process incarnation.
// moduleABI is omitted by a runner that has not seen module_abi_max from this server.
// serviceABI is omitted by a runner that does not implement service containers.
func (s *Store) HeartbeatSession(ctx context.Context, token, version string, protocol int, draining bool, executorHealthy *bool, moduleABI, serviceABI *int) error {
	session := runnerauth.Session(ctx)
	if protocol != ProtocolVersion && protocol != CurrentProtocolVersion {
		return ErrUnsupported
	}
	if (protocol == CurrentProtocolVersion) != (session != uuid.Nil) || len(version) > 80 {
		return ErrInvalid
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		runner, err := s.authenticatedRunner(ctx, tx, token)
		if err != nil {
			return err
		}
		if runner.Status == "revoked" {
			return ErrForbidden
		}
		if protocol < runner.ProtocolFloor {
			return ErrUnsupported
		}
		now := s.now()
		if !runnerauth.Matches(ctx, runner.SessionID) {
			if session == uuid.Nil {
				return ErrSessionBusy
			}
			if runner.SessionID != nil && runner.LastHeartbeat != nil && runner.LastHeartbeat.Add(s.heartbeatFor()).After(now) {
				return ErrSessionBusy
			}
			if runner.SessionID == nil {
				busy, err := s.runnerHasLease(ctx, tx, runner.ID, now)
				if err != nil {
					return err
				}
				if busy {
					return ErrSessionBusy
				}
			}
		}
		status := runner.Status
		if status == "offline" {
			status = "online"
		}
		var currentSession *uuid.UUID
		if session != uuid.Nil {
			currentSession = &session
		}
		if _, err := tx.Exec(ctx, `UPDATE runners SET last_heartbeat = $2, version = $3, status = $4,
			session_id = $5, session_draining = $6, protocol_floor = $7, executor_healthy = $8,
			module_abi = COALESCE($9, CASE WHEN session_id IS DISTINCT FROM $5 THEN 0 ELSE module_abi END),
			service_abi = COALESCE($10, CASE WHEN session_id IS DISTINCT FROM $5 THEN 0 ELSE service_abi END)
			WHERE id = $1`, runner.ID, now, version, status, currentSession, draining, protocol, executorHealthy, moduleABI, serviceABI); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE runner_credentials SET expires_at = $2 WHERE runner_id = $1 AND expires_at IS NOT NULL`, runner.ID, now.Add(CredentialTTL))
		return err
	})
}

// Sweep marks connectivity offline without invalidating independently renewed leases.
func (s *Store) Sweep(ctx context.Context) (int, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE runners SET status = 'offline'
		WHERE status = 'online' AND last_heartbeat < $1`, s.now().Add(-s.heartbeatFor()))
	return int(tag.RowsAffected()), err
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
	if err := s.runnerWriteAccess(ctx, actor, orgID, requestID); err != nil {
		return "", time.Time{}, err
	}
	token, err := identity.RandomToken(32)
	if err != nil {
		return "", time.Time{}, err
	}
	now := s.now()
	expires := now.Add(EnrollmentTTL)
	err = s.runnerMutation(ctx, actor, orgID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT status FROM runners WHERE id = $1 FOR UPDATE`, runnerID).Scan(&status); err != nil {
			return err
		}
		if status == "revoked" {
			return ErrConflict
		}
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
	if err != nil {
		return "", time.Time{}, err
	}
	return token, expires, nil
}

// ListRunners returns the organization's runners.
func (s *Store) ListRunners(ctx context.Context, actor, orgID uuid.UUID) ([]Runner, error) {
	if err := s.orgReader(ctx, actor, orgID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, runnerRecordsSQL+` WHERE r.organization_id = $1 AND r.archived_at IS NULL ORDER BY r.name`, orgID, s.now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Runner
	for rows.Next() {
		runner, err := s.scanRunner(rows, s.now())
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

func (s *Store) GetRunner(ctx context.Context, actor, runnerID uuid.UUID) (Runner, error) {
	now := s.now()
	runner, err := s.scanRunner(s.Pool.QueryRow(ctx, runnerRecordsSQL+` WHERE r.id = $1 AND r.archived_at IS NULL`, runnerID, now), now)
	if err != nil {
		return Runner{}, err
	}
	if err := s.orgReader(ctx, actor, runner.Organization); err != nil {
		return Runner{}, err
	}
	return runner, nil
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

// AuthenticateRunner checks a persistent runner credential without taking a job.
func (s *Store) AuthenticateRunner(ctx context.Context, token string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		_, err := s.authenticatedRunner(ctx, tx, token)
		return err
	})
}

// Unregister revokes the calling runner when it has no live lease. It does not start a pipeline.
func (s *Store) Unregister(ctx context.Context, token string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		runner, err := s.authenticatedRunner(ctx, tx, token)
		if err != nil {
			return err
		}
		var active int
		now := s.now()
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM leases WHERE runner_id = $1 AND released_at IS NULL AND expires_at > $2`, runner.ID, now).Scan(&active); err != nil {
			return err
		}
		if active > 0 {
			return ErrConflict
		}
		if _, err := tx.Exec(ctx, `UPDATE runners SET status = 'revoked', draining = false, session_id = NULL, session_draining = false WHERE id = $1`, runner.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM runner_credentials WHERE runner_id = $1`, runner.ID); err != nil {
			return err
		}
		var actor uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT user_id FROM memberships WHERE organization_id = $1 AND role = 'owner' ORDER BY created_at LIMIT 1`, runner.Organization).Scan(&actor); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "runner.unregister", runner.ID.String(), "runner", now)
	})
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
	if err := s.runnerWriteAccess(ctx, actor, orgID, requestID); err != nil {
		return err
	}
	return s.runnerMutation(ctx, actor, orgID, func(tx pgx.Tx) error {
		now := s.now()
		tag, err := tx.Exec(ctx, `UPDATE runners SET status = 'revoked', draining = false, session_id = NULL, session_draining = false WHERE id = $1 AND archived_at IS NULL`, runnerID)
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

// Archive removes a revoked runner from management while retaining every attempt reference.
func (s *Store) Archive(ctx context.Context, actor, runnerID uuid.UUID, requestID string) error {
	runner, err := s.GetRunner(ctx, actor, runnerID)
	if err != nil {
		return err
	}
	if err := s.runnerWriteAccess(ctx, actor, runner.Organization, requestID); err != nil {
		return err
	}
	return s.runnerMutation(ctx, actor, runner.Organization, func(tx pgx.Tx) error {
		now := s.now()
		tag, err := tx.Exec(ctx, `UPDATE runners r SET archived_at = $2 WHERE r.id = $1
			AND r.status = 'revoked' AND r.archived_at IS NULL AND NOT EXISTS (
				SELECT 1 FROM leases l WHERE l.runner_id = r.id AND l.released_at IS NULL AND l.expires_at > $2
			)`, runnerID, now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrConflict
		}
		return s.audit(ctx, tx, actor, "runner.archive", runnerID.String(), requestID, now)
	})
}

func (s *Store) loseRunner(ctx context.Context, tx pgx.Tx, runnerID uuid.UUID, now time.Time) error {
	rows, err := tx.Query(ctx, `
		SELECT a.id FROM job_attempts a
		JOIN leases l ON l.attempt_id = a.id
		JOIN job_runs j ON j.id = a.job_id
		WHERE l.runner_id = $1 AND l.released_at IS NULL AND a.status IN ('leased', 'running')
		ORDER BY j.pipeline_id, a.id`, runnerID)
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
	if err := s.runnerWriteAccess(ctx, actor, orgID, requestID); err != nil {
		return err
	}
	return s.runnerMutation(ctx, actor, orgID, func(tx pgx.Tx) error {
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

func (s *Store) runnerWriteAccess(ctx context.Context, actor, orgID uuid.UUID, request string) error {
	err := s.orgAdmin(ctx, actor, orgID)
	if errors.Is(err, identity.ErrForbidden) {
		_, _ = s.Pool.Exec(ctx, `INSERT INTO audit_events (id,actor_id,action,target,result,request_id,created_at)
			VALUES ($1,$2,'runner.manage',$3,'denied',$4,$5)`, uuid.New(), actor, orgID.String(), request, s.now())
	}
	return err
}

// Keep both grants stable until the runner mutation and its audit event commit.
func (s *Store) runnerMutation(ctx context.Context, actor, orgID uuid.UUID, fn func(pgx.Tx) error) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := checkRunnerAdmin(tx.QueryRow(ctx, runnerAccessSQL+" FOR SHARE OF m,u", orgID, actor)); err != nil {
			return err
		}
		return fn(tx)
	})
}

const runnerAccessSQL = `SELECT m.role,u.platform_role FROM memberships m JOIN users u ON u.id=m.user_id
	WHERE m.organization_id=$1 AND m.user_id=$2 AND u.status='active'`

func (s *Store) orgAdmin(ctx context.Context, actor, orgID uuid.UUID) error {
	return checkRunnerAdmin(s.Pool.QueryRow(ctx, runnerAccessSQL, orgID, actor))
}

func checkRunnerAdmin(row pgx.Row) error {
	var role, platform string
	err := row.Scan(&role, &platform)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if platform != "admin" || !identity.CanManageOrgMembers(role) {
		return identity.ErrForbidden
	}
	return nil
}

func (s *Store) orgReader(ctx context.Context, actor, orgID uuid.UUID) error {
	return s.orgAdmin(ctx, actor, orgID)
}

const runnerRecordsSQL = `
	SELECT r.id, r.organization_id, r.name, r.tags, r.concurrency, r.status, r.version, r.executor, r.protected,
	       r.draining OR r.session_draining, r.last_heartbeat, (r.session_id IS NOT NULL OR coalesce(r.last_heartbeat > c.created_at, false)),
	       r.session_id, r.protocol_floor, r.executor_healthy, r.server_endpoint,
	       (SELECT count(*) FROM leases l WHERE l.runner_id = r.id AND l.released_at IS NULL AND l.expires_at > $2)
	FROM runners r LEFT JOIN runner_credentials c ON c.runner_id = r.id`

func (s *Store) runnerByID(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Runner, error) {
	return s.scanRunner(tx.QueryRow(ctx, runnerRecordsSQL+` WHERE r.id = $1`, id, s.now()), s.now())
}

type runnerScanner interface {
	Scan(dest ...any) error
}

func (s *Store) scanRunner(row runnerScanner, now time.Time) (Runner, error) {
	var runner Runner
	var tags []byte
	err := row.Scan(&runner.ID, &runner.Organization, &runner.Name, &tags, &runner.Concurrency, &runner.Status, &runner.Version, &runner.Executor, &runner.Protected, &runner.Draining, &runner.LastHeartbeat, &runner.HeartbeatReceived,
		&runner.SessionID, &runner.ProtocolFloor, &runner.ExecutorHealthy, &runner.ServerEndpoint, &runner.ActiveAttempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return Runner{}, ErrNotFound
	}
	if err != nil {
		return Runner{}, err
	}
	if err := json.Unmarshal(tags, &runner.Tags); err != nil {
		return Runner{}, err
	}
	switch {
	case runner.Status == "revoked" || runner.Status == "paused":
		runner.Administrative = runner.Status
	case runner.Draining:
		runner.Administrative = "draining"
	default:
		runner.Administrative = "enabled"
	}
	if runner.LastHeartbeat != nil {
		runner.Protocol = runner.ProtocolFloor
	}
	switch {
	case runner.LastHeartbeat == nil:
		runner.Connectivity = "never_connected"
	case runner.Status == "revoked" || runner.Status == "offline" || runner.LastHeartbeat.Add(s.heartbeatFor()).Before(now) || (runner.ProtocolFloor == CurrentProtocolVersion && runner.SessionID == nil):
		runner.Connectivity = "offline"
	case runner.LastHeartbeat.Add(s.heartbeatFor() * 2 / 3).Before(now):
		runner.Connectivity = "degraded"
	default:
		runner.Connectivity = "online"
	}
	slots := 0
	runner.Capacity = "unavailable"
	if runner.Connectivity == "online" && runner.Administrative == "enabled" && (runner.ExecutorHealthy == nil || *runner.ExecutorHealthy) {
		slots = max(runner.executionSlots()-*runner.ActiveAttempts, 0)
		switch {
		case slots == 0:
			runner.Capacity = "saturated"
		case *runner.ActiveAttempts > 0:
			runner.Capacity = "busy"
		default:
			runner.Capacity = "idle"
		}
	}
	runner.AvailableSlots = &slots
	return runner, nil
}
