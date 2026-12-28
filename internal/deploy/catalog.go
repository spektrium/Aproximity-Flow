package deploy

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/variables"
)

func (s *Service) environmentByName(ctx context.Context, tx rowQuery, projectID uuid.UUID, name string) (Environment, error) {
	return s.scanEnvironment(tx.QueryRow(ctx, environmentSelect+` WHERE project_id = $1 AND name = $2`, projectID, name))
}

func (s *Service) environmentByID(ctx context.Context, tx rowQuery, id uuid.UUID) (Environment, error) {
	return s.scanEnvironment(tx.QueryRow(ctx, environmentSelect+` WHERE id = $1`, id))
}

const environmentFields = `
	SELECT id, project_id, name, slug, description, url, kind, protected, allowed_refs, required_capabilities,
	       network_profile, deployment_policy, approval_policy, archived_at IS NOT NULL, created_at, updated_at`
const environmentSelect = environmentFields + " FROM environments"

const deploymentSummary = `SELECT jsonb_build_object('pipeline_id',pipeline_id,'job_id',job_id,'commit_sha',commit_sha,'result',result,'created_at',created_at)
 FROM deployments WHERE environment_id=environments.id`
const latestOrder = " ORDER BY created_at DESC,id DESC LIMIT 1)"

func (s *Service) scanEnvironment(row pgx.Row, summaries ...**DeploymentSummary) (Environment, error) {
	var env Environment
	var refs, caps, deploy, approval []byte
	fields := []any{&env.ID, &env.ProjectID, &env.Name, &env.Slug, &env.Description, &env.URL, &env.Kind, &env.Protected, &refs, &caps, &env.NetworkProfile, &deploy, &approval, &env.Archived, &env.CreatedAt, &env.UpdatedAt}
	for _, summary := range summaries {
		fields = append(fields, summary)
	}
	err := row.Scan(fields...)
	if err != nil {
		return Environment{}, err
	}
	env.AllowedRefs = decodeStrings(refs)
	env.RequiredCapabilities = decodeStrings(caps)
	env.DeploymentPolicy = nonNull(deploy)
	env.ApprovalPolicy = nonNull(approval)
	return env, nil
}

func (s *Service) networkGrant(ctx context.Context, tx pgx.Tx, projectID uuid.UUID, name string, runProtected bool) (bool, bool, error) {
	profile, ok := ProfileByName(name)
	if !ok {
		return false, false, nil
	}
	if name == "deployment" && !runProtected {
		return false, profile.Enforced, nil
	}
	var org uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT organization_id FROM projects WHERE id = $1`, projectID).Scan(&org); err != nil {
		return false, false, err
	}
	var enabled bool
	err := tx.QueryRow(ctx, `SELECT enabled FROM network_profile_grants WHERE organization_id = $1 AND name = $2`, org, name).Scan(&enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return DefaultEnabled(name), profile.Enforced, nil
	}
	if err != nil {
		return false, false, err
	}
	return enabled, profile.Enforced, nil
}

// CreateEnvironment stores one environment. The kind does not choose protection.
func (s *Service) CreateEnvironment(ctx context.Context, actor, projectID uuid.UUID, in Environment, requestID string) (Environment, error) {
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return Environment{}, err
	}
	if !project.Allows(identity.PermEnvironmentManage) {
		return Environment{}, ErrForbidden
	}
	in = normalizeEnvironment(in)
	if err := validateEnvironment(in); err != nil {
		return Environment{}, err
	}
	in.ID = uuid.New()
	in.ProjectID = projectID
	in.Slug = in.Name
	in.CreatedAt = s.now()
	in.UpdatedAt = in.CreatedAt
	err = s.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO environments (id, project_id, name, slug, description, url, kind, protected, allowed_refs, required_capabilities, network_profile, deployment_policy, approval_policy, created_by, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10::jsonb,$11,$12::jsonb,$13::jsonb,$14,$15,$15)`,
			in.ID, projectID, in.Name, in.Slug, in.Description, in.URL, in.Kind, in.Protected, string(mustJSON(in.AllowedRefs)), string(mustJSON(in.RequiredCapabilities)), in.NetworkProfile, string(in.DeploymentPolicy), string(in.ApprovalPolicy), actor, in.CreatedAt)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return ErrConflict
			}
			return err
		}
		return audit(ctx, tx, actor, "deploy.environment.create", in.ID.String(), requestID, in.CreatedAt)
	})
	if err != nil {
		return Environment{}, err
	}
	in.Archived = false
	return in, nil
}

