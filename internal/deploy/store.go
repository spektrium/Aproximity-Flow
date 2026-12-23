package deploy

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/variables"
)

// Service is the deployment state that the existing queue calls inside its transactions.
type Service struct {
	Pool     *pgxpool.Pool
	Accounts *identity.Service
	Key      []byte
	Now      func() time.Time
	// Settle updates the DAG and pipeline summary in the same transaction as a gate decision.
	Settle func(context.Context, pgx.Tx, uuid.UUID, time.Time) error
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Plan is the immutable request copied from a compiled job. It is not permission.
type Plan struct {
	JobID        uuid.UUID
	ProjectID    uuid.UUID
	PipelineID   uuid.UUID
	Actor        uuid.UUID
	SnapshotID   uuid.UUID
	ActorRole    string
	JobName      string
	Image        string
	Environment  string
	Concurrency  string
	Network      string
	Trigger      string
	Ref          string
	SHA          string
	Manual       bool
	RunProtected bool
	Steps        []byte
	Services     []byte
	Changes      *compiler.PathFilter
}

type gateRow struct {
	EnvironmentID    uuid.UUID
	EnvironmentName  string
	Concurrency      string
	Network          string
	NetworkEnforced  string
	PayloadDigest    string
	PolicyRevision   string
	ApprovalRequired bool
	Services         []byte
	Changes          []byte
}

// Bind records the plan for a job. A second call keeps the first plan.
// A nil service list marshals as JSON null. That is not a service request.
func (s *Service) Bind(ctx context.Context, tx pgx.Tx, plan Plan) error {
	if plan.Environment == "" && plan.Concurrency == "" && plan.Network == "" && servicesAbsent(plan.Services) && plan.Changes == nil && plan.Trigger != "pull_request" {
		return nil
	}
	services := plan.Services
	if servicesAbsent(services) {
		services = []byte("[]")
	}
	var changes []byte
	if plan.Changes != nil {
		raw, err := json.Marshal(plan.Changes)
		if err != nil {
			return err
		}
		changes = raw
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO job_gates (job_id, environment_name, concurrency_key, network_profile, services, changes, updated_at)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6::jsonb, $7)
		ON CONFLICT (job_id) DO NOTHING`,
		plan.JobID, plan.Environment, plan.Concurrency, plan.Network, string(services), nullableJSON(changes), s.now())
	return err
}

// RequireJobDeploy checks the operator independently of the pipeline initiator.
func (s *Service) RequireJobDeploy(ctx context.Context, tx pgx.Tx, projectID, actor uuid.UUID, role, environment string) error {
	env, err := s.environmentByName(ctx, tx, projectID, environment)
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.ErrForbidden
	}
	if err != nil {
		return err
	}
	if !s.can(ctx, tx, env.ID, actor, role, "deploy") {
		return identity.ErrForbidden
	}
	return nil
}

// Superseded compares project-local run numbers, not timestamps or Git
// ancestry. An explicit rollback creates a new run under current policy.
func Superseded(ctx context.Context, tx pgx.Tx, jobID uuid.UUID) (bool, error) {
	var stale bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM job_runs j
			JOIN pipeline_runs origin ON origin.id=j.pipeline_id
			JOIN job_gates g ON g.job_id=j.id
			JOIN deployments d ON d.environment_id=g.environment_id AND d.result='succeeded'
			JOIN pipeline_runs newer ON newer.id=d.pipeline_id
			WHERE j.id=$1 AND newer.project_id=origin.project_id AND newer.number>origin.number
		)`, jobID).Scan(&stale)
	return stale, err
}

// Place applies the current environment policy and returns the job status to store.
func (s *Service) Place(ctx context.Context, tx pgx.Tx, jobID uuid.UUID, proposed string) (string, error) {
	return s.place(ctx, tx, jobID, proposed, false)
}

// Retry requests a new decision after rejection or expiry without altering decision history.
func (s *Service) Retry(ctx context.Context, tx pgx.Tx, jobID uuid.UUID) (string, error) {
	return s.place(ctx, tx, jobID, "queued", true)
}

func (s *Service) place(ctx context.Context, tx pgx.Tx, jobID uuid.UUID, proposed string, retry bool) (string, error) {
	row, err := loadGate(ctx, tx, jobID)
	if errors.Is(err, pgx.ErrNoRows) {
		return proposed, nil
	}
	if err != nil {
		return "", err
	}
	var projectID, pipelineID, actor, snapshotID uuid.UUID
	var trigger, ref, sha, image, jobName string
	var runProtected, manual bool
	var diffRaw []byte
	err = tx.QueryRow(ctx, `
		SELECT pr.project_id, pr.id, pr.created_by, pr.snapshot_id, pr.trigger_source, pr.git_ref, pr.sha, pr.protected,
		       j.name, j.image, j.manual, pr.diff_resolution
		FROM job_runs j JOIN pipeline_runs pr ON pr.id = j.pipeline_id
		WHERE j.id = $1`, jobID).Scan(&projectID, &pipelineID, &actor, &snapshotID, &trigger, &ref, &sha, &runProtected, &jobName, &image, &manual, &diffRaw)
	if err != nil {
		return "", err
	}
	var membership string
	if err := tx.QueryRow(ctx, `
		SELECT CASE WHEN m.role IN ('owner', 'admin') THEN m.role ELSE coalesce(pm.role, '') END
		FROM projects p
		JOIN memberships m ON m.organization_id = p.organization_id AND m.user_id = $2
		LEFT JOIN effective_project_memberships pm ON pm.project_id = p.id AND pm.user_id = $2
		WHERE p.id = $1`, projectID, actor).Scan(&membership); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	facts := Facts{Proposed: proposed, EnvironmentName: row.EnvironmentName, Trigger: trigger, Ref: ref, Manual: manual, RunProtected: runProtected, NetworkRequested: row.Network}
	var envID uuid.UUID
	var policyRev string
	var approvalRequired bool
	if row.EnvironmentName != "" {
		env, err := s.environmentByName(ctx, tx, projectID, row.EnvironmentName)
		if errors.Is(err, pgx.ErrNoRows) {
			facts.EnvironmentFound = false
		} else if err != nil {
			return "", err
		} else {
			facts.EnvironmentFound = true
			facts.Archived = env.Archived
			facts.ProtectedEnv = env.Protected
			facts.RefsConfigured = len(env.AllowedRefs) > 0
			facts.RefAllowed = refAllowed(env.AllowedRefs, ref)
			facts.CanDeploy = s.can(ctx, tx, env.ID, actor, membership, "deploy") && s.operatorCanDeploy(ctx, tx, jobID, env.ID)
			envID = env.ID
			policyRev = PolicyRevision(env.Protected, mustJSON(env.AllowedRefs), env.NetworkProfile, env.ApprovalPolicy, env.DeploymentPolicy)
			var policy approvalPolicy
			_ = json.Unmarshal(env.ApprovalPolicy, &policy)
			if policy.RequiredCount > 0 {
				approvalRequired = true
			}
			facts.NetworkRequested = effectiveNetwork(env.NetworkProfile, row.Network)
		}
	}
	if facts.NetworkRequested != "" {
		allowed, enforceable, err := s.networkGrant(ctx, tx, projectID, facts.NetworkRequested, runProtected)
		if err != nil {
			return "", err
		}
		facts.NetworkAllowed = allowed
		facts.NetworkEnforceable = enforceable
	}
	if len(row.Changes) > 0 && string(row.Changes) != "null" {
		var diff compiler.Diff
		if err := json.Unmarshal(diffRaw, &diff); err != nil {
			return "", err
		}
		diff.Manual = diff.Manual || trigger == "manual"
		var filter compiler.PathFilter
		if err := json.Unmarshal(row.Changes, &filter); err != nil {
			return "", err
		}
		reason := compiler.AdmitJobChanges(compiler.Job{Environment: row.EnvironmentName, Changes: &filter}, diff).Reason
		switch reason {
		case "path_filter_unavailable":
			return s.finishGate(ctx, tx, jobID, envID, "failed", reason, policyRev, facts.NetworkRequested)
		case "changes":
			return s.finishGate(ctx, tx, jobID, envID, "skipped", reason, policyRev, facts.NetworkRequested)
		}
	}
	digest := PayloadDigest(envID, jobName, image, sha, nil)
	var steps []byte
	_ = tx.QueryRow(ctx, `SELECT steps FROM job_runs WHERE id = $1`, jobID).Scan(&steps)
	digest = PayloadDigest(envID, jobName, image, sha, steps)
	wantsPlan, err := hasApprovedPlan(ctx, tx, jobID)
	if err != nil {
		return "", err
	}
	var infrastructure *InfrastructurePlan
	if wantsPlan && proposed != "pending" && proposed != "skipped" && proposed != "failed" && proposed != "canceled" {
		if !approvalRequired || !runProtected {
			return s.finishGate(ctx, tx, jobID, envID, "failed", "plan_approval_required", policyRev, facts.NetworkRequested)
		}
		infrastructure, err = loadInfrastructurePlan(ctx, tx, jobID, s.now())
		if errors.Is(err, errPlanUnavailable) {
			return s.finishGate(ctx, tx, jobID, envID, "failed", "infrastructure_plan_stale", policyRev, facts.NetworkRequested)
		}
		if err != nil {
			return "", err
		}
		digest = planDigest(digest, infrastructure)
	}
	if approvalRequired {
		state, matches, err := approvalState(ctx, tx, jobID, digest, policyRev, s.now())
		if err != nil {
			return "", err
		}
		facts.ApprovalRequired = true
		if retry && (state == "rejected" || state == "expired") {
			state = ""
		}
		facts.ApprovalState = state
		facts.ApprovalMatches = matches
	}
	self, other, unknown, err := s.lockState(ctx, tx, projectID, jobID, LockKeys(projectID, envID, row.Concurrency))
	if err != nil {
		return "", err
	}
	facts.LockHeldBySelf = self
	facts.LockHeldByOther = other
	facts.LockUnknown = unknown
	decision := Decide(facts)
	if decision.Status == "queued" {
		if err := s.holdLocks(ctx, tx, projectID, envID, jobID, LockKeys(projectID, envID, row.Concurrency)); err != nil {
			if errors.Is(err, ErrConflict) {
				decision.Status = "waiting_lock"
				decision.Reason = "lock_held"
			} else {
				return "", err
			}
		}
	}
	if decision.Status == "awaiting_approval" && envID != uuid.Nil {
		if err := s.ensureApproval(ctx, tx, jobID, pipelineID, envID, snapshotID, sha, digest, policyRev, infrastructure); err != nil {
			return "", err
		}
	}
	mode := NetworkMode(decision.Network)
	if decision.Status == "failed" && decision.Reason == "network_profile_not_enforced" {
		mode = ""
	}
	if _, err := tx.Exec(ctx, `
		UPDATE job_gates SET environment_id = $2, payload_digest = $3, policy_revision = $4,
		       approval_required = $5, network_profile = $6, network_enforced = $7, reason = $8, updated_at = $9
		WHERE job_id = $1`, jobID, nullableUUID(envID), digest, policyRev, approvalRequired, decision.Network, mode, decision.Reason, s.now()); err != nil {
		return "", err
	}
	return decision.Status, nil
}