func (s *Service) ListEnvironments(ctx context.Context, actor, projectID uuid.UUID) ([]Environment, error) {
	if _, err := s.Accounts.GetProject(ctx, actor, projectID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, environmentFields+", ("+deploymentSummary+latestOrder+", ("+deploymentSummary+" AND result='succeeded'"+latestOrder+` FROM environments WHERE project_id = $1 ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Environment{}
	for rows.Next() {
		var latest, success *DeploymentSummary
		env, err := s.scanEnvironment(rows, &latest, &success)
		env.Latest, env.LastSuccess = latest, success
		if err != nil {
			return nil, err
		}
		items = append(items, env)
	}
	return items, rows.Err()
}

func (s *Service) UpdateEnvironment(ctx context.Context, actor, id uuid.UUID, in Environment, requestID string) (Environment, error) {
	current, err := s.visibleEnvironment(ctx, actor, id)
	if err != nil {
		return Environment{}, err
	}
	if !current.allows(identity.PermEnvironmentManage) {
		return Environment{}, ErrForbidden
	}
	in = normalizeEnvironment(in)
	if err := validateEnvironment(in); err != nil {
		return Environment{}, err
	}
	in.ID = id
	in.ProjectID = current.ProjectID
	in.Slug = current.Slug
	in.Name = current.Name
	now := s.now()
	err = s.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE environments SET description = $2, url = $3, kind = $4, protected = $5, allowed_refs = $6::jsonb,
			       required_capabilities = $7::jsonb, network_profile = $8, deployment_policy = $9::jsonb, approval_policy = $10::jsonb, updated_at = $11
			WHERE id = $1 AND archived_at IS NULL`,
			id, in.Description, in.URL, in.Kind, in.Protected, string(mustJSON(in.AllowedRefs)), string(mustJSON(in.RequiredCapabilities)), in.NetworkProfile, string(in.DeploymentPolicy), string(in.ApprovalPolicy), now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrConflict
		}
		return audit(ctx, tx, actor, "deploy.environment.update", id.String(), requestID, now)
	})
	if err != nil {
		return Environment{}, err
	}
	in.UpdatedAt = now
	in.CreatedAt = current.CreatedAt
	return in, nil
}

// ArchiveEnvironment keeps deployment history.
func (s *Service) ArchiveEnvironment(ctx context.Context, actor, id uuid.UUID, requestID string) error {
	current, err := s.visibleEnvironment(ctx, actor, id)
	if err != nil {
		return err
	}
	if !current.allows(identity.PermEnvironmentManage) {
		return ErrForbidden
	}
	now := s.now()
	return s.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE environments SET archived_at = $2, updated_at = $2 WHERE id = $1 AND archived_at IS NULL`, id, now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrConflict
		}
		return audit(ctx, tx, actor, "deploy.environment.archive", id.String(), requestID, now)
	})
}

type visibleEnv struct {
	Environment
	role        string
	permissions []string
}

func (e visibleEnv) allows(permission string) bool {
	return identity.ActorAllows(e.role, e.permissions, permission)
}

func (s *Service) visibleEnvironment(ctx context.Context, actor, id uuid.UUID) (visibleEnv, error) {
	var projectID uuid.UUID
	if err := s.Pool.QueryRow(ctx, `SELECT project_id FROM environments WHERE id = $1`, id).Scan(&projectID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return visibleEnv{}, ErrNotFound
		}
		return visibleEnv{}, err
	}
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return visibleEnv{}, err
	}
	env, err := s.environmentByID(ctx, s.Pool, id)
	if err != nil {
		return visibleEnv{}, err
	}
	return visibleEnv{Environment: env, role: project.Role, permissions: project.Permissions}, nil
}

func (s *Service) environmentByIDPool(ctx context.Context, id uuid.UUID) (Environment, error) {
	return s.environmentByID(ctx, s.Pool, id)
}

// SetAccess replaces the allow list. Subject kind user, group, or service_account.
func (s *Service) SetAccess(ctx context.Context, actor, id uuid.UUID, grants []Access, requestID string) error {
	current, err := s.visibleEnvironment(ctx, actor, id)
	if err != nil {
		return err
	}
	if !current.allows(identity.PermEnvironmentManage) {
		return ErrForbidden
	}
	for _, grant := range grants {
		if err := validGrant(grant); err != nil {
			return err
		}
	}
	now := s.now()
	return s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM environment_access WHERE environment_id = $1`, id); err != nil {
			return err
		}
		for _, grant := range grants {
			if _, err := tx.Exec(ctx, `
				INSERT INTO environment_access (environment_id, subject_kind, subject_id, permission, created_at)
				VALUES ($1, $2, $3, $4, $5)`, id, grant.Kind, grant.Subject, grant.Permission, now); err != nil {
				return err
			}
		}
		return audit(ctx, tx, actor, "deploy.environment.access", id.String(), requestID, now)
	})
}

// Access is one environment permission. A service account is an organization member, not a second identity system.
type Access struct {
	Kind       string `json:"subject_kind"`
	Subject    string `json:"subject_id"`
	Permission string `json:"permission"`
}