func (s *Service) finishGate(ctx context.Context, tx pgx.Tx, jobID, envID uuid.UUID, status, reason, revision, network string) (string, error) {
	if _, err := tx.Exec(ctx, `
		UPDATE job_gates SET environment_id = $2, reason = $3, policy_revision = $4, network_profile = $5, network_enforced = '', updated_at = $6
		WHERE job_id = $1`, jobID, nullableUUID(envID), reason, revision, network, s.now()); err != nil {
		return "", err
	}
	return status, nil
}

// Credentials rechecks the gate before a runner receives environment secrets.
func (s *Service) Credentials(ctx context.Context, tx pgx.Tx, jobID uuid.UUID) (Credential, error) {
	row, err := loadGate(ctx, tx, jobID)
	if errors.Is(err, pgx.ErrNoRows) {
		// Ordinary jobs have no gate. Instance trust is not an environment secret.
		return s.instanceTrust(ctx, tx)
	}
	if err != nil {
		return Credential{}, err
	}
	out := Credential{NetworkEnforced: row.NetworkEnforced}
	wantsPlan, err := hasApprovedPlan(ctx, tx, jobID)
	if err != nil {
		return Credential{}, err
	}
	if wantsPlan {
		if !row.ApprovalRequired {
			return Credential{}, ErrRevoked
		}
		plan, err := loadInfrastructurePlan(ctx, tx, jobID, s.now())
		if errors.Is(err, errPlanUnavailable) {
			return Credential{}, ErrRevoked
		}
		if err != nil {
			return Credential{}, err
		}
		var expected []byte
		if err := tx.QueryRow(ctx, `SELECT plan_binding FROM approvals WHERE job_id=$1 AND status='approved'
			AND payload_digest=$2 AND policy_revision=$3 ORDER BY created_at DESC LIMIT 1`, jobID, row.PayloadDigest, row.PolicyRevision).Scan(&expected); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return Credential{}, ErrRevoked
			}
			return Credential{}, err
		}
		var stored InfrastructurePlan
		if json.Unmarshal(expected, &stored) != nil || plan == nil || planDigest("", plan) != planDigest("", &stored) {
			return Credential{}, ErrRevoked
		}
		out.InfrastructurePlan = plan
	}
	trust, err := s.instanceTrust(ctx, tx)
	if err != nil {
		return Credential{}, err
	}
	out.JobCA = trust.JobCA
	out.HTTPProxy = trust.HTTPProxy
	out.HTTPSProxy = trust.HTTPSProxy
	out.NoProxy = trust.NoProxy
	out.KnownHosts = trust.KnownHosts
	out.DNS = trust.DNS
	if row.EnvironmentID == uuid.Nil {
		if len(row.Services) > 0 && string(row.Services) != "[]" {
			if err := json.Unmarshal(row.Services, &out.Services); err != nil {
				return Credential{}, err
			}
		}
		return out, nil
	}
	var projectID, actor uuid.UUID
	var trigger, ref string
	var runProtected bool
	if err := tx.QueryRow(ctx, `
		SELECT pr.project_id, pr.created_by, pr.trigger_source, pr.git_ref, pr.protected
		FROM job_runs j JOIN pipeline_runs pr ON pr.id = j.pipeline_id WHERE j.id = $1`, jobID).Scan(&projectID, &actor, &trigger, &ref, &runProtected); err != nil {
		return Credential{}, err
	}
	if trigger == "pull_request" || strings.HasPrefix(ref, "refs/pull/") {
		return Credential{}, ErrForbidden
	}
	env, err := s.environmentByID(ctx, tx, row.EnvironmentID)
	if err != nil {
		return Credential{}, err
	}
	if env.Archived {
		return Credential{}, ErrRevoked
	}
	revision := PolicyRevision(env.Protected, mustJSON(env.AllowedRefs), env.NetworkProfile, env.ApprovalPolicy, env.DeploymentPolicy)
	if revision != row.PolicyRevision {
		return Credential{}, ErrRevoked
	}
	var membership string
	if err := tx.QueryRow(ctx, `
		SELECT CASE WHEN m.role IN ('owner', 'admin') THEN m.role ELSE coalesce(pm.role, '') END
		FROM projects p
		JOIN memberships m ON m.organization_id = p.organization_id AND m.user_id = $2
		LEFT JOIN effective_project_memberships pm ON pm.project_id = p.id AND pm.user_id = $2
		WHERE p.id = $1`, projectID, actor).Scan(&membership); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Credential{}, err
	}
	if !s.can(ctx, tx, env.ID, actor, membership, "deploy") || !s.operatorCanDeploy(ctx, tx, jobID, env.ID) {
		return Credential{}, ErrRevoked
	}
	if row.ApprovalRequired {
		state, matches, err := approvalState(ctx, tx, jobID, row.PayloadDigest, row.PolicyRevision, s.now())
		if err != nil {
			return Credential{}, err
		}
		if state != "approved" || !matches {
			return Credential{}, ErrRevoked
		}
	}
	values, locked, err := s.environmentEnv(ctx, tx, env.ID, runProtected)
	if err != nil {
		return Credential{}, err
	}
	out.Env = values
	out.Locked = locked
	if len(row.Services) > 0 && string(row.Services) != "[]" {
		if err := json.Unmarshal(row.Services, &out.Services); err != nil {
			return Credential{}, err
		}
		for i := range out.Services {
			if out.Services[i].Env == nil {
				out.Services[i].Env = map[string]string{}
			}
			for _, name := range out.Services[i].Secrets {
				value, ok := values[name]
				if !ok {
					return Credential{}, ErrRevoked
				}
				out.Services[i].Env[name] = value
			}
		}
	}
	return out, nil
}

func (s *Service) instanceTrust(ctx context.Context, tx pgx.Tx) (Credential, error) {
	var trust Trust
	var updated *time.Time
	err := tx.QueryRow(ctx, `
		SELECT ca_pem, http_proxy, https_proxy, no_proxy, registry_ca_pem, git_ca_pem, job_ca_pem, ssh_known_hosts, private_dns, updated_at
		FROM instance_trust WHERE id = 1`).Scan(&trust.CA, &trust.HTTPProxy, &trust.HTTPSProxy, &trust.NoProxy, &trust.RegistryCA, &trust.GitCA, &trust.JobCA, &trust.SSHKnownHosts, &trust.PrivateDNS, &updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return Credential{}, nil
	}
	if err != nil {
		return Credential{}, err
	}
	out := Credential{JobCA: trust.JobCA, HTTPProxy: trust.HTTPProxy, HTTPSProxy: trust.HTTPSProxy, NoProxy: trust.NoProxy, KnownHosts: trust.SSHKnownHosts}
	if net := strings.TrimSpace(trust.PrivateDNS); net != "" {
		out.DNS = []string{net}
	}
	return out, nil
}

// OpenDeployment records the attempt that entered the environment. Health stays unknown.
func (s *Service) OpenDeployment(ctx context.Context, tx pgx.Tx, jobID, attemptID uuid.UUID) error {
	row, err := loadGate(ctx, tx, jobID)
	if errors.Is(err, pgx.ErrNoRows) || row.EnvironmentID == uuid.Nil {
		return nil
	}
	if err != nil {
		return err
	}
	var pipelineID, actor uuid.UUID
	var rollback *uuid.UUID
	var shaText, url string
	err = tx.QueryRow(ctx, `
		SELECT pr.id, pr.created_by, pr.sha, pr.rollback_of, e.url
		FROM job_runs j
		JOIN pipeline_runs pr ON pr.id = j.pipeline_id
		JOIN environments e ON e.id = $2
		WHERE j.id = $1`, jobID, row.EnvironmentID).Scan(&pipelineID, &actor, &shaText, &rollback, &url)
	if err != nil {
		return err
	}
	kind := "deploy"
	if rollback != nil {
		kind = "rollback"
	}
	approvers, _ := s.approverIDs(ctx, tx, jobID)
	rawApprovers, _ := json.Marshal(approvers)
	_, err = tx.Exec(ctx, `
		INSERT INTO deployments (id, environment_id, pipeline_id, job_id, attempt_id, commit_sha, approvers, started_at, result, health, previous_id, url, kind, created_at)
		SELECT $1, $2, $3, $4, $5, $6, $7::jsonb, $8, 'running', 'unknown', $9, $10, $11, $8
		WHERE NOT EXISTS (SELECT 1 FROM deployments WHERE job_id = $4 AND attempt_id = $5)`,
		uuid.New(), row.EnvironmentID, pipelineID, jobID, attemptID, shaText, string(rawApprovers), s.now(), rollback, url, kind)
	return err
}