func (s *Service) ListAccess(ctx context.Context, actor, id uuid.UUID) ([]Access, error) {
	if _, err := s.visibleEnvironment(ctx, actor, id); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT subject_kind, subject_id, permission FROM environment_access WHERE environment_id = $1 ORDER BY subject_kind, subject_id, permission`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Access{}
	for rows.Next() {
		var item Access
		if err := rows.Scan(&item.Kind, &item.Subject, &item.Permission); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// PutVariable writes one environment value. Protected values are sealed and are not returned later.
func (s *Service) PutVariable(ctx context.Context, actor, id uuid.UUID, name, value string, protected bool, requestID string) error {
	current, err := s.visibleEnvironment(ctx, actor, id)
	if err != nil {
		return err
	}
	if !current.allows(identity.PermSecretManage) && !current.allows(identity.PermEnvironmentManage) {
		return ErrForbidden
	}
	if !secretName(name) || strings.ContainsAny(value, "\x00\r\n") || len(value) == 0 || len(value) > 4096 || (protected && len(value) < 8) {
		return ErrInvalid
	}
	var ciphertext []byte
	plain := value
	keyID := ""
	if protected {
		if len(s.Key) != 32 {
			return ErrInvalid
		}
		sealed, err := sealValue(s.Key, value)
		if err != nil {
			return err
		}
		ciphertext = sealed
		plain = ""
		keyID = variables.KeyID(s.Key)
	}
	now := s.now()
	return s.tx(ctx, func(tx pgx.Tx) error {
		var priorProtected bool
		err := tx.QueryRow(ctx, `
			SELECT protected FROM environment_variables WHERE environment_id = $1 AND name = $2 FOR UPDATE`, id, name).Scan(&priorProtected)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if priorProtected {
			var active bool
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS (SELECT 1 FROM deployments d JOIN job_attempts a ON a.id = d.attempt_id
				WHERE d.environment_id = $1 AND a.status IN ('leased','running'))`, id).Scan(&active); err != nil {
				return err
			}
			if active {
				return ErrConflict
			}
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO environment_variables (id, environment_id, name, value, ciphertext, key_id, protected, created_by, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$9)
			ON CONFLICT (environment_id, name) DO UPDATE SET value = EXCLUDED.value, ciphertext = EXCLUDED.ciphertext, key_id = EXCLUDED.key_id, protected = EXCLUDED.protected, updated_at = EXCLUDED.updated_at`,
			uuid.New(), id, name, plain, ciphertext, keyID, protected, actor, now)
		if err != nil {
			return err
		}
		return audit(ctx, tx, actor, "deploy.environment.variable", id.String()+" "+name, requestID, now)
	})
}

func (s *Service) ListVariables(ctx context.Context, actor, id uuid.UUID) ([]Variable, error) {
	current, err := s.visibleEnvironment(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	reveal := current.allows(identity.PermSecretManage) || current.allows(identity.PermEnvironmentManage)
	rows, err := s.Pool.Query(ctx, `SELECT name, value, protected, updated_at FROM environment_variables WHERE environment_id = $1 ORDER BY name`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Variable{}
	for rows.Next() {
		var item Variable
		if err := rows.Scan(&item.Name, &item.Value, &item.Protected, &item.UpdatedAt); err != nil {
			return nil, err
		}
		if item.Protected || !reveal {
			item.Value = ""
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// Variable is a non-secret view of an environment value.
type Variable struct {
	Name      string    `json:"name"`
	Value     string    `json:"value,omitempty"`
	Protected bool      `json:"protected"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (s *Service) ListDeployments(ctx context.Context, actor, id uuid.UUID) ([]Deployment, error) {
	if _, err := s.visibleEnvironment(ctx, actor, id); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, environment_id, pipeline_id, job_id, attempt_id, commit_sha, image_digest, result, health, health_detail, previous_id, url, kind, started_at, finished_at, created_at
		FROM deployments WHERE environment_id = $1 ORDER BY created_at DESC LIMIT 100`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectDeployments(rows)
}

func (s *Service) ListApprovals(ctx context.Context, actor, projectID uuid.UUID) ([]Approval, error) {
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT a.id,a.job_id,a.pipeline_id,a.environment_id,a.snapshot_id,a.commit_sha,a.payload_digest,a.required_count,
		       a.status,a.expires_at,a.created_at,a.plan_binding,(a.prevent_self OR a.separation) AND p.created_by=$2,
		       e.name, p.created_by,
		       (SELECT count(DISTINCT actor_id) FROM approval_decisions d WHERE d.approval_id=a.id AND d.decision='approve'),
		       EXISTS(SELECT 1 FROM approval_decisions d WHERE d.approval_id=a.id AND d.actor_id=$2 AND d.decision='approve')
		FROM approvals a JOIN environments e ON e.id=a.environment_id JOIN pipeline_runs p ON p.id=a.pipeline_id
		WHERE e.project_id=$1 ORDER BY a.created_at DESC LIMIT 100`, projectID, actor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Approval{}
	denySelf := []bool{}
	for rows.Next() {
		var item Approval
		var deny bool
		if err := rows.Scan(&item.ID, &item.JobID, &item.PipelineID, &item.EnvironmentID, &item.SnapshotID, &item.CommitSHA, &item.PayloadDigest,
			&item.RequiredCount, &item.Status, &item.ExpiresAt, &item.CreatedAt, &item.InfrastructurePlan, &deny,
			&item.EnvironmentName, &item.InitiatorID, &item.ReceivedCount, &item.AlreadyDecided); err != nil {
			return nil, err
		}
		items = append(items, item)
		denySelf = append(denySelf, deny)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	byEnvironment := map[uuid.UUID]bool{}
	for i := range items {
		item := &items[i]
		if item.Status != "pending" {
			continue
		}
		if item.ExpiresAt != nil && !item.ExpiresAt.After(s.now()) {
			item.Status = "expired"
			continue
		}
		can, checked := byEnvironment[item.EnvironmentID]
		if !checked {
			can = s.can(ctx, s.Pool, item.EnvironmentID, actor, project.Role, "approve")
			byEnvironment[item.EnvironmentID] = can
		}
		item.CanReject = can
		item.CanApprove = can && !denySelf[i] && !item.AlreadyDecided
		switch {
		case !can:
			item.DenyReason = "missing_permission"
		case denySelf[i]:
			item.DenyReason = "self_approval"
		case item.AlreadyDecided:
			item.DenyReason = "already_approved"
		}
	}
	return items, nil
}

// CanApproveJob reports whether the actor can approve the current pending request for one job.
func (s *Service) CanApproveJob(ctx context.Context, actor, jobID uuid.UUID) (bool, error) {
	var projectID, envID uuid.UUID
	var status string
	var prevent, decided bool
	var expires *time.Time
	err := s.Pool.QueryRow(ctx, `
		SELECT e.project_id, a.environment_id, a.status, a.expires_at, (a.prevent_self OR a.separation) AND p.created_by=$2,
		       EXISTS(SELECT 1 FROM approval_decisions d WHERE d.approval_id=a.id AND d.actor_id=$2 AND d.decision='approve')
		FROM approvals a
		JOIN environments e ON e.id=a.environment_id
		JOIN pipeline_runs p ON p.id=a.pipeline_id
		WHERE a.job_id=$1
		ORDER BY a.created_at DESC LIMIT 1`, jobID, actor).Scan(&projectID, &envID, &status, &expires, &prevent, &decided)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if status != "pending" || (expires != nil && !expires.After(s.now())) || prevent || decided {
		return false, nil
	}
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return false, err
	}
	return s.can(ctx, s.Pool, envID, actor, project.Role, "approve"), nil
}