// Finish releases a lock only after a confirmed terminal result.
func (s *Service) Finish(ctx context.Context, tx pgx.Tx, jobID, attemptID uuid.UUID, result string) error {
	if _, err := tx.Exec(ctx, `
		UPDATE deployments SET result = $3, finished_at = $4
		WHERE job_id = $1 AND attempt_id = $2 AND result = 'running'`, jobID, attemptID, result, s.now()); err != nil {
		return err
	}
	var projectID uuid.UUID
	if err := tx.QueryRow(ctx, `
		SELECT pr.project_id FROM job_runs j JOIN pipeline_runs pr ON pr.id = j.pipeline_id WHERE j.id = $1`, jobID).Scan(&projectID); err != nil {
		return err
	}
	if TerminalResult(result) {
		return s.ReleaseQueued(ctx, tx, projectID, jobID)
	}
	if result == "unknown" {
		_, err := tx.Exec(ctx, `
			UPDATE resource_locks SET state = 'unknown', reason = 'execution_unknown'
			WHERE holder_job_id = $1 AND project_id = $2 AND state = 'held'`, jobID, projectID)
		return err
	}
	return nil
}

// ReleaseQueued releases only confirmed, held locks. An unleased job
// can terminate without ever creating a deployment or an attempt.
func (s *Service) ReleaseQueued(ctx context.Context, tx pgx.Tx, projectID, jobID uuid.UUID) error {
	tag, err := tx.Exec(ctx, `
		UPDATE resource_locks SET state='released',released_at=$3
		WHERE holder_job_id=$1 AND project_id=$2 AND state='held'`, jobID, projectID, s.now())
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return s.promote(ctx, tx, projectID)
}

func (s *Service) promote(ctx context.Context, tx pgx.Tx, projectID uuid.UUID) error {
	rows, err := tx.Query(ctx, `
		SELECT j.id FROM job_runs j
		JOIN pipeline_runs pr ON pr.id = j.pipeline_id
		WHERE pr.project_id = $1 AND j.status = 'waiting_lock' AND NOT pr.cancel_requested
		ORDER BY j.created_at, j.id
		FOR UPDATE OF j`, projectID)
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
		status, err := s.Place(ctx, tx, id, "queued")
		if err != nil {
			return err
		}
		var finished *time.Time
		if TerminalStatus(status) {
			now := s.now()
			finished = &now
		}
		if _, err := tx.Exec(ctx, `UPDATE job_runs SET status = $2, finished_at = $3, version = version + 1 WHERE id = $1 AND status = 'waiting_lock'`, id, status, finished); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ensureApproval(ctx context.Context, tx pgx.Tx, jobID, pipelineID, envID, snapshotID uuid.UUID, sha, digest, revision string, plan *InfrastructurePlan) error {
	var policy approvalPolicy
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT approval_policy FROM environments WHERE id = $1`, envID).Scan(&raw); err != nil {
		return err
	}
	_ = json.Unmarshal(raw, &policy)
	if policy.RequiredCount < 1 {
		return nil
	}
	var expires *time.Time
	if policy.TTLSeconds > 0 {
		moment := s.now().Add(time.Duration(policy.TTLSeconds) * time.Second)
		expires = &moment
	}
	if plan != nil && (expires == nil || plan.Expires.Before(*expires)) {
		expires = &plan.Expires
	}
	var encoded []byte
	if plan != nil {
		encoded, _ = json.Marshal(plan)
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO approvals (id, job_id, pipeline_id, environment_id, snapshot_id, commit_sha, payload_digest, policy_revision, required_count, prevent_self, separation, expires_at, status, created_at, plan_binding)
		SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, 'pending', $13, $14
		WHERE NOT EXISTS (
			SELECT 1 FROM approvals WHERE job_id = $2 AND payload_digest = $7 AND policy_revision = $8 AND status = 'pending'
		)`, uuid.New(), jobID, pipelineID, envID, snapshotID, sha, digest, revision, policy.RequiredCount, policy.PreventSelf, policy.Separation, expires, s.now(), encoded)
	return err
}