// DecideApproval records one human decision. It does not move another pipeline run.
func (s *Service) DecideApproval(ctx context.Context, actor, id uuid.UUID, decision, comment, requestID string) error {
	if decision != "approve" && decision != "reject" && decision != "revoke" {
		return ErrInvalid
	}
	if len(comment) > 500 {
		return ErrInvalid
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		var jobID, pipelineID, envID, initiator uuid.UUID
		var status, digest, revision, jobStatus string
		var required int
		var prevent, separation bool
		var expires *time.Time
		var projectID uuid.UUID
		err := tx.QueryRow(ctx, `
			SELECT a.job_id, a.pipeline_id, a.environment_id, a.status, a.payload_digest, a.policy_revision, a.required_count,
			       a.prevent_self, a.separation, a.expires_at, pr.created_by, pr.project_id, j.status
			FROM approvals a
			JOIN pipeline_runs pr ON pr.id = a.pipeline_id
			JOIN job_runs j ON j.id = a.job_id
			WHERE a.id = $1 FOR UPDATE OF a, j`, id).Scan(&jobID, &pipelineID, &envID, &status, &digest, &revision, &required, &prevent, &separation, &expires, &initiator, &projectID, &jobStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		project, err := s.Accounts.GetProject(ctx, actor, projectID)
		if err != nil {
			return err
		}
		if decision == "approve" || decision == "reject" {
			if !s.can(ctx, tx, envID, actor, project.Role, "approve") {
				return ErrForbidden
			}
		} else if !s.can(ctx, tx, envID, actor, project.Role, "manage") && !s.can(ctx, tx, envID, actor, project.Role, "approve") {
			return ErrForbidden
		}
		if (prevent || separation) && actor == initiator && decision == "approve" {
			return ErrForbidden
		}
		if status != "pending" && !(decision == "revoke" && status == "approved") {
			return ErrConflict
		}
		if expires != nil && !expires.After(s.now()) && decision == "approve" {
			_, _ = tx.Exec(ctx, `UPDATE approvals SET status = 'expired' WHERE id = $1 AND status = 'pending'`, id)
			return ErrConflict
		}
		if decision == "approve" {
			if err := validatePlanDecision(ctx, tx, id, jobID, s.now()); err != nil {
				return err
			}
		}
		if jobStatus != "awaiting_approval" && !(decision == "revoke" && (jobStatus == "queued" || jobStatus == "manual" || jobStatus == "waiting_lock")) {
			return ErrConflict
		}
		now := s.now()
		if _, err := tx.Exec(ctx, `
			INSERT INTO approval_decisions (id, approval_id, actor_id, decision, comment, created_at)
			VALUES ($1,$2,$3,$4,$5,$6)`, uuid.New(), id, actor, decision, comment, now); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return ErrConflict
			}
			return err
		}
		next := status
		switch decision {
		case "reject":
			next = "rejected"
		case "revoke":
			next = "revoked"
		case "approve":
			var count int
			if err := tx.QueryRow(ctx, `SELECT count(DISTINCT actor_id) FROM approval_decisions WHERE approval_id = $1 AND decision = 'approve'`, id).Scan(&count); err != nil {
				return err
			}
			if count >= required {
				next = "approved"
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE approvals SET status = $2 WHERE id = $1`, id, next); err != nil {
			return err
		}
		if next == "approved" || next == "rejected" || next == "revoked" {
			proposed := "queued"
			if jobStatus == "manual" || jobStatus == "awaiting_approval" {
				var manual bool
				if err := tx.QueryRow(ctx, `SELECT manual FROM job_runs WHERE id = $1`, jobID).Scan(&manual); err != nil {
					return err
				}
				if manual && next == "approved" {
					proposed = "manual"
				}
			}
			if next == "rejected" {
				proposed = "queued"
			}
			statusAfter, err := s.Place(ctx, tx, jobID, proposed)
			if err != nil {
				return err
			}
			if next == "rejected" {
				statusAfter = "approval_rejected"
			}
			if next == "revoked" {
				statusAfter = "awaiting_approval"
			}
			var finished *time.Time
			if TerminalStatus(statusAfter) {
				finished = &now
			}
			if _, err := tx.Exec(ctx, `UPDATE job_runs SET status = $2, finished_at = $3, version = version + 1 WHERE id = $1`, jobID, statusAfter, finished); err != nil {
				return err
			}
		}
		if next == "revoked" && jobStatus == "queued" {
			if err := s.ReleaseQueued(ctx, tx, projectID, jobID); err != nil {
				return err
			}
		}
		if s.Settle != nil && next != status {
			if err := s.Settle(ctx, tx, pipelineID, now); err != nil {
				return err
			}
		}
		return audit(ctx, tx, actor, "deploy.approval."+decision, id.String(), requestID, now)
	})
}

func (s *Service) ListLocks(ctx context.Context, actor, projectID uuid.UUID) ([]Lock, error) {
	if _, err := s.Accounts.GetProject(ctx, actor, projectID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT l.id, l.project_id, l.lock_key, l.environment_id, l.holder_job_id, l.state, l.reason, l.acquired_at, j.pipeline_id, coalesce(j.name, '')
		FROM resource_locks l
		LEFT JOIN job_runs j ON j.id = l.holder_job_id
		WHERE l.project_id = $1 AND l.state IN ('held', 'unknown') ORDER BY l.acquired_at`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Lock{}
	for rows.Next() {
		var item Lock
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.Key, &item.EnvironmentID, &item.HolderJobID, &item.State, &item.Reason, &item.AcquiredAt, &item.PipelineID, &item.JobName); err != nil {
			return nil, err
		}
		item.Kind = "concurrency"
		if item.EnvironmentID != nil {
			item.Kind = "environment"
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// ForceRelease records an administrative release. It does not prove the external operation stopped.
func (s *Service) ForceRelease(ctx context.Context, actor, id uuid.UUID, requestID string) error {
	var projectID uuid.UUID
	var envID *uuid.UUID
	if err := s.Pool.QueryRow(ctx, `SELECT project_id, environment_id FROM resource_locks WHERE id = $1`, id).Scan(&projectID, &envID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		if envID != nil && !s.can(ctx, tx, *envID, actor, project.Role, "manage") && !project.Allows(identity.PermEnvironmentManage) {
			return ErrForbidden
		}
		if envID == nil && !project.Allows(identity.PermEnvironmentManage) {
			return ErrForbidden
		}
		now := s.now()
		tag, err := tx.Exec(ctx, `UPDATE resource_locks SET state = 'released', released_at = $2, reason = 'force_release' WHERE id = $1 AND state IN ('held', 'unknown')`, id, now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrConflict
		}
		if err := audit(ctx, tx, actor, "deploy.lock.force_release", id.String(), requestID, now); err != nil {
			return err
		}
		return s.promote(ctx, tx, projectID)
	})
}

func (s *Service) JobContext(ctx context.Context, actor, jobID uuid.UUID) (JobContext, error) {
	var projectID uuid.UUID
	var status string
	if err := s.Pool.QueryRow(ctx, `
		SELECT pr.project_id, j.status FROM job_runs j JOIN pipeline_runs pr ON pr.id = j.pipeline_id WHERE j.id = $1`, jobID).Scan(&projectID, &status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return JobContext{}, ErrNotFound
		}
		return JobContext{}, err
	}
	if _, err := s.Accounts.GetProject(ctx, actor, projectID); err != nil {
		return JobContext{}, err
	}
	out := JobContext{Status: status, Services: json.RawMessage("[]")}
	row, err := loadGate(ctx, s.Pool, jobID)
	if err == nil {
		out.Reason = ""
		out.Environment = row.EnvironmentName
		out.Network = row.Network
		out.NetworkEnforced = row.NetworkEnforced
		if row.EnvironmentID != uuid.Nil {
			out.EnvironmentID = &row.EnvironmentID
		}
		if len(row.Services) > 0 {
			out.Services = row.Services
		}
		var reason string
		_ = s.Pool.QueryRow(ctx, `SELECT reason FROM job_gates WHERE job_id = $1`, jobID).Scan(&reason)
		out.Reason = reason
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return JobContext{}, err
	}
	var approval Approval
	var denySelf bool
	err = s.Pool.QueryRow(ctx, `
		SELECT a.id, a.job_id, a.pipeline_id, a.environment_id, a.snapshot_id, a.commit_sha, a.payload_digest, a.required_count, a.status, a.expires_at, a.created_at, a.plan_binding,
		       e.name, p.created_by, (a.prevent_self OR a.separation) AND p.created_by=$2,
		       (SELECT count(DISTINCT actor_id) FROM approval_decisions d WHERE d.approval_id=a.id AND d.decision='approve'),
		       EXISTS(SELECT 1 FROM approval_decisions d WHERE d.approval_id=a.id AND d.actor_id=$2 AND d.decision='approve')
		FROM approvals a
		JOIN environments e ON e.id=a.environment_id
		JOIN pipeline_runs p ON p.id=a.pipeline_id
		WHERE a.job_id = $1 ORDER BY a.created_at DESC LIMIT 1`, jobID, actor).Scan(&approval.ID, &approval.JobID, &approval.PipelineID, &approval.EnvironmentID, &approval.SnapshotID, &approval.CommitSHA, &approval.PayloadDigest, &approval.RequiredCount, &approval.Status, &approval.ExpiresAt, &approval.CreatedAt, &approval.InfrastructurePlan, &approval.EnvironmentName, &approval.InitiatorID, &denySelf, &approval.ReceivedCount, &approval.AlreadyDecided)
	if err == nil {
		if approval.Status == "pending" && approval.ExpiresAt != nil && !approval.ExpiresAt.After(s.now()) {
			approval.Status = "expired"
			approval.DenyReason = "expired"
		} else if approval.Status == "pending" {
			project, projectErr := s.Accounts.GetProject(ctx, actor, projectID)
			if projectErr != nil {
				return JobContext{}, projectErr
			}
			can := s.can(ctx, s.Pool, approval.EnvironmentID, actor, project.Role, "approve")
			approval.CanReject = can
			approval.CanApprove = can && !denySelf && !approval.AlreadyDecided
			switch {
			case !can:
				approval.DenyReason = "missing_permission"
			case denySelf:
				approval.DenyReason = "self_approval"
			case approval.AlreadyDecided:
				approval.DenyReason = "already_approved"
			}
		} else if approval.Status != "pending" {
			approval.DenyReason = "stale"
		}
		out.Approval = &approval
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return JobContext{}, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, environment_id, pipeline_id, job_id, attempt_id, commit_sha, image_digest, result, health, health_detail, previous_id, url, kind, started_at, finished_at, created_at
		FROM deployments WHERE job_id = $1 ORDER BY created_at DESC LIMIT 1`, jobID)
	if err != nil {
		return JobContext{}, err
	}
	items, err := collectDeployments(rows)
	if err != nil {
		return JobContext{}, err
	}
	if len(items) == 1 {
		out.Deployment = &items[0]
	}
	return out, nil
}

func (s *Service) GetTrust(ctx context.Context, actor uuid.UUID) (Trust, error) {
	if err := s.platformAdmin(ctx, actor); err != nil {
		return Trust{}, err
	}
	var trust Trust
	err := s.Pool.QueryRow(ctx, `
		SELECT ca_pem, http_proxy, https_proxy, no_proxy, registry_ca_pem, git_ca_pem, job_ca_pem, ssh_known_hosts, private_dns
		FROM instance_trust WHERE id = 1`).Scan(&trust.CA, &trust.HTTPProxy, &trust.HTTPSProxy, &trust.NoProxy, &trust.RegistryCA, &trust.GitCA, &trust.JobCA, &trust.SSHKnownHosts, &trust.PrivateDNS)
	if errors.Is(err, pgx.ErrNoRows) {
		return Trust{}, nil
	}
	return trust, err
}

func (s *Service) PutTrust(ctx context.Context, actor uuid.UUID, trust Trust, requestID string) error {
	if err := s.platformAdmin(ctx, actor); err != nil {
		return err
	}
	if err := ValidateTrust(trust); err != nil {
		return err
	}
	now := s.now()
	return s.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO instance_trust (id, ca_pem, http_proxy, https_proxy, no_proxy, registry_ca_pem, git_ca_pem, job_ca_pem, ssh_known_hosts, private_dns, updated_at)
			VALUES (1,$1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
			ON CONFLICT (id) DO UPDATE SET ca_pem = EXCLUDED.ca_pem, http_proxy = EXCLUDED.http_proxy, https_proxy = EXCLUDED.https_proxy,
				no_proxy = EXCLUDED.no_proxy, registry_ca_pem = EXCLUDED.registry_ca_pem, git_ca_pem = EXCLUDED.git_ca_pem,
				job_ca_pem = EXCLUDED.job_ca_pem, ssh_known_hosts = EXCLUDED.ssh_known_hosts, private_dns = EXCLUDED.private_dns, updated_at = EXCLUDED.updated_at`,
			trust.CA, trust.HTTPProxy, trust.HTTPSProxy, trust.NoProxy, trust.RegistryCA, trust.GitCA, trust.JobCA, trust.SSHKnownHosts, trust.PrivateDNS, now)
		if err != nil {
			return err
		}
		return audit(ctx, tx, actor, "deploy.trust.update", "instance", requestID, now)
	})
}

func (s *Service) ListProfiles(ctx context.Context, actor, orgID uuid.UUID) ([]Profile, error) {
	role, err := s.orgRole(ctx, actor, orgID)
	if err != nil {
		return nil, err
	}
	if err := s.platformAdmin(ctx, actor); err != nil {
		return nil, err
	}
	if !identity.RoleAllows(role, identity.PermRunnerManage) {
		return nil, identity.ErrForbidden
	}
	rows, err := s.Pool.Query(ctx, `SELECT name, enabled FROM network_profile_grants WHERE organization_id = $1`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	enabled := map[string]bool{}
	for rows.Next() {
		var name string
		var on bool
		if err := rows.Scan(&name, &on); err != nil {
			return nil, err
		}
		enabled[name] = on
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := Profiles()
	for i := range out {
		out[i].Enabled = DefaultEnabled(out[i].Name)
		if value, ok := enabled[out[i].Name]; ok {
			out[i].Enabled = value
		}
	}
	return out, nil
}

func (s *Service) SetProfile(ctx context.Context, actor, orgID uuid.UUID, name string, enabled bool, requestID string) error {
	role, err := s.orgRole(ctx, actor, orgID)
	if err != nil {
		return err
	}
	if err := s.platformAdmin(ctx, actor); err != nil {
		return err
	}
	if !identity.RoleAllows(role, identity.PermRunnerManage) {
		return ErrForbidden
	}
	if _, ok := ProfileByName(name); !ok {
		return ErrInvalid
	}
	now := s.now()
	return s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO network_profile_grants (organization_id, name, enabled) VALUES ($1, $2, $3)
			ON CONFLICT (organization_id, name) DO UPDATE SET enabled = EXCLUDED.enabled`, orgID, name, enabled); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "deploy.network.update", orgID.String()+" "+name, requestID, now)
	})
}

// ObserveHealth updates health only when the environment has a check URL.
func (s *Service) ObserveHealth(ctx context.Context, jobID uuid.UUID) {
	var deploymentID uuid.UUID
	var raw []byte
	var result string
	err := s.Pool.QueryRow(ctx, `
		SELECT d.id, e.deployment_policy, d.result
		FROM deployments d JOIN environments e ON e.id = d.environment_id
		WHERE d.job_id = $1 ORDER BY d.created_at DESC LIMIT 1`, jobID).Scan(&deploymentID, &raw, &result)
	if err != nil || result != "succeeded" {
		return
	}
	var policy struct {
		URL string `json:"healthcheck_url"`
	}
	if json.Unmarshal(raw, &policy) != nil || strings.TrimSpace(policy.URL) == "" {
		return
	}
	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res, err := healthGET(checkCtx, policy.URL)
	health := "unhealthy"
	detail := "check_failed"
	if errors.Is(err, errHealthURL) {
		detail = "invalid_check"
		err = errHealthURL
	}
	if errors.Is(err, errHealthBlocked) {
		detail = "blocked_address"
	}
	if err == nil {
		defer res.Body.Close()
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
		if res.StatusCode >= 200 && res.StatusCode < 300 {
			health = "healthy"
			detail = ""
		} else {
			detail = res.Status
		}
	}
	_, _ = s.Pool.Exec(ctx, `UPDATE deployments SET health = $2, health_detail = $3 WHERE id = $1 AND health = 'unknown'`, deploymentID, health, detail)
}

// RollbackSource is the deployment a new run must repeat under the current policy.
type RollbackSource struct {
	ProjectID    uuid.UUID
	DeploymentID uuid.UUID
	PipelineID   uuid.UUID
	SHA          string
	Ref          string
	Repository   string
	Trigger      string
}

func (s *Service) RollbackSource(ctx context.Context, actor, environmentID, deploymentID uuid.UUID) (RollbackSource, error) {
	current, err := s.visibleEnvironment(ctx, actor, environmentID)
	if err != nil {
		return RollbackSource{}, err
	}
	if current.Archived {
		return RollbackSource{}, ErrConflict
	}
	var source RollbackSource
	var envID uuid.UUID
	var result string
	err = s.Pool.QueryRow(ctx, `
		SELECT d.id, d.pipeline_id, pr.sha, pr.git_ref, d.environment_id, pr.project_id, pr.repository, pr.trigger_source,d.result
		FROM deployments d JOIN pipeline_runs pr ON pr.id = d.pipeline_id
		WHERE d.id = $1`, deploymentID).Scan(&source.DeploymentID, &source.PipelineID, &source.SHA, &source.Ref, &envID, &source.ProjectID, &source.Repository, &source.Trigger, &result)
	if errors.Is(err, pgx.ErrNoRows) {
		return RollbackSource{}, ErrNotFound
	}
	if err != nil {
		return RollbackSource{}, err
	}
	if envID != environmentID || source.ProjectID != current.ProjectID {
		return RollbackSource{}, ErrNotFound
	}
	if !s.can(ctx, s.Pool, environmentID, actor, current.role, "deploy") {
		return RollbackSource{}, ErrForbidden
	}
	if result != "succeeded" {
		return RollbackSource{}, ErrConflict
	}
	return source, nil
}

// Expiring returns jobs whose pending approval deadline has passed.
func (s *Service) Expiring(ctx context.Context) ([]uuid.UUID, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT j.id
		FROM job_runs j
		JOIN approvals a ON a.job_id = j.id
		WHERE j.status = 'awaiting_approval' AND a.status = 'pending' AND a.expires_at IS NOT NULL AND a.expires_at <= $1`, s.now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Service) platformAdmin(ctx context.Context, actor uuid.UUID) error {
	var role string
	err := s.Pool.QueryRow(ctx, `SELECT platform_role FROM users WHERE id = $1 AND status = 'active'`, actor).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) || role != "admin" {
		if err == nil || errors.Is(err, pgx.ErrNoRows) {
			return ErrForbidden
		}
		return err
	}
	return err
}

func (s *Service) orgRole(ctx context.Context, actor, orgID uuid.UUID) (string, error) {
	var role string
	err := s.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE organization_id = $1 AND user_id = $2`, orgID, actor).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return role, err
}

func (s *Service) tx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func audit(ctx context.Context, tx pgx.Tx, actor uuid.UUID, action, target, requestID string, now time.Time) error {
	_, err := tx.Exec(ctx, `INSERT INTO audit_events (id, actor_id, action, target, result, request_id, created_at) VALUES ($1,$2,$3,$4,'ok',$5,$6)`, uuid.New(), actor, action, target, requestID, now)
	return err
}

func collectDeployments(rows pgx.Rows) ([]Deployment, error) {
	defer rows.Close()
	items := []Deployment{}
	for rows.Next() {
		var item Deployment
		if err := rows.Scan(&item.ID, &item.EnvironmentID, &item.PipelineID, &item.JobID, &item.AttemptID, &item.CommitSHA, &item.ImageDigest, &item.Result, &item.Health, &item.HealthDetail, &item.PreviousID, &item.URL, &item.Kind, &item.StartedAt, &item.FinishedAt, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func normalizeEnvironment(in Environment) Environment {
	if len(in.ApprovalPolicy) == 0 {
		in.ApprovalPolicy = []byte(`{}`)
	}
	if len(in.DeploymentPolicy) == 0 {
		in.DeploymentPolicy = []byte(`{}`)
	}
	if in.AllowedRefs == nil {
		in.AllowedRefs = []string{}
	}
	if in.RequiredCapabilities == nil {
		in.RequiredCapabilities = []string{}
	}
	return in
}

func validateEnvironment(in Environment) error {
	switch in.Kind {
	case "development", "testing", "staging", "production", "custom":
	default:
		return ErrInvalid
	}
	if !envNamePattern.MatchString(in.Name) || len(in.Description) > 400 {
		return ErrInvalid
	}
	if in.URL != "" {
		parsed, err := url.Parse(in.URL)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
			return ErrInvalid
		}
	}
	if in.NetworkProfile != "" {
		if _, ok := ProfileByName(in.NetworkProfile); !ok {
			return ErrInvalid
		}
	}
	if len(in.AllowedRefs) > 32 || len(in.RequiredCapabilities) > 16 {
		return ErrInvalid
	}
	if len(in.ApprovalPolicy) == 0 {
		in.ApprovalPolicy = []byte(`{}`)
	}
	var policy approvalPolicy
	if json.Unmarshal(in.ApprovalPolicy, &policy) != nil || policy.RequiredCount < 0 || policy.RequiredCount > 20 || policy.TTLSeconds < 0 || policy.TTLSeconds > 14*24*3600 {
		return ErrInvalid
	}
	if len(in.DeploymentPolicy) == 0 {
		in.DeploymentPolicy = []byte(`{}`)
	}
	if !json.Valid(in.DeploymentPolicy) {
		return ErrInvalid
	}
	return nil
}

func validGrant(grant Access) error {
	switch grant.Permission {
	case "deploy", "approve", "manage":
	default:
		return ErrInvalid
	}
	switch grant.Kind {
	case "user", "service_account":
		if _, err := uuid.Parse(grant.Subject); err != nil {
			return ErrInvalid
		}
	case "group":
		switch grant.Subject {
		case "owner", "admin", "member", "project:admin", "project:write", "project:read":
		default:
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	return nil
}

var envNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,40}$`)

func secretName(name string) bool {
	if name == "" || len(name) > 64 {
		return false
	}
	for i, r := range name {
		switch {
		case r >= 'A' && r <= 'Z', r == '_':
		case i > 0 && r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return true
}

func decodeStrings(raw []byte) []string {
	var values []string
	if json.Unmarshal(raw, &values) != nil || values == nil {
		return []string{}
	}
	return values
}

func nonNull(raw []byte) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage(`{}`)
	}
	return raw
}

func sealValue(key []byte, value string) ([]byte, error) {
	return variables.Seal(key, []byte(value))
}