func approvalState(ctx context.Context, tx pgx.Tx, jobID uuid.UUID, digest, revision string, now time.Time) (string, bool, error) {
	var status string
	var expires *time.Time
	var storedDigest, storedRevision string
	err := tx.QueryRow(ctx, `
		SELECT status, expires_at, payload_digest, policy_revision FROM approvals
		WHERE job_id = $1 ORDER BY created_at DESC LIMIT 1`, jobID).Scan(&status, &expires, &storedDigest, &storedRevision)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if status == "pending" && expires != nil && !expires.After(now) {
		if _, err := tx.Exec(ctx, `UPDATE approvals SET status = 'expired' WHERE job_id = $1 AND status = 'pending' AND expires_at <= $2`, jobID, now); err != nil {
			return "", false, err
		}
		status = "expired"
	}
	return status, storedDigest == digest && storedRevision == revision, nil
}

func (s *Service) lockState(ctx context.Context, tx pgx.Tx, projectID, jobID uuid.UUID, keys []string) (self, other, unknown bool, err error) {
	if len(keys) == 0 {
		return false, false, false, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT holder_job_id, state FROM resource_locks
		WHERE project_id = $1 AND lock_key = ANY($2::text[]) AND state IN ('held', 'unknown')
		FOR UPDATE`, projectID, keys)
	if err != nil {
		return false, false, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var holder uuid.UUID
		var state string
		if err := rows.Scan(&holder, &state); err != nil {
			return false, false, false, err
		}
		if state == "unknown" && holder != jobID {
			unknown = true
		}
		if holder == jobID {
			self = true
		} else if state == "held" {
			other = true
		}
	}
	return self, other, unknown, rows.Err()
}

func (s *Service) holdLocks(ctx context.Context, tx pgx.Tx, projectID, envID, jobID uuid.UUID, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	// A concurrent claim can win between lockState and INSERT. Roll back
	// the entire set to a savepoint, keeping the outer transaction usable.
	return pgx.BeginFunc(ctx, tx, func(inner pgx.Tx) error {
		for _, key := range keys {
			tag, err := inner.Exec(ctx, `
				INSERT INTO resource_locks (id, project_id, lock_key, environment_id, holder_job_id, state, acquired_at)
				VALUES ($1,$2,$3,$4,$5,'held',$6)
				ON CONFLICT (project_id,lock_key) WHERE state IN ('held','unknown') DO NOTHING`,
				uuid.New(), projectID, key, nullableUUID(envID), jobID, s.now())
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 0 {
				continue
			}
			var own bool
			if err := inner.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM resource_locks WHERE project_id=$1 AND lock_key=$2 AND state IN ('held','unknown') AND holder_job_id=$3)`, projectID, key, jobID).Scan(&own); err != nil {
				return err
			}
			if !own {
				return ErrConflict
			}
		}
		return nil
	})
}

// accessGroupsFor matches stored environment group subjects.
// Organization role and project role are independent: an organization member
// with project read matches both "member" and "project:read".
func accessGroupsFor(orgRole, projectRole string) []string {
	var groups []string
	switch orgRole {
	case "owner", "admin", "member":
		groups = append(groups, orgRole)
	}
	switch projectRole {
	case "admin":
		groups = append(groups, "project:admin")
	case "write", "read":
		groups = append(groups, "project:"+projectRole)
	}
	return groups
}

// accessGroups is the folded-role fallback used when the live membership
// cannot be read. Project admin and organization admin share the name "admin".
func accessGroups(role string) []string {
	switch role {
	case "owner":
		return accessGroupsFor("owner", "")
	case "admin":
		return []string{"admin", "project:admin"}
	case "member":
		return accessGroupsFor("member", "")
	case "write", "read":
		return accessGroupsFor("", role)
	default:
		return nil
	}
}

// actorGroups reads the caller's current organization and project roles.
// A disabled account matches no group subject.
func (s *Service) actorGroups(ctx context.Context, tx rowQuery, projectID, actor uuid.UUID, fallback string) []string {
	var orgRole, projectRole, status string
	err := tx.QueryRow(ctx, `
		SELECT coalesce(m.role, ''), coalesce(pm.role, ''), coalesce(u.status, '')
		FROM projects p
		LEFT JOIN memberships m ON m.organization_id = p.organization_id AND m.user_id = $2
		LEFT JOIN users u ON u.id = $2
		LEFT JOIN effective_project_memberships pm ON pm.project_id = p.id AND pm.user_id = $2
		WHERE p.id = $1`, projectID, actor).Scan(&orgRole, &projectRole, &status)
	if err != nil {
		return accessGroups(fallback)
	}
	if status != "active" {
		return nil
	}
	groups := accessGroupsFor(orgRole, projectRole)
	if len(groups) == 0 {
		return accessGroups(fallback)
	}
	return groups
}

// ManualBlocks returns presentation hints for the run detail view in one
// query. Authorization and freshness are always checked again on Play.
func (s *Service) ManualBlocks(ctx context.Context, runID, actor uuid.UUID, project identity.Project) (map[uuid.UUID]string, error) {
	var projectID uuid.UUID
	if err := s.Pool.QueryRow(ctx, `SELECT project_id FROM pipeline_runs WHERE id = $1`, runID).Scan(&projectID); err != nil {
		return nil, err
	}
	groups := s.actorGroups(ctx, s.Pool, projectID, actor, project.Role)
	rows, err := s.Pool.Query(ctx, `
		SELECT j.id, CASE
			WHEN j.protected AND NOT $3 THEN 'forbidden'
			WHEN g.environment_name IS NULL OR g.environment_name='' THEN ''
			WHEN e.id IS NULL OR e.archived_at IS NOT NULL THEN 'unavailable'
			WHEN NOT $4 AND NOT EXISTS (
				SELECT 1 FROM environment_access a WHERE a.environment_id=e.id AND a.permission='deploy'
				AND ((a.subject_kind IN ('user','service_account') AND a.subject_id=$2)
				OR (a.subject_kind='group' AND a.subject_id=ANY($5::text[])))
			) THEN 'forbidden'
			WHEN EXISTS (
				SELECT 1 FROM deployments d JOIN pipeline_runs newer ON newer.id=d.pipeline_id
				WHERE d.environment_id=e.id AND d.result='succeeded' AND newer.project_id=pr.project_id AND newer.number>pr.number
			) THEN 'superseded'
			ELSE '' END
		FROM job_runs j JOIN pipeline_runs pr ON pr.id=j.pipeline_id
		LEFT JOIN job_gates g ON g.job_id=j.id
		LEFT JOIN environments e ON e.id=g.environment_id AND e.project_id=pr.project_id
		WHERE j.pipeline_id=$1 AND j.status='manual'`, runID, actor.String(),
		project.Allows(identity.PermPipelineRunProtected), project.Allows(identity.PermEnvironmentDeploy), groups)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]string{}
	for rows.Next() {
		var id uuid.UUID
		var reason string
		if err := rows.Scan(&id, &reason); err != nil {
			return nil, err
		}
		out[id] = reason
	}
	return out, rows.Err()
}

func (s *Service) operatorCanDeploy(ctx context.Context, tx rowQuery, jobID, envID uuid.UUID) bool {
	var operatorID *uuid.UUID
	var projectID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT j.operator_id, pr.project_id FROM job_runs j JOIN pipeline_runs pr ON pr.id=j.pipeline_id WHERE j.id=$1`, jobID).Scan(&operatorID, &projectID); err != nil || operatorID == nil {
		return err == nil
	}
	var membership string
	if err := tx.QueryRow(ctx, `
		SELECT CASE WHEN m.role IN ('owner', 'admin') THEN m.role ELSE coalesce(pm.role, '') END
		FROM projects p
		JOIN users u ON u.id=$2 AND u.status='active'
		LEFT JOIN memberships m ON m.organization_id = p.organization_id AND m.user_id = $2
		LEFT JOIN effective_project_memberships pm ON pm.project_id = p.id AND pm.user_id = $2
		WHERE p.id = $1`, projectID, *operatorID).Scan(&membership); err != nil {
		return false
	}
	return s.can(ctx, tx, envID, *operatorID, membership, "deploy")
}

func (s *Service) can(ctx context.Context, tx rowQuery, envID, actor uuid.UUID, role, permission string) bool {
	project := identity.Project{Role: role}
	var permissions []string
	if err := tx.QueryRow(ctx, `SELECT coalesce(pm.permissions, ARRAY[]::text[]) FROM environments e LEFT JOIN effective_project_memberships pm ON pm.project_id=e.project_id AND pm.user_id=$2 WHERE e.id=$1`, envID, actor).Scan(&permissions); err == nil {
		project.Permissions = permissions
	}
	switch permission {
	case "deploy":
		if project.Allows(identity.PermEnvironmentDeploy) {
			return true
		}
	case "approve":
		if project.Allows(identity.PermEnvironmentApprove) {
			return true
		}
	case "manage":
		if project.Allows(identity.PermEnvironmentManage) {
			return true
		}
	}
	groups := accessGroups(role)
	var projectID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT project_id FROM environments WHERE id = $1`, envID).Scan(&projectID); err == nil {
		groups = s.actorGroups(ctx, tx, projectID, actor, role)
	}
	var ok bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM environment_access
			WHERE environment_id = $1 AND permission = $2 AND (
				(subject_kind IN ('user', 'service_account') AND subject_id = $3)
				OR (subject_kind = 'group' AND subject_id = ANY($4::text[]))
			)
		)`, envID, permission, actor.String(), groups).Scan(&ok)
	return err == nil && ok
}

func (s *Service) approverIDs(ctx context.Context, tx pgx.Tx, jobID uuid.UUID) ([]string, error) {
	rows, err := tx.Query(ctx, `
		SELECT d.actor_id FROM approval_decisions d
		JOIN approvals a ON a.id = d.approval_id
		WHERE a.job_id = $1 AND d.decision = 'approve' AND a.status = 'approved'`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id.String())
	}
	if ids == nil {
		ids = []string{}
	}
	return ids, rows.Err()
}

func (s *Service) environmentEnv(ctx context.Context, tx pgx.Tx, envID uuid.UUID, allowProtected bool) (map[string]string, []string, error) {
	rows, err := tx.Query(ctx, `SELECT name, value, ciphertext, protected FROM environment_variables WHERE environment_id = $1 ORDER BY name FOR SHARE`, envID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	values := map[string]string{}
	var locked []string
	for rows.Next() {
		var name, plain string
		var ciphertext []byte
		var protected bool
		if err := rows.Scan(&name, &plain, &ciphertext, &protected); err != nil {
			return nil, nil, err
		}
		if protected {
			if !allowProtected {
				continue
			}
			opened, err := variables.OpenBox(s.Key, ciphertext)
			if err != nil {
				return nil, nil, err
			}
			plain = string(opened)
			locked = append(locked, name)
		}
		if strings.ContainsAny(plain, "\r\n") {
			return nil, nil, ErrInvalid
		}
		values[name] = plain
	}
	return values, locked, rows.Err()
}

// LogMasks returns protected values from the environment assigned to the attempt.
func (s *Service) LogMasks(ctx context.Context, attemptID uuid.UUID) ([]string, error) {
	return s.LogMasksQuery(ctx, s.Pool, attemptID)
}

func (s *Service) LogMasksQuery(ctx context.Context, q rowQuery, attemptID uuid.UUID) ([]string, error) {
	rows, err := q.Query(ctx, `
		SELECT v.ciphertext FROM deployments d
		JOIN environment_variables v ON v.environment_id = d.environment_id AND v.protected
		WHERE d.attempt_id = $1`, attemptID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var masks []string
	for rows.Next() {
		var ciphertext []byte
		if err := rows.Scan(&ciphertext); err != nil {
			return nil, err
		}
		value, err := variables.OpenBox(s.Key, ciphertext)
		if err != nil {
			return nil, err
		}
		if len(value) != 0 {
			masks = append(masks, string(value))
		}
	}
	return masks, rows.Err()
}

type rowQuery interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func loadGate(ctx context.Context, tx rowQuery, jobID uuid.UUID) (gateRow, error) {
	var row gateRow
	var envID *uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT environment_id, environment_name, concurrency_key, network_profile, network_enforced,
		       payload_digest, policy_revision, approval_required, services, changes
		FROM job_gates WHERE job_id = $1`, jobID).Scan(&envID, &row.EnvironmentName, &row.Concurrency, &row.Network, &row.NetworkEnforced, &row.PayloadDigest, &row.PolicyRevision, &row.ApprovalRequired, &row.Services, &row.Changes)
	if envID != nil {
		row.EnvironmentID = *envID
	}
	return row, err
}

func servicesAbsent(raw []byte) bool {
	switch string(raw) {
	case "", "null", "[]":
		return true
	default:
		return false
	}
}

func nullableUUID(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id
}

func nullableJSON(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	return string(raw)
}

func mustJSON(value any) []byte {
	raw, _ := json.Marshal(value)
	return raw
}

func refAllowed(refs []string, ref string) bool {
	if len(refs) == 0 {
		return true
	}
	for _, item := range refs {
		if item == ref {
			return true
		}
	}
	return false
}

func effectiveNetwork(environmentProfile, requested string) string {
	switch environmentProfile {
	case "isolated", "internal", "services-only":
		return environmentProfile
	}
	if requested != "" {
		return requested
	}
	return environmentProfile
}
