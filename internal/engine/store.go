package engine

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/deploy"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/planreport"
	"aproximity.dev/flow/internal/runnerauth"
	"aproximity.dev/flow/internal/sysenv"
	"aproximity.dev/flow/internal/variables"
)

// Store is the transactional queue and state machine.
type Store struct {
	Pool           *pgxpool.Pool
	Accounts       *identity.Service
	Now            func() time.Time
	LeaseFor       time.Duration
	HeartbeatFor   time.Duration
	HeartbeatEvery time.Duration
	// PublicURL is the browser origin used for AFLOW_SERVER_URL. Empty stays empty.
	PublicURL string
	// Changed runs after a committed pipeline change. It must not fail that change.
	Changed func(ctx context.Context, pipelineID uuid.UUID)
	// Environment supplies job variables after the lease is committed. A failure hides the grant.
	Environment        func(ctx context.Context, jobID uuid.UUID) (map[string]string, error)
	AttemptEnvironment func(context.Context, uuid.UUID, bool) (variables.Resolved, error)
	PrivateDataEnabled bool
	ManagedStateEnv    func(context.Context, uuid.UUID, string) (map[string]string, error)
	OutputMasks        func(context.Context, pgx.Tx, uuid.UUID) ([]string, error)
	// Checkout supplies a private-repository credential for the checkout container only.
	Checkout func(ctx context.Context, pipelineID uuid.UUID) (user, secret string, err error)
	// Resolve asks the linked Git host which commit a ref currently names.
	// Contains reports whether a stored commit is still on that ref.
	Resolve  func(ctx context.Context, projectID uuid.UUID, ref string) (sha, repository string, err error)
	Contains func(ctx context.Context, projectID uuid.UUID, ref, sha string) (bool, error)
	// Documents stores pipeline definitions. ReadFile reads one path at a commit.
	Documents *compiler.Store
	// Deploy applies environment, approval, and lock policy inside the queue transaction.
	Deploy   *deploy.Service
	ReadFile func(ctx context.Context, projectID uuid.UUID, sha, path string) (string, error)
	// ScheduleBeforeReserve runs after a due schedule is selected and before the occurrence is reserved.
	ScheduleBeforeReserve func(context.Context, uuid.UUID)
	// ScheduleFault runs inside the schedule transaction after the occurrence is reserved
	// and before the run is inserted. A returned error rolls the reservation back.
	ScheduleFault func(context.Context) error
	// AttemptClosed drops process-local attempt state after a terminal transition.
	AttemptClosed func(uuid.UUID)
	closing       sync.Map
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Store) leaseFor() time.Duration {
	if s.LeaseFor > 0 {
		return s.LeaseFor
	}
	return 120 * time.Second
}

// Run is one immutable snapshot placed on the queue.
type Run struct {
	ID              uuid.UUID    `json:"id"`
	ProjectID       uuid.UUID    `json:"project_id"`
	Number          int          `json:"number"`
	Status          string       `json:"status"`
	CancelRequested bool         `json:"cancel_requested"`
	CreatedAt       time.Time    `json:"created_at"`
	FinishedAt      *time.Time   `json:"finished_at,omitempty"`
	Jobs            []Job        `json:"jobs"`
	SHA             string       `json:"sha,omitempty"`
	Stages          []string     `json:"stages,omitempty"`
	Name            string       `json:"name,omitempty"`
	Ref             string       `json:"ref,omitempty"`
	Trigger         string       `json:"trigger,omitempty"`
	Initiator       string       `json:"initiator,omitempty"`
	Protected       bool         `json:"protected,omitempty"`
	TrustReason     string       `json:"trust_reason,omitempty"`
	PathWarning     string       `json:"path_filter_warning,omitempty"`
	Inputs          []RunInput   `json:"inputs,omitempty"`
	System          *sysenv.View `json:"system,omitempty"`
}

// RunInput is a public launch parameter from the immutable execution snapshot.
type RunInput struct {
	Name  string          `json:"name"`
	Label string          `json:"label,omitempty"`
	Value json.RawMessage `json:"value"`
}

// Job is one node in a run.
type Job struct {
	ID              uuid.UUID         `json:"id"`
	Name            string            `json:"name"`
	Stage           string            `json:"stage"`
	Status          string            `json:"status"`
	Manual          bool              `json:"manual"`
	Optional        bool              `json:"optional"`
	AllowFailure    bool              `json:"allow_failure"`
	Needs           []string          `json:"needs"`
	CancelRequested bool              `json:"cancel_requested"`
	Attempts        []Attempt         `json:"attempts"`
	Steps           []string          `json:"steps,omitempty"`
	PlayBlocked     string            `json:"play_blocked,omitempty"`
	QueueReason     string            `json:"queue_reason,omitempty"`
	QueueReasons    []string          `json:"queue_reasons,omitempty"`
	QueueWaitMS     *int64            `json:"queue_wait_ms,omitempty"`
	PathReason      string            `json:"path_filter_reason,omitempty"`
	Group           string            `json:"group,omitempty"`
	GroupKey        string            `json:"group_key,omitempty"`
	LogicalName     string            `json:"logical_name,omitempty"`
	InstanceKey     string            `json:"instance_key,omitempty"`
	DisplayName     string            `json:"display_name,omitempty"`
	Environment     string            `json:"environment,omitempty"`
	Matrix          map[string]string `json:"matrix,omitempty"`
}

// Attempt is one lease cycle. A terminal attempt is not rewritten.
type Attempt struct {
	ID           uuid.UUID  `json:"id"`
	Number       int        `json:"number"`
	Status       string     `json:"status"`
	FencingEpoch int64      `json:"fencing_epoch"`
	Result       string     `json:"result,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	FinishedAt   *time.Time `json:"finished_at,omitempty"`
	Runner       string     `json:"runner,omitempty"`
}

// Grant is the work a runner acquired.
type Grant struct {
	StoragePublish  []compiler.StorageBinding `json:"storage_publish,omitempty"`
	projectBindings []projectBinding
	projectFiles    []GrantFile

	JobOutputDecls        []compiler.JobOutput          `json:"job_output_decls,omitempty"`
	NeedsOutputs          map[string]map[string]string  `json:"needs_outputs,omitempty"`
	InstanceID            uuid.UUID                     `json:"instance_id"`
	RunnerID              uuid.UUID                     `json:"runner_id"`
	AttemptID             uuid.UUID                     `json:"attempt_id"`
	LeaseID               uuid.UUID                     `json:"lease_id"`
	JobID                 uuid.UUID                     `json:"job_id"`
	JobName               string                        `json:"job_name"`
	PipelineID            uuid.UUID                     `json:"pipeline_id"`
	FencingEpoch          int64                         `json:"fencing_epoch"`
	ExpiresAt             time.Time                     `json:"expires_at"`
	Image                 string                        `json:"image"`
	Steps                 []compiler.Step               `json:"steps"`
	TimeoutSeconds        int                           `json:"timeout_seconds"`
	Repository            string                        `json:"repository,omitempty"`
	SHA                   string                        `json:"sha,omitempty"`
	Env                   map[string]string             `json:"env,omitempty"`
	SecretScope           *[]string                     `json:"secret_scope,omitempty"`
	TypedSecrets          bool                          `json:"typed_secrets,omitempty"`
	Secrets               map[string]string             `json:"secrets,omitempty"`
	SecretFiles           map[string]string             `json:"secret_files,omitempty"`
	LogMasks              []string                      `json:"log_masks,omitempty"`
	SecretErrors          map[string]string             `json:"secret_errors,omitempty"`
	ManagedState          string                        `json:"-"`
	PrivatePublish        []compiler.PrivatePublication `json:"private_publish,omitempty"`
	privateFiles          []GrantFile
	PlanProducer          bool               `json:"plan_producer,omitempty"`
	ApprovedPlanReport    *planreport.Report `json:"approved_plan_report,omitempty"`
	requiresPlan          bool
	approvedPlan          *deploy.InfrastructurePlan
	Artifacts             []string                 `json:"artifacts,omitempty"`
	Files                 []GrantFile              `json:"files,omitempty"`
	UseDocker             bool                     `json:"use_docker,omitempty"`
	CheckoutUser          string                   `json:"checkout_user,omitempty"`
	CheckoutSecret        string                   `json:"checkout_secret,omitempty"`
	Language              string                   `json:"language,omitempty"`
	JobEnv                map[string]string        `json:"job_env,omitempty"`
	Shell                 string                   `json:"shell,omitempty"`
	Workdir               string                   `json:"workdir,omitempty"`
	FinallyTimeoutSeconds int                      `json:"finally_timeout_seconds,omitempty"`
	Locked                []string                 `json:"locked,omitempty"`
	Services              []compiler.Service       `json:"services,omitempty"`
	NetworkEnforced       string                   `json:"network_enforced,omitempty"`
	JobCA                 string                   `json:"job_ca,omitempty"`
	HTTPProxy             string                   `json:"http_proxy,omitempty"`
	HTTPSProxy            string                   `json:"https_proxy,omitempty"`
	NoProxy               string                   `json:"no_proxy,omitempty"`
	DNS                   []string                 `json:"dns,omitempty"`
	KnownHosts            string                   `json:"known_hosts,omitempty"`
	Environment           string                   `json:"environment,omitempty"`
	Inputs                []compiler.ResolvedInput `json:"inputs,omitempty"`
	Matrix                map[string]string        `json:"matrix,omitempty"`
	SystemContext         int                      `json:"system_context,omitempty"`
}

// GrantFile is one artifact from a needed job. Dotenv marks a KEY=VALUE file.
type GrantFile struct {
	ProjectStorage bool      `json:"project_storage,omitempty"`
	Private        bool      `json:"private,omitempty"`
	ID             uuid.UUID `json:"id"`
	Path           string    `json:"path"`
	SHA256         string    `json:"sha256"`
	Dotenv         bool      `json:"dotenv,omitempty"`
}

// Renewal is a lease extension. CancelRequested tells the runner to stop the container.
type Renewal struct {
	ExpiresAt       time.Time `json:"expires_at"`
	CancelRequested bool      `json:"cancel_requested"`
	TTLSeconds      int       `json:"ttl_seconds"`
}

// RunMeta is optional execution context stored with a run.
type RunMeta struct {
	GitSource          string
	SHA                string
	Repository         string
	Protected          bool
	Ref                string
	Trigger            string
	Initiator          string
	SnapshotID         uuid.UUID
	Inputs             map[string]json.RawMessage
	confirmUnknown     bool
	webhookIntegration uuid.UUID
	webhookDelivery    string
	// serverTrust tells createRun to ignore Protected and compute it.
	// The HTTP API sets this. In-process callers that build a trusted test job do not.
	serverTrust bool
	// Verified is set only after this server resolved the ref or checked the
	// signed webhook or the stored commit. A caller-supplied SHA does not set it.
	Verified           bool
	ScheduleAuthorized bool
	ActorRole          string
	ActorPermissions   []string
	OriginalTrigger    string
	DefinitionID       uuid.UUID
	Document           *compiler.ExecutionDocument
	scheduleID         uuid.UUID
	scheduleRevision   string
	occurrence         *scheduleOccurrence
	// Diff is the resolved path-filter evidence. The pipeline file does not supply it.
	Diff json.RawMessage
	// RollbackOf links a new run to the deployment it is asked to replace.
	RollbackOf uuid.UUID
	// Git facts pinned from the provider. The client cannot set them.
	BeforeSHA      string
	DefaultBranch  string
	Provider       string
	RepositoryName string
	TagMoved       bool
	// System is a previous run's pinned context. A rerun copies it and does not re-read the provider.
	System json.RawMessage
}

// Runner is a queue consumer for one organization. It does not execute containers.
type Runner struct {
	ID                uuid.UUID  `json:"id"`
	Organization      uuid.UUID  `json:"organization_id"`
	Name              string     `json:"name"`
	Tags              []string   `json:"tags"`
	Concurrency       int        `json:"concurrency"`
	Status            string     `json:"status"`
	Version           string     `json:"version"`
	Executor          string     `json:"executor"`
	Protected         bool       `json:"protected"`
	Draining          bool       `json:"draining"`
	LastHeartbeat     *time.Time `json:"last_heartbeat,omitempty"`
	HeartbeatReceived bool       `json:"heartbeat_received"`
	SessionID         *uuid.UUID `json:"-"`
	SessionDraining   bool       `json:"-"`
	ProtocolFloor     int        `json:"-"`
	ExecutorHealthy   *bool      `json:"executor_healthy,omitempty"`
	Connectivity      string     `json:"connectivity,omitempty"`
	Administrative    string     `json:"administrative_state,omitempty"`
	Capacity          string     `json:"capacity_state,omitempty"`
	Protocol          int        `json:"protocol_version,omitempty"`
	ModuleABI         int        `json:"module_abi,omitempty"`
	ServiceABI        int        `json:"service_abi,omitempty"`
	ActiveAttempts    *int       `json:"active_attempts,omitempty"`
	AvailableSlots    *int       `json:"available_slots,omitempty"`
	ServerEndpoint    string     `json:"server_endpoint,omitempty"`
}

func (r Runner) executionSlots() int {
	if r.ProtocolFloor >= CurrentProtocolVersion {
		return min(1, r.Concurrency)
	}
	return r.Concurrency
}

type jobRow struct {
	ID              uuid.UUID
	PipelineID      uuid.UUID
	Name            string
	Stage           string
	Status          string
	Manual          bool
	Optional        bool
	AllowFailure    bool
	Needs           []string
	Tags            []string
	Steps           []string
	Version         int
	CancelRequested bool
	PathReason      string
}

// CreateRun queues the project's latest snapshot.
func (s *Store) CreateRun(ctx context.Context, actor, projectID uuid.UUID, idempotencyKey, requestID string, meta RunMeta) (Run, bool, error) {
	return s.createRun(ctx, actor, projectID, uuid.Nil, idempotencyKey, requestID, meta, nil)
}

// Rerun creates a new run from the exact snapshot and execution context of a finished run.
func (s *Store) Rerun(ctx context.Context, actor, originalID uuid.UUID, idempotencyKey, requestID string) (Run, bool, error) {
	return s.RerunConfirmed(ctx, actor, originalID, idempotencyKey, requestID, false)
}

func (s *Store) RerunConfirmed(ctx context.Context, actor, originalID uuid.UUID, idempotencyKey, requestID string, confirmUnknown bool) (Run, bool, error) {
	var projectID uuid.UUID
	var sha, repository, ref, trigger string
	var system []byte
	err := s.Pool.QueryRow(ctx, `
		SELECT project_id, sha, repository, git_ref, trigger_source, coalesce(system_context, '{}'::jsonb)
		FROM pipeline_runs WHERE id = $1`, originalID).Scan(&projectID, &sha, &repository, &ref, &trigger, &system)
	if errors.Is(err, pgx.ErrNoRows) {
		return Run{}, false, ErrNotFound
	}
	if err != nil {
		return Run{}, false, err
	}
	var pinned sysenv.Record
	_ = json.Unmarshal(system, &pinned)
	if repository != "" && pinned.GitSource == "" && s.Checkout != nil {
		return Run{}, false, ErrConflict
	}
	verified := false
	switch {
	case trigger == "pull_request" || strings.HasPrefix(ref, "refs/pull/"):
		verified = false
	case s.Contains != nil && ref != "" && exactSHA(sha):
		ok, err := s.Contains(WithGitSource(ctx, pinned.GitSource), projectID, ref, sha)
		verified = err == nil && ok
	case s.Contains == nil && trigger == "webhook" && ref != "" && exactSHA(sha):
		// A deployment that has not wired Git still re-checks protected_refs.
		// Manual and schedule origins are not treated as verified here.
		verified = true
	}
	if idempotencyKey != "" {
		idempotencyKey = "rerun:" + originalID.String() + ":" + idempotencyKey
	}

	return s.createRun(ctx, actor, projectID, originalID, idempotencyKey, requestID, RunMeta{
		Trigger: "rerun", OriginalTrigger: trigger, SHA: sha, Repository: repository, Ref: ref,
		Verified: verified, confirmUnknown: confirmUnknown,
		BeforeSHA: pinned.BeforeSHA, DefaultBranch: pinned.DefaultBranch, Provider: pinned.Provider,
		RepositoryName: pinned.Repository, TagMoved: pinned.TagMoved, System: system, GitSource: pinned.GitSource,
	}, nil)
}

// CreateWebhookRun commits the verified delivery and its execution plan together.
func (s *Store) CreateWebhookRun(ctx context.Context, actor, projectID, integrationID uuid.UUID, deliveryID string, meta RunMeta) (Run, error) {
	key := "webhook:" + integrationID.String() + ":" + deliveryID
	meta.webhookIntegration = integrationID
	meta.webhookDelivery = deliveryID
	run, _, err := s.createRun(ctx, actor, projectID, uuid.Nil, key, "webhook", meta, func(tx pgx.Tx, runID uuid.UUID) error {
		tag, err := tx.Exec(ctx, `INSERT INTO webhook_deliveries (id, integration_id, delivery_id, event, detail, pipeline_id, created_at)
			VALUES ($1, $2, $3, 'push', 'started', $4, $5) ON CONFLICT (integration_id, delivery_id) DO NOTHING`,
			uuid.New(), integrationID, deliveryID, runID, s.now())
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrDeliverySeen
		}
		return nil
	})
	if errors.Is(err, ErrTriggerIgnored) {
		return Run{}, nil
	}
	return run, err
}

// CreateWebhookDocumentRun queues an additional document from the same
// verified delivery, with an idempotency key scoped to its definition.
func (s *Store) CreateWebhookDocumentRun(ctx context.Context, actor, projectID, integrationID uuid.UUID, deliveryID string, meta RunMeta) (bool, error) {
	keyPart := meta.DefinitionID.String()
	if meta.Document != nil {
		keyPart = meta.Document.Path
	} else if meta.DefinitionID == uuid.Nil {
		return false, ErrInvalid
	}
	meta.webhookIntegration = integrationID
	key := "webhook:" + integrationID.String() + ":" + deliveryID + ":" + keyPart
	_, created, err := s.CreateRun(ctx, actor, projectID, key, "webhook", meta)
	if errors.Is(err, ErrTriggerIgnored) {
		return false, nil
	}
	return created, err
}

func (s *Store) createRun(ctx context.Context, actor, projectID, originalID uuid.UUID, idempotencyKey, requestID string, meta RunMeta, link func(pgx.Tx, uuid.UUID) error) (Run, bool, error) {
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return Run{}, false, err
	}
	permission := identity.PermPipelineRun
	if originalID != uuid.Nil {
		permission = identity.PermPipelineRetry
	}
	if !project.Allows(permission) {
		return Run{}, false, identity.ErrForbidden
	}
	// The role is read from membership. A caller cannot claim it.
	meta.ActorRole = project.Role
	meta.ActorPermissions = project.Permissions
	var created bool
	var runID uuid.UUID
	err = s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT id FROM projects WHERE id = $1 FOR NO KEY UPDATE`, projectID); err != nil {
			return err
		}
		if meta.Repository != "" && (meta.GitSource != "" || s.Checkout != nil) {
			if meta.Trigger == "rollback" {
				if err := tx.QueryRow(ctx, `SELECT coalesce(system_context->>'git_source','') FROM pipeline_runs WHERE id=$1`, originalID).Scan(&meta.GitSource); err != nil {
					return err
				}
			}
			if err := matchSource(ctx, tx, projectID, meta.GitSource, meta.Repository); err != nil {
				return err
			}
		}
		if meta.webhookIntegration != uuid.Nil {
			// Serialize every document against changes to the repository binding.
			var found uuid.UUID
			err := tx.QueryRow(ctx, `
				SELECT r.id FROM repositories r JOIN git_integrations i ON i.id = r.integration_id
				WHERE r.project_id = $1 AND r.integration_id = $2 AND r.clone_url = $3
				  AND NOT r.archived AND r.removed_at IS NULL AND i.status = 'active'
				FOR SHARE OF r, i`, projectID, meta.webhookIntegration, meta.Repository).Scan(&found)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
		}
		if meta.Document != nil {
			if err := persistExecution(ctx, tx, projectID, actor, &meta, s.now()); err != nil {
				return err
			}
		}
		if meta.scheduleID != uuid.Nil {
			if err := checkSchedule(ctx, tx, projectID, meta); err != nil {
				return err
			}
		}
		if meta.occurrence != nil {
			tag, err := tx.Exec(ctx, `
				UPDATE pipeline_schedules
				SET last_occurrence = $2, next_occurrence = $3
				WHERE id = $1 AND active AND NOT paused AND snapshot_id = $4
				AND (last_occurrence IS NULL OR last_occurrence < $2)`,
				meta.occurrence.id, meta.occurrence.minute, meta.occurrence.next, meta.occurrence.snapshot)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return errOccurrenceHeld
			}
			if s.ScheduleFault != nil {
				if err := s.ScheduleFault(ctx); err != nil {
					return err
				}
			}
		}
		if idempotencyKey != "" {
			err := tx.QueryRow(ctx, `SELECT id FROM pipeline_runs WHERE project_id = $1 AND idempotency_key = $2`, projectID, idempotencyKey).Scan(&runID)
			if err == nil {
				if link != nil {
					return ErrDeliverySeen
				}
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		var snapshotID uuid.UUID
		var compiled []byte
		var err error
		if meta.SnapshotID != uuid.Nil {
			err = tx.QueryRow(ctx, `SELECT id, compiled FROM pipeline_snapshots WHERE id = $1 AND project_id = $2`, meta.SnapshotID, projectID).Scan(&snapshotID, &compiled)
		} else if meta.DefinitionID != uuid.Nil {
			err = tx.QueryRow(ctx, `
				SELECT s.id, s.compiled
				FROM pipeline_definitions d JOIN pipeline_snapshots s ON s.id = d.snapshot_id
				WHERE d.id = $1 AND d.project_id = $2 AND d.enabled AND NOT d.missing`, meta.DefinitionID, projectID).Scan(&snapshotID, &compiled)
		} else if originalID == uuid.Nil {
			err = tx.QueryRow(ctx, `SELECT s.id, s.compiled FROM pipeline_snapshots s
 LEFT JOIN pipeline_definitions d ON d.project_id=s.project_id AND d.source_kind='managed' AND d.path='.flow.yaml'
 WHERE s.project_id=$1 AND s.role='configuration' AND
 ((d.enabled AND NOT d.missing AND d.snapshot_id=s.id) OR NOT EXISTS (SELECT FROM pipeline_definitions WHERE project_id=$1))
 ORDER BY s.created_at DESC LIMIT 1`, projectID).Scan(&snapshotID, &compiled)
		} else {
			var finished *time.Time
			var status, originalTrigger string
			expectedSHA, expectedRef, expectedRepo, expectedTrigger := meta.SHA, meta.Ref, meta.Repository, meta.OriginalTrigger
			err = tx.QueryRow(ctx, `
				SELECT r.snapshot_id, s.compiled, r.sha, r.repository, r.git_ref, r.finished_at, r.status,
				       EXISTS (SELECT 1 FROM job_runs j WHERE j.pipeline_id = r.id AND j.protected),
				       r.trigger_source, r.diff_resolution, coalesce(r.definition_id,'00000000-0000-0000-0000-000000000000'::uuid)
				FROM pipeline_runs r JOIN pipeline_snapshots s ON s.id = r.snapshot_id
				WHERE r.id = $1 AND r.project_id = $2 FOR SHARE OF r`, originalID, projectID).
				Scan(&snapshotID, &compiled, &meta.SHA, &meta.Repository, &meta.Ref, &finished, &status, &meta.Protected, &originalTrigger, &meta.Diff, &meta.DefinitionID)
			if err == nil && (meta.SHA != expectedSHA || meta.Ref != expectedRef || meta.Repository != expectedRepo || originalTrigger != expectedTrigger) {
				meta.Verified = false
			}
			meta.OriginalTrigger = originalTrigger
			if err == nil && finished == nil {
				return ErrConflict
			}
			if err == nil && status == "unknown" && !meta.confirmUnknown {
				return ErrConfirmUnknown
			}
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		// A fresh run number must not turn a superseded deployment into an
		// implicit rollback. Replaying a scoped rollback also needs the
		// explicit environment action, otherwise siblings would reappear.
		if originalID != uuid.Nil && meta.Trigger == "rerun" && s.Deploy != nil {
			var stale bool
			if err := tx.QueryRow(ctx, `SELECT origin.rollback_of IS NOT NULL OR EXISTS (
                SELECT 1 FROM job_runs j JOIN job_gates g ON g.job_id=j.id
                JOIN deployments d ON d.environment_id=g.environment_id AND d.result='succeeded'
                JOIN pipeline_runs newer ON newer.id=d.pipeline_id
                WHERE j.pipeline_id=origin.id AND newer.project_id=origin.project_id AND newer.number>origin.number
            ) FROM pipeline_runs origin WHERE origin.id=$1`, originalID).Scan(&stale); err != nil {
				return err
			}
			if stale {
				return ErrConflict
			}
		}
		var snapshot compiler.Snapshot
		if err := json.Unmarshal(compiled, &snapshot); err != nil {
			return err
		}
		if len(meta.Inputs) > 0 {
			if originalID != uuid.Nil {
				return ErrInvalid
			}
			var source string
			if err := tx.QueryRow(ctx, `SELECT source_yaml FROM pipeline_snapshots WHERE id = $1`, snapshotID).Scan(&source); err != nil {
				return err
			}
			resolved, err := compiler.CompileResolved([]byte(source), meta.Inputs)
			if err != nil {
				return err
			}
			if resolved.Digest != snapshot.Digest {
				encoded, err := json.Marshal(resolved)
				if err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `
					INSERT INTO pipeline_snapshots (id, project_id, source_yaml, compiled, compiler_version, digest, created_by, created_at, role)
					VALUES ($1, $2, $3, $4::jsonb, $5, $6, $7, $8, 'execution')
					ON CONFLICT (project_id, digest) DO NOTHING`,
					uuid.New(), projectID, source, string(encoded), resolved.CompilerVersion, resolved.Digest, actor, s.now()); err != nil {
					return err
				}
				if err := tx.QueryRow(ctx, `SELECT id FROM pipeline_snapshots WHERE project_id = $1 AND digest = $2`, projectID, resolved.Digest).Scan(&snapshotID); err != nil {
					return err
				}
				snapshot = resolved
			}
		}
		var diff compiler.Diff
		if len(meta.Diff) > 0 {
			if err := json.Unmarshal(meta.Diff, &diff); err != nil {
				return err
			}
		}
		if !exactSHA(diff.Base) || !exactSHA(diff.Head) || diff.Head != meta.SHA {
			diff.Known = false
		}
		if meta.Trigger == "manual" || (originalID != uuid.Nil && meta.OriginalTrigger == "manual") {
			diff.Manual = true
		}
		admission := compiler.AdmitDelivery(snapshot, meta.Ref, diff)
		if meta.Trigger == "webhook" {
			if reason := admission.Reason; reason != "" {
				if meta.webhookDelivery == "" {
					return ErrTriggerIgnored
				}
				tag, err := tx.Exec(ctx, `
					INSERT INTO webhook_deliveries (id, integration_id, delivery_id, event, detail, pipeline_id, created_at)
					VALUES ($1, $2, $3, 'push', $4, NULL, $5)
					ON CONFLICT (integration_id, delivery_id) DO NOTHING`,
					uuid.New(), meta.webhookIntegration, meta.webhookDelivery, reason, s.now())
				if err != nil {
					return err
				}
				if tag.RowsAffected() == 0 {
					return ErrDeliverySeen
				}
				return commitResult{err: ErrTriggerIgnored}
			}
		}
		var number int
		if err := tx.QueryRow(ctx, `SELECT coalesce(max(number), 0) + 1 FROM pipeline_runs WHERE project_id = $1`, projectID).Scan(&number); err != nil {
			return err
		}
		runID = uuid.New()
		now := s.now()
		protected, reason, err := s.protection(ctx, tx, projectID, meta)
		if err != nil {
			return err
		}
		record, systemJSON, err := s.systemRecord(ctx, tx, projectID, actor, snapshot.Name, snapshot.Digest, meta)
		if err != nil {
			return err
		}
		if err := s.admitRuntime(&snapshot, record, meta, projectID, runID, number, now, protected); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO pipeline_runs (id, project_id, snapshot_id, number, status, cancel_requested, idempotency_key, sha, repository, created_by, created_at, git_ref, trigger_source, trigger_actor, trust_reason, protected, definition_id, system_context)
			VALUES ($1, $2, $3, $4, 'created', false, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`,
			runID, projectID, snapshotID, number, idempotencyKey, meta.SHA, meta.Repository, actor, now, meta.Ref, meta.Trigger, meta.Initiator, reason, protected, nullableUUID(meta.DefinitionID), systemJSON); err != nil {
			return err
		}
		var rollbackTarget string
		if meta.RollbackOf != uuid.Nil {
			if err := tx.QueryRow(ctx, `SELECT e.name FROM deployments d JOIN environments e ON e.id=d.environment_id
                WHERE d.id=$1 AND d.pipeline_id=$2 AND d.result='succeeded' AND e.project_id=$3 AND e.archived_at IS NULL
                FOR SHARE OF e`, meta.RollbackOf, originalID, projectID).Scan(&rollbackTarget); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrConflict
				}
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE pipeline_runs SET rollback_of = $2 WHERE id = $1`, runID, meta.RollbackOf); err != nil {
				return err
			}
		}
		if meta.Trigger == "webhook" && admission.Warning != "" {
			diff.Warning = admission.Warning
		}
		// Preserve the saved plan. A rollback is authorized for one
		// environment only. Never dispatch sibling deployments.
		if rollbackTarget != "" {
			found := false
			for i, job := range snapshot.Jobs {
				if job.Environment == rollbackTarget && !job.Skip {
					found = true
				}
				if job.Environment != "" && job.Environment != rollbackTarget {
					snapshot.Jobs[i].Skip = true
				}
			}
			if !found {
				return ErrConflict
			}
		}
		skippedByPath := make(map[string]bool)
		if s.Deploy != nil {
			for _, job := range snapshot.Jobs {
				if job.Skip {
					if rollbackTarget != "" {
						skippedByPath[job.Name] = true
					}
					continue
				}
				decision := compiler.AdmitJobChanges(job, diff)
				if decision.Warning != "" {
					diff.Warning = decision.Warning
				}
				if decision.Reason == "changes" {
					skippedByPath[job.Name] = true
				}
			}
			// A required edge propagates the skip. Optional edges to skipped
			// jobs are removed before the queue or runner sees the job.
			for changed := true; changed; {
				changed = false
				for _, job := range snapshot.Jobs {
					if !job.Skip && !skippedByPath[job.Name] && slices.ContainsFunc(job.Needs, func(need string) bool {
						return skippedByPath[need] && !slices.Contains(job.OptionalNeeds, need)
					}) {
						skippedByPath[job.Name] = true
						changed = true
					}
				}
			}
		}
		if len(meta.Diff) > 0 || diff.Manual || diff.Warning != "" {
			recorded, err := json.Marshal(diff)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE pipeline_runs SET diff_resolution = $2::jsonb WHERE id = $1`, runID, string(recorded)); err != nil {
				return err
			}
		}
		trustResult := "denied"
		if protected {
			trustResult = "protected"
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO audit_events (id, actor_id, action, target, result, request_id, created_at)
			VALUES ($1, $2, 'engine.run.trust', $3, $4, $5, $6)`,
			uuid.New(), actor, runID.String()+" "+reason, trustResult, requestID, now); err != nil {
			return err
		}
		if link != nil {
			if err := link(tx, runID); err != nil {
				return err
			}
		}
		for _, job := range snapshot.Jobs {
			if rollbackTarget != "" && skippedByPath[job.Name] && job.Environment == rollbackTarget {
				// Refuse to claim success if a required upstream deployment
				// would need permission for a different environment.
				if !job.Skip {
					return ErrConflict
				}
			}
			if len(job.OptionalNeeds) > 0 && len(skippedByPath) > 0 {
				job.Needs = slices.DeleteFunc(slices.Clone(job.Needs), func(need string) bool {
					return skippedByPath[need] && slices.Contains(job.OptionalNeeds, need)
				})
			}
			status := "pending"
			var finished *time.Time
			if job.Skip {
				status = "skipped"
				finished = &now
			} else if len(job.Needs) == 0 {
				if job.Manual {
					status = "manual"
				} else {
					status = "queued"
				}
			}
			needs, _ := json.Marshal(nonNil(job.Needs))
			tags, _ := json.Marshal(nonNil(job.Tags))
			if job.Steps == nil {
				job.Steps = []compiler.Step{}
			}
			steps, _ := json.Marshal(job.Steps)
			jobID := uuid.New()
			if _, err := tx.Exec(ctx, `
				INSERT INTO job_runs (id, pipeline_id, name, stage, status, manual, optional, allow_failure, needs, tags, image, steps, timeout_seconds, protected, version, cancel_requested, created_at, finished_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10::jsonb, $11, $12::jsonb, $13, $14, 1, false, $15, $16)`,
				jobID, runID, job.Name, job.Stage, status, job.Manual, job.Optional, job.AllowFailure, string(needs), string(tags), job.Image, string(steps), job.TimeoutSeconds, protected, now, finished); err != nil {
				return err
			}
			if s.Deploy != nil && status != "skipped" {
				services, _ := json.Marshal(job.Services)
				if err := s.Deploy.Bind(ctx, tx, deploy.Plan{
					JobID: jobID, ProjectID: projectID, PipelineID: runID, Actor: actor, SnapshotID: snapshotID,
					ActorRole: meta.ActorRole, JobName: job.Name, Image: job.Image, Environment: job.Environment,
					Concurrency: job.Concurrency, Network: job.Network, Trigger: meta.Trigger, Ref: meta.Ref, SHA: meta.SHA,
					Manual: job.Manual, RunProtected: protected, Steps: steps, Services: services, Changes: job.Changes,
				}); err != nil {
					return err
				}
				decided, err := s.Deploy.Place(ctx, tx, jobID, status)
				if err != nil {
					return err
				}
				if decided != status {
					var decidedFinished *time.Time
					if deploy.TerminalStatus(decided) {
						decidedFinished = &now
					}
					if _, err := tx.Exec(ctx, `UPDATE job_runs SET status = $2, finished_at = $3 WHERE id = $1`, jobID, decided, decidedFinished); err != nil {
						return err
					}
				}
			}
		}
		if err := s.outbox(ctx, tx, runID, "pipeline.queued", now); err != nil {
			return err
		}
		if err := s.settle(ctx, tx, runID, now); err != nil {
			return err
		}
		created = true
		return s.audit(ctx, tx, actor, "engine.run.create", runID.String(), requestID, now)
	})
	if err != nil {
		return Run{}, false, err
	}
	run, err := s.loadRun(ctx, s.Pool, runID)
	if err == nil && created {
		s.notify(ctx, run.ID)
	}
	return run, created, err
}

// GetRun returns a run inside the caller's project scope.
func (s *Store) GetRun(ctx context.Context, actor, runID uuid.UUID) (Run, error) {
	var projectID uuid.UUID
	err := s.Pool.QueryRow(ctx, `SELECT project_id FROM pipeline_runs WHERE id = $1`, runID).Scan(&projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Run{}, ErrNotFound
	}
	if err != nil {
		return Run{}, err
	}
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return Run{}, err
	}
	run, err := s.loadRun(ctx, s.Pool, runID)
	if err != nil {
		return Run{}, err
	}
	var blocks map[uuid.UUID]string
	for i := range run.Jobs {
		job := &run.Jobs[i]
		if job.Status != "manual" {
			continue
		}
		if !project.Allows(identity.PermPlay) || (run.Protected && !project.Allows(identity.PermPipelineRunProtected)) {
			job.PlayBlocked = "forbidden"
			continue
		}
		if s.Deploy != nil {
			if blocks == nil {
				blocks, err = s.Deploy.ManualBlocks(ctx, runID, actor, project)
				if err != nil {
					return Run{}, err
				}
			}
			reason, ok := blocks[job.ID]
			if !ok {
				reason = "unavailable"
			}
			job.PlayBlocked = reason
		}
	}
	return run, nil
}

// ListRuns returns runs for a visible project, newest first.
func (s *Store) ListRuns(ctx context.Context, actor, projectID uuid.UUID, summary bool, since *time.Time) ([]Run, error) {
	if _, err := s.Accounts.GetProject(ctx, actor, projectID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, project_id, number, status, cancel_requested, created_at, finished_at, sha
		FROM pipeline_runs
		WHERE project_id = $1 AND ($2::timestamptz IS NULL OR created_at >= $2)
		ORDER BY number DESC`, projectID, since)
	if err != nil {
		return nil, err
	}
	runs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Run, error) {
		run := Run{Jobs: []Job{}}
		err := row.Scan(&run.ID, &run.ProjectID, &run.Number, &run.Status, &run.CancelRequested, &run.CreatedAt, &run.FinishedAt, &run.SHA)
		return run, err
	})
	if err != nil {
		return nil, err
	}
	if !summary {
		for i := range runs {
			run, err := s.loadRun(ctx, s.Pool, runs[i].ID)
			if err != nil {
				return nil, err
			}
			runs[i] = run
		}
	}
	return runs, nil
}

// Cancel asks executing jobs to stop and cancels the ones that have not started.
func (s *Store) Cancel(ctx context.Context, actor, runID uuid.UUID, requestID string) error {
	err := s.withRun(ctx, actor, runID, identity.PermCancel, func(tx pgx.Tx, jobs []jobRow) error {
		now := s.now()
		tag, err := tx.Exec(ctx, `UPDATE pipeline_runs SET cancel_requested = true WHERE id = $1 AND NOT cancel_requested AND finished_at IS NULL`, runID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		for _, job := range jobs {
			switch job.Status {
			case "leased", "running":
				if _, err := tx.Exec(ctx, `UPDATE job_runs SET cancel_requested = true, version = version + 1 WHERE id = $1 AND version = $2`, job.ID, job.Version); err != nil {
					return err
				}
			case "succeeded", "failed", "skipped", "canceled", "unknown", "approval_rejected", "approval_expired":
			default:
				if _, err := tx.Exec(ctx, `UPDATE job_runs SET status = 'canceled', cancel_requested = true, finished_at = $3, version = version + 1 WHERE id = $1 AND version = $2`, job.ID, job.Version, now); err != nil {
					return err
				}
			}
		}
		if s.Deploy != nil {
			// Mark all jobs canceled first so promotion cannot requeue siblings.
			if _, err := tx.Exec(ctx, `UPDATE approvals SET status='revoked' WHERE pipeline_id=$1 AND status='pending'`, runID); err != nil {
				return err
			}
			if err := s.releaseUnleased(ctx, tx, runID); err != nil {
				return err
			}
		}
		if err := s.refresh(ctx, tx, runID, now); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "engine.run.cancel", runID.String(), requestID, now)
	})
	if err == nil {
		s.notify(ctx, runID)
	}
	return err
}

// releaseUnleased runs after a pre-lease failure or cancellation. Never
// release running jobs or unknown outcomes on a pipeline cancel request.
func (s *Store) releaseUnleased(ctx context.Context, tx pgx.Tx, runID uuid.UUID) error {
	if s.Deploy == nil {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT DISTINCT l.project_id,j.id FROM job_runs j
		JOIN resource_locks l ON l.holder_job_id=j.id AND l.state='held'
		WHERE j.pipeline_id=$1 AND j.status IN ('failed','canceled')`, runID)
	if err != nil {
		return err
	}
	type held struct{ Project, Job uuid.UUID }
	locks, err := pgx.CollectRows(rows, pgx.RowToStructByPos[held])
	if err != nil {
		return err
	}
	for _, lock := range locks {
		if err := s.Deploy.ReleaseQueued(ctx, tx, lock.Project, lock.Job); err != nil {
			return err
		}
	}
	return nil
}

// authorizeJobAction checks the operator who is playing or retrying a job.
// A protected job always requires pipeline.run_protected. Naming an environment
// adds environment deploy; it does not replace the protected-run permission.
// Place and credential delivery still re-check the pipeline initiator, so
// revoking that initiator fails the deployment even when the operator is allowed.
func (s *Store) authorizeJobAction(ctx context.Context, tx pgx.Tx, actor, jobID uuid.UUID, _ bool) error {
	var protected bool
	var projectID uuid.UUID
	var environment string
	if err := tx.QueryRow(ctx, `
		SELECT j.protected, pr.project_id, coalesce(g.environment_name, '')
		FROM job_runs j JOIN pipeline_runs pr ON pr.id = j.pipeline_id
		LEFT JOIN job_gates g ON g.job_id = j.id
		WHERE j.id = $1`, jobID).Scan(&protected, &projectID, &environment); err != nil {
		return err
	}
	if !protected && environment == "" {
		return nil
	}
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if protected && !project.Allows(identity.PermPipelineRunProtected) {
		return identity.ErrForbidden
	}
	if environment != "" {
		if s.Deploy == nil {
			return identity.ErrForbidden
		}
		if err := s.Deploy.RequireJobDeploy(ctx, tx, projectID, actor, project.Role, environment); err != nil {
			return err
		}
		stale, err := deploy.Superseded(ctx, tx, jobID)
		if err != nil {
			return err
		}
		if stale {
			return ErrConflict
		}
	}
	return nil
}

// Play queues a manual job whose dependencies are already satisfied.
func (s *Store) Play(ctx context.Context, actor, jobID uuid.UUID, requestID string) error {
	return s.withJob(ctx, actor, jobID, identity.PermPlay, func(tx pgx.Tx, job jobRow, jobs []jobRow) error {
		if job.Status != "manual" {
			return ErrConflict
		}
		if !satisfied(job, jobs) {
			return ErrConflict
		}
		if err := s.authorizeJobAction(ctx, tx, actor, job.ID, false); err != nil {
			return err
		}
		now := s.now()
		if _, err := tx.Exec(ctx, `UPDATE job_runs SET operator_id = $2, operator_action = 'play', queued_at = $3 WHERE id = $1 AND version = $4 AND status = 'manual'`, job.ID, actor, now, job.Version); err != nil {
			return err
		}
		next := "queued"
		if s.Deploy != nil {
			decided, err := s.Deploy.Place(ctx, tx, job.ID, "queued")
			if err != nil {
				return err
			}
			next = decided
		}
		var finished *time.Time
		if deploy.TerminalStatus(next) {
			finished = &now
		}
		tag, err := tx.Exec(ctx, `UPDATE job_runs SET status = $3, finished_at = $4, operator_id = $5, operator_action = 'play', queued_at = $6, version = version + 1 WHERE id = $1 AND version = $2 AND status = 'manual'`, job.ID, job.Version, next, finished, actor, now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrConflict
		}
		if err := s.settle(ctx, tx, job.PipelineID, now); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "engine.job.play", job.ID.String(), requestID, now)
	})
}

// Retry queues another attempt of the same snapshot without rewriting downstream jobs.
func (s *Store) Retry(ctx context.Context, actor, jobID uuid.UUID, requestID string) error {
	return s.RetryJob(ctx, actor, jobID, requestID, false)
}

func (s *Store) RetryJob(ctx context.Context, actor, jobID uuid.UUID, requestID string, confirmUnknown bool) error {
	return s.withJob(ctx, actor, jobID, identity.PermPipelineRetry, func(tx pgx.Tx, job jobRow, _ []jobRow) error {
		if s.Checkout != nil {
			var project uuid.UUID
			var clone, source string
			if err := tx.QueryRow(ctx, `SELECT project_id,repository,coalesce(system_context->>'git_source','') FROM pipeline_runs WHERE id=$1`, job.PipelineID).Scan(&project, &clone, &source); err != nil {
				return err
			}
			if clone != "" {
				if err := matchSource(ctx, tx, project, source, clone); err != nil {
					return err
				}
			}
		}
		switch job.Status {
		case "unknown":
			if !confirmUnknown {
				return ErrConfirmUnknown
			}
		case "failed", "canceled", "approval_rejected", "approval_expired":
		default:
			return ErrConflict
		}
		if err := s.authorizeJobAction(ctx, tx, actor, job.ID, true); err != nil {
			return err
		}
		now := s.now()
		if _, err := tx.Exec(ctx, `UPDATE job_runs SET operator_id = $2, operator_action = 'retry', queued_at = $3 WHERE id = $1 AND version = $4`, job.ID, actor, now, job.Version); err != nil {
			return err
		}
		next := "queued"
		if s.Deploy != nil {
			decided, err := s.Deploy.Retry(ctx, tx, job.ID)
			if err != nil {
				return err
			}
			next = decided
		}
		var finished *time.Time
		if deploy.TerminalStatus(next) {
			finished = &now
		}
		tag, err := tx.Exec(ctx, `UPDATE job_runs SET status = $3, cancel_requested = false, finished_at = $4, operator_id = $5, operator_action = 'retry', queued_at = $6, version = version + 1 WHERE id = $1 AND version = $2`, job.ID, job.Version, next, finished, actor, now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrConflict
		}
		if _, err := tx.Exec(ctx, `UPDATE pipeline_runs SET cancel_requested = false, finished_at = NULL WHERE id = $1`, job.PipelineID); err != nil {
			return err
		}
		if err := s.settle(ctx, tx, job.PipelineID, now); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "engine.job.retry", job.ID.String(), requestID, now)
	})
}

// CreateRunner stores an organization queue consumer and returns its token once.
func (s *Store) CreateRunner(ctx context.Context, actor, orgID uuid.UUID, name string, tags []string, concurrency int, requestID string) (Runner, string, error) {
	if err := s.runnerWriteAccess(ctx, actor, orgID, requestID); err != nil {
		return Runner{}, "", err
	}
	if concurrency < 1 || concurrency > 20 || name == "" || len(name) > 80 {
		return Runner{}, "", ErrInvalid
	}
	token, err := identity.RandomToken(32)
	if err != nil {
		return Runner{}, "", err
	}
	runner := Runner{ID: uuid.New(), Organization: orgID, Name: name, Tags: nonNil(tags), Concurrency: concurrency, Status: "online"}
	rawTags, _ := json.Marshal(runner.Tags)
	now := s.now()
	err = s.runnerMutation(ctx, actor, orgID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO runners (id, organization_id, name, tags, concurrency, status, created_at)
			VALUES ($1, $2, $3, $4::jsonb, $5, 'online', $6)`, runner.ID, orgID, name, string(rawTags), concurrency, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO runner_credentials (runner_id, token_hash, created_at) VALUES ($1, $2, $3)`, runner.ID, identity.TokenHash(token), now); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "engine.runner.create", runner.ID.String(), requestID, now)
	})
	if err != nil {
		return Runner{}, "", err
	}
	return runner, token, nil
}

// Acquire leases one queued job for the runner. A repeated call returns the unconfirmed lease.
func (s *Store) Acquire(ctx context.Context, token string) (*Grant, error) {
	return s.AcquireForRequest(ctx, token, uuid.Nil)
}

// AcquireForRequest pins a successful claim to the runner and the request UUID.
func (s *Store) AcquireForRequest(ctx context.Context, token string, requestID uuid.UUID) (*Grant, error) {
	var grant *Grant
	err := s.tx(ctx, func(tx pgx.Tx) error {
		runner, err := s.runner(ctx, tx, token)
		if err != nil {
			return err
		}
		now := s.now()
		if runner.ProtocolFloor >= CurrentProtocolVersion && requestID == uuid.Nil {
			return ErrInvalid
		}
		if requestID == uuid.Nil && runner.Status != "online" {
			return ErrForbidden
		}
		existing, err := s.openGrant(ctx, tx, runner.ID, requestID, now, false)
		if err != nil {
			return err
		}
		if existing != nil {
			if err := s.fillGrant(ctx, tx, existing, runner); err != nil {
				return err
			}
			if err := s.recheckLease(ctx, tx, existing, now); err != nil {
				return err
			}
			grant = existing
			return nil
		}
		if runner.Status != "online" {
			return nil
		}
		if runner.Draining || runner.SessionDraining || (runner.ExecutorHealthy != nil && !*runner.ExecutorHealthy) ||
			(runner.ProtocolFloor >= CurrentProtocolVersion && (runner.LastHeartbeat == nil || !runner.LastHeartbeat.Add(s.heartbeatFor()).After(now))) {
			return nil
		}
		var active int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM leases WHERE runner_id = $1 AND released_at IS NULL AND expires_at > $2`, runner.ID, now).Scan(&active); err != nil {
			return err
		}
		if active >= runner.executionSlots() {
			return nil
		}
		typed, _ := ctx.Value(secretCapabilityKey{}).(bool)
		var jobID uuid.UUID
		var pipelineID uuid.UUID
		var name string
		var version int
		// Skip a pipeline another claim already holds so a second server can take a different run.
		// If every matching run is locked, wait: that run can still contain another queued job.
		claimPipeline := func(skipLocked bool) error {
			lock := "FOR UPDATE OF pr"
			if skipLocked {
				lock += " SKIP LOCKED"
			}
			return tx.QueryRow(ctx, `
			SELECT pr.id
			FROM pipeline_runs pr
			JOIN projects p ON p.id = pr.project_id
			WHERE p.organization_id = $1
			AND NOT pr.cancel_requested
			AND EXISTS (
				SELECT 1 FROM job_runs j
				WHERE j.pipeline_id = pr.id AND j.status = 'queued' AND j.cancel_requested = false
				`+runnerProtectionMatch("j", "$2::text[]", "$3::boolean")+`
				`+runnerJobMatch("j", "pr", "$2::text[]", "$3::boolean")+`
				`+runnerModuleMatch("$4::int")+`
				`+runnerServiceMatch("j", "$5::int")+runnerStateMatch("j", "$3::boolean")+runnerPrivateDataMatch("j", "$4::int", "$8::boolean")+runnerCredentialMatch("j", "$4::int", "$6::boolean", "$7::boolean")+`
			)
			ORDER BY pr.created_at, pr.id
			`+lock+`
			LIMIT 1`, runner.Organization, runner.Tags, runner.Protected, runner.ModuleABI, runner.ServiceABI, typed, s.AttemptEnvironment != nil, s.PrivateDataEnabled).Scan(&pipelineID)
		}
		err = claimPipeline(true)
		if errors.Is(err, pgx.ErrNoRows) {
			err = claimPipeline(false)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		var jobProtected bool
		err = tx.QueryRow(ctx, `
			SELECT j.id, j.name, j.version, j.protected FROM job_runs j
			JOIN pipeline_runs pr ON pr.id = j.pipeline_id
			WHERE j.pipeline_id = $1 AND j.status = 'queued' AND j.cancel_requested = false
			`+runnerProtectionMatch("j", "$2::text[]", "$3::boolean")+`
			`+runnerJobMatch("j", "pr", "$2::text[]", "$3::boolean")+`
			`+runnerModuleMatch("$4::int")+`
			`+runnerServiceMatch("j", "$5::int")+runnerStateMatch("j", "$3::boolean")+runnerPrivateDataMatch("j", "$4::int", "$8::boolean")+runnerCredentialMatch("j", "$4::int", "$6::boolean", "$7::boolean")+`
			ORDER BY j.created_at, j.name
			FOR UPDATE OF j SKIP LOCKED
			LIMIT 1`, pipelineID, runner.Tags, runner.Protected, runner.ModuleABI, runner.ServiceABI, typed, s.AttemptEnvironment != nil, s.PrivateDataEnabled).Scan(&jobID, &name, &version, &jobProtected)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		failBeforeLease := func(reason string) error {
			now = s.now()
			if _, err := tx.Exec(ctx, `UPDATE job_runs SET status='failed',finished_at=$2,version=version+1 WHERE id=$1 AND version=$3 AND status='queued'`, jobID, now, version); err != nil {
				return err
			}
			if reason != "" {
				if _, err := tx.Exec(ctx, `UPDATE job_gates SET reason=$2,updated_at=$3 WHERE job_id=$1`, jobID, reason, now); err != nil {
					return err
				}
			}
			if err := s.releaseUnleased(ctx, tx, pipelineID); err != nil {
				return err
			}
			if err := s.settle(ctx, tx, pipelineID, now); err != nil {
				return err
			}
			if err := s.outbox(ctx, tx, pipelineID, "job.finished", now); err != nil {
				return err
			}
			return commitResult{err: errCollisionConsumed}
		}
		allowed, err := executionAllowed(ctx, tx, jobID)
		if err != nil {
			return err
		}
		if !allowed {
			return failBeforeLease("access_revoked")
		}
		// The environment may have advanced while this job waited for its lock.
		if s.Deploy != nil {
			stale, err := deploy.Superseded(ctx, tx, jobID)
			if err != nil {
				return err
			}
			if stale {
				return failBeforeLease("stale_deployment")
			}
		}
		spec, err := s.jobSpec(ctx, tx, jobID, runner, true)
		if errors.Is(err, ErrArtifactCollision) || errors.Is(err, ErrPrivateInput) {
			return failBeforeLease("")
		}
		if err != nil {
			return err
		}
		spec.JobID = jobID
		spec.PipelineID = pipelineID
		if err := s.applyDeployment(ctx, tx, &spec); err != nil {
			if errors.Is(err, deploy.ErrRevoked) || errors.Is(err, deploy.ErrForbidden) {
				return failBeforeLease("deployment_revoked")
			}
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE job_runs SET status = 'leased', version = version + 1 WHERE id = $1 AND version = $2 AND status = 'queued'`, jobID, version)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return nil
		}
		var epoch int64
		if err := tx.QueryRow(ctx, `SELECT coalesce(max(fencing_epoch), 0) + 1 FROM job_attempts WHERE job_id = $1`, jobID).Scan(&epoch); err != nil {
			return err
		}
		var number int
		if err := tx.QueryRow(ctx, `SELECT coalesce(max(number), 0) + 1 FROM job_attempts WHERE job_id = $1`, jobID).Scan(&number); err != nil {
			return err
		}
		attemptID := uuid.New()
		leaseID := uuid.New()
		now = s.now()
		expires := now.Add(s.leaseFor())
		if _, err := tx.Exec(ctx, `
			INSERT INTO job_attempts (id, job_id, number, status, fencing_epoch, created_at, operator_id, initiator_id)
			SELECT $1, $2, $3, 'leased', $4, $5, j.operator_id, pr.created_by
			FROM job_runs j JOIN pipeline_runs pr ON pr.id = j.pipeline_id WHERE j.id = $2`, attemptID, jobID, number, epoch, now); err != nil {
			return err
		}
		var claimKey *uuid.UUID
		if requestID != uuid.Nil {
			claimKey = &requestID
		}
		if spec.NeedsOutputs == nil {
			spec.NeedsOutputs = map[string]map[string]string{}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO leases (id, attempt_id, runner_id, fencing_epoch, expires_at, acquire_request_id, issued_at, dependency_outputs)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, leaseID, attemptID, runner.ID, epoch, expires, claimKey, now, spec.NeedsOutputs); err != nil {
			return err
		}
		if err := pinPrivateBindings(ctx, tx, attemptID, spec.privateFiles); err != nil {
			return err
		}
		spec.Files = append(spec.Files, spec.privateFiles...)
		if err := pinProjectBindings(ctx, tx, attemptID, spec.projectBindings); err != nil {
			return err
		}
		spec.Files = append(spec.Files, spec.projectFiles...)
		if err := pinPlanOrigin(ctx, tx, &spec, attemptID); err != nil {
			return err
		}
		if err := pinApprovedPlan(ctx, tx, &spec, attemptID); err != nil {
			return err
		}
		if jobProtected {
			if _, err := tx.Exec(ctx, `
				INSERT INTO audit_events (id, actor_id, action, target, result, request_id, created_at)
				VALUES ($1, NULL, 'engine.protected_grant', $2, 'ok', '', $3)`,
				uuid.New(), attemptID.String(), now); err != nil {
				return err
			}
		}
		if s.Deploy != nil {
			if err := s.Deploy.OpenDeployment(ctx, tx, jobID, attemptID); err != nil {
				return err
			}
		}
		if err := s.outbox(ctx, tx, pipelineID, "job.leased", now); err != nil {
			return err
		}
		if err := s.refresh(ctx, tx, pipelineID, now); err != nil {
			return err
		}
		var instanceID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT install_id FROM platform_meta WHERE id = 1`).Scan(&instanceID); err != nil {
			return err
		}
		spec.InstanceID, spec.RunnerID = instanceID, runner.ID
		spec.AttemptID, spec.LeaseID = attemptID, leaseID
		spec.JobID, spec.JobName, spec.PipelineID = jobID, name, pipelineID
		spec.FencingEpoch, spec.ExpiresAt = epoch, expires
		grant = &spec
		return nil
	})
	if errors.Is(err, errCollisionConsumed) {
		return nil, nil
	}
	if err != nil || grant == nil {
		return grant, err
	}
	if err := s.prepareGrant(ctx, grant); err != nil {
		if cleanErr := s.abandonGrant(grant); cleanErr != nil {
			return nil, errors.Join(err, cleanErr)
		}
		return nil, err
	}
	if err := s.confirmGrant(ctx, grant); err != nil {
		if cleanErr := s.abandonGrant(grant); cleanErr != nil {
			return nil, errors.Join(err, cleanErr)
		}
		return nil, err
	}
	return grant, nil
}

// ReplayAssignment fetches an existing plan for a runner recovering persisted assignment state.
func (s *Store) ReplayAssignment(ctx context.Context, token string, key uuid.UUID) (*Grant, error) {
	if key == uuid.Nil || runnerauth.Session(ctx) == uuid.Nil {
		return nil, ErrInvalid
	}
	var grant *Grant
	err := s.tx(ctx, func(tx pgx.Tx) error {
		runner, err := s.runner(ctx, tx, token)
		if err != nil {
			return err
		}
		grant, err = s.openGrant(ctx, tx, runner.ID, key, s.now(), true)
		if err != nil || grant == nil {
			return err
		}
		if err := s.fillGrant(ctx, tx, grant, runner); err != nil {
			return err
		}
		return s.recheckLease(ctx, tx, grant, s.now())
	})
	if err != nil || grant == nil {
		return grant, err
	}
	if err := s.prepareGrant(ctx, grant); err != nil {
		if cleanErr := s.abandonGrant(grant); cleanErr != nil {
			return nil, errors.Join(err, cleanErr)
		}
		return nil, err
	}
	if err := s.confirmGrant(ctx, grant); err != nil {
		if cleanErr := s.abandonGrant(grant); cleanErr != nil {
			return nil, errors.Join(err, cleanErr)
		}
		return nil, err
	}
	if s.Deploy != nil {
		masks, err := s.Deploy.LogMasks(ctx, grant.AttemptID)
		if err != nil {
			return grant, err
		}
		grant.LogMasks = masks
	}
	return grant, nil
}

// Start confirms that the runner began the leased attempt.
func (s *Store) Start(ctx context.Context, token string, attemptID uuid.UUID, epoch int64) error {
	return s.touchAttempt(ctx, token, attemptID, epoch, func(tx pgx.Tx, attempt attemptRow, now time.Time) error {
		if !attempt.ExpiresAt.After(now) {
			if err := s.lose(ctx, tx, attempt, now); err != nil && !errors.Is(err, ErrStale) {
				return err
			}
			return commitResult{ErrStale}
		}
		if attempt.Status == "running" {
			return nil
		}
		if attempt.Status != "leased" {
			return ErrStale
		}
		if attempt.CancelRequested {
			if err := s.finishLocked(ctx, tx, attempt, now, "canceled"); err != nil {
				return err
			}
			return commitResult{ErrStale}
		}
		// A lease is not permission to run. Revocation between acquire and start
		// fails the attempt here; a job that is already running keeps its lease.
		allowed, err := executionAllowed(ctx, tx, attempt.JobID)
		if err != nil {
			return err
		}
		if !allowed {
			if err := s.finishLocked(ctx, tx, attempt, now, "failed"); err != nil {
				return err
			}
			return commitResult{ErrStale}
		}
		if s.Deploy != nil {
			if _, err := s.Deploy.Credentials(ctx, tx, attempt.JobID); err != nil {
				if errors.Is(err, deploy.ErrRevoked) || errors.Is(err, deploy.ErrForbidden) {
					if err := s.finishLocked(ctx, tx, attempt, now, "failed"); err != nil {
						return err
					}
					return commitResult{ErrStale}
				}
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE job_attempts SET status = 'running' WHERE id = $1`, attempt.ID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE job_runs SET status = 'running', version = version + 1 WHERE id = $1 AND status = 'leased'`, attempt.JobID)
		return err
	})
}

// Renew extends a live lease. An expired lease is not renewed.
func (s *Store) Renew(ctx context.Context, token string, leaseID uuid.UUID, epoch int64) (Renewal, error) {
	var renewal Renewal
	err := s.tx(ctx, func(tx pgx.Tx) error {
		runner, err := s.runner(ctx, tx, token)
		if err != nil {
			return err
		}
		var attemptID uuid.UUID
		var current int64
		var old time.Time
		var released *time.Time
		err = tx.QueryRow(ctx, `SELECT attempt_id, fencing_epoch, expires_at, released_at FROM leases WHERE id = $1 AND runner_id = $2 FOR UPDATE`, leaseID, runner.ID).Scan(&attemptID, &current, &old, &released)
		now := s.now()
		if errors.Is(err, pgx.ErrNoRows) || current != epoch || released != nil || !old.After(now) {
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			return ErrStale
		}
		renewal.ExpiresAt = now.Add(s.leaseFor())
		renewal.TTLSeconds = int(s.leaseFor() / time.Second)
		if _, err = tx.Exec(ctx, `UPDATE leases SET expires_at = $2, renewed_at = $3 WHERE id = $1`, leaseID, renewal.ExpiresAt, now); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
			SELECT j.cancel_requested FROM leases l
			JOIN job_attempts a ON a.id = l.attempt_id
			JOIN job_runs j ON j.id = a.job_id
			WHERE l.id = $1`, leaseID).Scan(&renewal.CancelRequested)
	})
	return renewal, err
}

// Finish records a terminal result. A repeated result is idempotent. A stale epoch is rejected.
func (s *Store) Finish(ctx context.Context, token string, attemptID uuid.UUID, epoch int64, result string) error {
	return s.FinishWithOutputs(ctx, token, attemptID, epoch, result, nil)
}

// FinishWithOutputs publishes declared outputs in the same transaction as success.
func (s *Store) FinishWithOutputs(ctx context.Context, token string, attemptID uuid.UUID, epoch int64, result string, outputs map[string]string) error {
	if result != "succeeded" && len(outputs) != 0 {
		return ErrInvalid
	}
	switch result {
	case "succeeded", "failed", "canceled", "unknown":
	default:
		return ErrInvalid
	}
	err := s.touchAttempt(ctx, token, attemptID, epoch, func(tx pgx.Tx, attempt attemptRow, now time.Time) error {
		if attempt.Status == "succeeded" || attempt.Status == "failed" || attempt.Status == "canceled" || attempt.Status == "unknown" || attempt.Status == "lost" {
			if attempt.Result == result && attempt.Status != "lost" {
				return nil
			}
			return ErrStale
		}
		if !attempt.ExpiresAt.After(now) {
			if err := s.lose(ctx, tx, attempt, now); err != nil && !errors.Is(err, ErrStale) {
				return err
			}
			return commitResult{ErrStale}
		}
		// A cancel that arrived while the job was running wins over a late
		// succeeded or failed report. Unknown stays unknown: the outcome is
		// not confirmed. Outputs from a canceled attempt are not published.
		if attempt.CancelRequested && result != "canceled" && result != "unknown" {
			result = "canceled"
			outputs = nil
		}
		if result == "succeeded" {
			if err := s.recordOutputs(ctx, tx, attempt, outputs); err != nil {
				return err
			}
		}
		return s.finishLocked(ctx, tx, attempt, now, result)
	})
	if err == nil {
		s.notifyAttempt(ctx, attemptID)
	}
	return err
}

func (s *Store) finishLocked(ctx context.Context, tx pgx.Tx, attempt attemptRow, now time.Time, result string) error {
	if result == "succeeded" {
		if err := s.requireArtifacts(ctx, tx, attempt); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE job_attempts SET status = $2, result = $2, finished_at = $3 WHERE id = $1`, attempt.ID, result, now); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE leases SET released_at = $2 WHERE attempt_id = $1`, attempt.ID, now); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE job_runs SET status = $2, finished_at = $3, version = version + 1 WHERE id = $1`, attempt.JobID, result, now); err != nil {
		return err
	}
	if s.Deploy != nil {
		if err := s.Deploy.Finish(ctx, tx, attempt.JobID, attempt.ID, result); err != nil {
			return err
		}
	}
	if err := s.settle(ctx, tx, attempt.PipelineID, now); err != nil {
		return err
	}
	s.closeAttempt(tx, attempt.ID)
	return s.outbox(ctx, tx, attempt.PipelineID, "job.finished", now)
}

// Recover marks expired leases lost and does not queue the job again.
func (s *Store) Recover(ctx context.Context) (int, error) {
	rows, err := s.Pool.Query(ctx, `SELECT a.id FROM job_attempts a
		JOIN leases l ON l.attempt_id = a.id
		WHERE a.status IN ('leased', 'running') AND l.released_at IS NULL AND l.expires_at <= $1`, s.now())
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return 0, err
	}
	var count int
	for _, id := range ids {
		var pipelineID uuid.UUID
		err := s.tx(ctx, func(tx pgx.Tx) error {
			attempt, err := s.attempt(ctx, tx, id)
			if err != nil {
				return err
			}
			now := s.now()
			if (attempt.Status != "leased" && attempt.Status != "running") || attempt.ExpiresAt.After(now) {
				return nil
			}
			pipelineID = attempt.PipelineID
			return s.lose(ctx, tx, attempt, now)
		})
		if err != nil && !errors.Is(err, ErrNotFound) {
			return count, err
		}
		if err == nil && pipelineID != uuid.Nil {
			count++
			s.notify(ctx, pipelineID)
		}
	}
	return count, nil
}

func (s *Store) lose(ctx context.Context, tx pgx.Tx, attempt attemptRow, now time.Time) error {
	if attempt.Status != "leased" && attempt.Status != "running" {
		return ErrStale
	}
	if _, err := tx.Exec(ctx, `UPDATE job_attempts SET status = 'lost', result = 'unknown', finished_at = $2 WHERE id = $1`, attempt.ID, now); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE leases SET released_at = $2 WHERE attempt_id = $1 AND released_at IS NULL`, attempt.ID, now); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE job_runs SET status = 'unknown', finished_at = $2, version = version + 1 WHERE id = $1`, attempt.JobID, now); err != nil {
		return err
	}
	if s.Deploy != nil {
		if err := s.Deploy.Finish(ctx, tx, attempt.JobID, attempt.ID, "unknown"); err != nil {
			return err
		}
	}
	if err := s.settle(ctx, tx, attempt.PipelineID, now); err != nil {
		return err
	}
	s.closeAttempt(tx, attempt.ID)
	return s.outbox(ctx, tx, attempt.PipelineID, "job.lost", now)
}

func (s *Store) closeAttempt(tx pgx.Tx, id uuid.UUID) {
	if bag, ok := s.closing.Load(tx); ok {
		bag.(*closeBag).add(id)
		return
	}
	s.forgetAttempt(id)
}

func (s *Store) forgetAttempt(id uuid.UUID) {
	if s.AttemptClosed != nil {
		s.AttemptClosed(id)
	}
}

type closeBag struct {
	mu  sync.Mutex
	ids []uuid.UUID
}

func (b *closeBag) add(id uuid.UUID) {
	b.mu.Lock()
	b.ids = append(b.ids, id)
	b.mu.Unlock()
}

type attemptRow struct {
	ID              uuid.UUID
	JobID           uuid.UUID
	PipelineID      uuid.UUID
	Status          string
	Epoch           int64
	Result          string
	ExpiresAt       time.Time
	RunnerID        uuid.UUID
	CancelRequested bool
}

func (s *Store) touchAttempt(ctx context.Context, token string, attemptID uuid.UUID, epoch int64, fn func(pgx.Tx, attemptRow, time.Time) error) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		runner, err := s.runner(ctx, tx, token)
		if err != nil {
			return err
		}
		attempt, err := s.attempt(ctx, tx, attemptID)
		if err != nil {
			return err
		}
		if attempt.RunnerID != runner.ID || attempt.Epoch != epoch {
			return ErrStale
		}
		return fn(tx, attempt, s.now())
	})
}

func (s *Store) attempt(ctx context.Context, tx pgx.Tx, id uuid.UUID) (attemptRow, error) {
	var attempt attemptRow
	// Serialize pipeline transitions before locking individual attempts and leases.
	if _, err := tx.Exec(ctx, `SELECT p.id FROM pipeline_runs p JOIN job_runs j ON j.pipeline_id = p.id
		JOIN job_attempts a ON a.job_id = j.id WHERE a.id = $1 FOR UPDATE OF p`, id); err != nil {
		return attempt, err
	}
	err := tx.QueryRow(ctx, `
		SELECT a.id, a.job_id, j.pipeline_id, a.status, a.fencing_epoch, a.result, l.expires_at, l.runner_id, j.cancel_requested
		FROM job_attempts a
		JOIN job_runs j ON j.id = a.job_id
		JOIN leases l ON l.attempt_id = a.id
		WHERE a.id = $1
		FOR UPDATE OF a, j, l`, id).Scan(&attempt.ID, &attempt.JobID, &attempt.PipelineID, &attempt.Status, &attempt.Epoch, &attempt.Result, &attempt.ExpiresAt, &attempt.RunnerID, &attempt.CancelRequested)
	if errors.Is(err, pgx.ErrNoRows) {
		return attemptRow{}, ErrNotFound
	}
	return attempt, err
}

func (s *Store) runner(ctx context.Context, tx pgx.Tx, token string) (Runner, error) {
	runner, err := s.authenticatedRunner(ctx, tx, token)
	if err != nil {
		return Runner{}, err
	}
	if (!runnerauth.Matches(ctx, runner.SessionID)) || (runner.ProtocolFloor >= CurrentProtocolVersion && runnerauth.Session(ctx) == uuid.Nil) {
		return Runner{}, ErrSessionBusy
	}
	return runner, nil
}

func (s *Store) authenticatedRunner(ctx context.Context, tx pgx.Tx, token string) (Runner, error) {
	var runner Runner
	var tags []byte
	var expiresAt *time.Time
	hash := identity.TokenHash(token)
	err := tx.QueryRow(ctx, `
		SELECT r.id, r.organization_id, r.name, r.tags, r.concurrency, r.status, r.protected, r.draining, r.version, r.executor,
		       r.session_id, r.session_draining, r.protocol_floor, r.last_heartbeat, r.executor_healthy, r.module_abi, r.service_abi
		FROM runners r JOIN runner_credentials c ON c.runner_id = r.id
		WHERE c.token_hash = $1
		FOR UPDATE OF r`, hash).Scan(&runner.ID, &runner.Organization, &runner.Name, &tags, &runner.Concurrency, &runner.Status, &runner.Protected, &runner.Draining, &runner.Version, &runner.Executor, &runner.SessionID, &runner.SessionDraining, &runner.ProtocolFloor, &runner.LastHeartbeat, &runner.ExecutorHealthy, &runner.ModuleABI, &runner.ServiceABI)
	if errors.Is(err, pgx.ErrNoRows) {
		return Runner{}, ErrUnauthenticated
	}
	if err != nil {
		return Runner{}, err
	}
	// The credential might have changed while this transaction waited for the runner row.
	err = tx.QueryRow(ctx, `SELECT expires_at FROM runner_credentials WHERE runner_id = $1 AND token_hash = $2`, runner.ID, hash).Scan(&expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Runner{}, ErrUnauthenticated
	}
	if err != nil {
		return Runner{}, err
	}
	if expiresAt != nil && !expiresAt.After(s.now()) {
		return Runner{}, ErrUnauthenticated
	}
	if err := json.Unmarshal(tags, &runner.Tags); err != nil {
		return Runner{}, err
	}
	return runner, nil
}

func (s *Store) openGrant(ctx context.Context, tx pgx.Tx, runnerID, requestID uuid.UUID, now time.Time, allowRunning bool) (*Grant, error) {
	var grant Grant
	var steps []byte
	var status string
	var released *time.Time
	var claimKey *uuid.UUID
	if requestID != uuid.Nil {
		claimKey = &requestID
	}
	err := tx.QueryRow(ctx, `
		SELECT a.id, l.id, j.id, j.name, j.pipeline_id, a.fencing_epoch, l.expires_at, j.image, j.steps, j.timeout_seconds,
		       pr.repository, pr.sha, a.status, l.released_at, l.dependency_outputs, (SELECT install_id FROM platform_meta WHERE id = 1)
		FROM leases l
		JOIN job_attempts a ON a.id = l.attempt_id
		JOIN job_runs j ON j.id = a.job_id
		JOIN pipeline_runs pr ON pr.id = j.pipeline_id
		WHERE l.runner_id = $1 AND (($3::uuid IS NULL AND l.acquire_request_id IS NULL
			AND l.released_at IS NULL AND l.expires_at > $2 AND a.status = 'leased') OR l.acquire_request_id = $3)
		ORDER BY l.expires_at
		LIMIT 1`, runnerID, now, claimKey).Scan(&grant.AttemptID, &grant.LeaseID, &grant.JobID, &grant.JobName, &grant.PipelineID, &grant.FencingEpoch, &grant.ExpiresAt, &grant.Image, &steps, &grant.TimeoutSeconds, &grant.Repository, &grant.SHA, &status, &released, &grant.NeedsOutputs, &grant.InstanceID)
	if err == nil {
		if (status != "leased" && !(allowRunning && status == "running")) || released != nil || !grant.ExpiresAt.After(s.now()) {
			return nil, ErrStale
		}
		if err = json.Unmarshal(steps, &grant.Steps); err != nil {
			return nil, err
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	grant.RunnerID = runnerID
	return &grant, nil
}

func (s *Store) confirmGrant(ctx context.Context, grant *Grant) error {
	if grant == nil || grant.AttemptID == uuid.Nil {
		return nil
	}
	var live bool
	err := s.Pool.QueryRow(ctx, `
		SELECT true
		FROM job_attempts a
		JOIN leases l ON l.attempt_id = a.id AND l.released_at IS NULL
		JOIN runners r ON r.id = l.runner_id
		JOIN job_runs j ON j.id = a.job_id
		JOIN pipeline_runs pr ON pr.id = j.pipeline_id
		WHERE a.id = $1 AND l.id = $2 AND a.fencing_epoch = $3 AND l.runner_id = $4
		AND a.status IN ('leased', 'running') AND l.expires_at > $5 AND r.status <> 'revoked'
		AND (a.status <> 'leased' OR (NOT j.cancel_requested AND NOT pr.cancel_requested))
 AND (NOT $6 OR EXISTS(SELECT FROM repositories r JOIN git_integrations i ON i.id=r.integration_id
 WHERE r.project_id=pr.project_id AND r.clone_url=pr.repository AND `+SourceSQL+`=pr.system_context->>'git_source'
 AND r.removed_at IS NULL AND NOT r.archived AND i.status='active'))`,
		grant.AttemptID, grant.LeaseID, grant.FencingEpoch, grant.RunnerID, s.now(), s.Checkout != nil && grant.Repository != "").Scan(&live)
	if err != nil {
		return ErrStale
	}
	return nil
}

func (s *Store) abandonGrant(grant *Grant) error {
	if grant == nil || grant.AttemptID == uuid.Nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.tx(ctx, func(tx pgx.Tx) error {
		attempt, err := s.attempt(ctx, tx, grant.AttemptID)
		if err != nil {
			return err
		}
		if attempt.Status != "leased" {
			return nil
		}
		if grant.FencingEpoch != 0 && attempt.Epoch != grant.FencingEpoch {
			return nil
		}
		if grant.RunnerID != uuid.Nil && attempt.RunnerID != grant.RunnerID {
			return nil
		}
		return s.finishLocked(ctx, tx, attempt, s.now(), "failed")
	})
}

func (s *Store) attachEnv(ctx context.Context, grant *Grant) error {
	shell, err := s.finishSystem(ctx, grant)
	if err != nil {
		return err
	}
	typed, _ := ctx.Value(secretCapabilityKey{}).(bool)
	if grant.SecretScope != nil && (!typed || s.AttemptEnvironment == nil) {
		return ErrUnsupported
	}
	env := map[string]string{}
	for key, value := range grant.Env {
		env[key] = value
	}
	if s.AttemptEnvironment != nil || s.Environment != nil {
		var loaded map[string]string
		var err error
		if s.AttemptEnvironment != nil {
			var resolved variables.Resolved
			scope := variables.AttemptScope{LeaseID: grant.LeaseID, Epoch: grant.FencingEpoch, RunnerID: grant.RunnerID}
			if grant.Language == "3" {
				scope.Filter = true
				scope.Only = requestedSecrets(grant)
			}
			resolved, err = s.AttemptEnvironment(variables.WithAttemptScope(ctx, scope), grant.AttemptID, typed)
			loaded = resolved.Env
			if typed && err == nil {
				grant.TypedSecrets = true
				grant.Secrets = resolved.Secrets
				grant.SecretFiles = resolved.Files
				for name := range env {
					delete(grant.Secrets, name)
					delete(grant.SecretFiles, name)
				}
				for _, name := range grant.Locked {
					grant.Secrets[name] = env[name]
					delete(env, name)
				}
				for name := range grant.Secrets {
					grant.Locked = append(grant.Locked, name)
					delete(loaded, name)
				}
				for name := range grant.SecretFiles {
					grant.Locked = append(grant.Locked, name)
				}
				requested := requestedSecrets(grant)
				if grant.SecretScope != nil {
					for name := range grant.Secrets {
						if _, allowed := requested[name]; !allowed {
							delete(grant.Secrets, name)
						}
					}
					for name := range grant.SecretFiles {
						if _, allowed := requested[name]; !allowed {
							delete(grant.SecretFiles, name)
						}
					}
				}
				grant.SecretErrors = requestedSecretErrors(grant, requested, resolved.Denied)
			}
		} else {
			loaded, err = s.Environment(ctx, grant.JobID)
		}
		if err != nil {
			return err
		}
		for key, value := range loaded {
			if _, exists := env[key]; exists {
				continue
			}
			env[key] = value
			grant.Locked = append(grant.Locked, key)
		}
	}
	// Version 3 stores the job environment on the job. Version 1 and 2 store it on
	// the first step. Project variables, including protected ones, stay ahead of the plan.
	overlay := map[string]string{}
	if grant.Language == "3" {
		overlay = grant.JobEnv
	} else if len(grant.Steps) > 0 {
		overlay = grant.Steps[0].Env
	}
	for key, value := range overlay {
		if _, exists := env[key]; exists {
			continue
		}
		env[key] = value
	}
	if grant.ManagedState != "" {
		names := []string{"TF_HTTP_PASSWORD"}
		if grant.SecretScope != nil {
			for _, name := range *grant.SecretScope {
				if name != "TF_HTTP_PASSWORD" {
					names = append(names, name)
				}
			}
		}
		grant.SecretScope = &names
		if grant.SecretErrors == nil {
			grant.SecretErrors = map[string]string{}
		}
		s.attachManagedState(ctx, grant, env)
	}
	for _, name := range sysenv.Names() {
		if shell == nil {
			break
		}
		env[name] = shell[name]
		if !slices.Contains(grant.Locked, name) {
			grant.Locked = append(grant.Locked, name)
		}
	}
	grant.Env = env
	return nil
}

func (s *Store) attachManagedState(ctx context.Context, grant *Grant, env map[string]string) {
	if s.ManagedStateEnv == nil || !grant.TypedSecrets {
		grant.SecretErrors["TF_HTTP_PASSWORD"] = "managed state is unavailable"
		return
	}
	binding, err := s.ManagedStateEnv(ctx, grant.AttemptID, grant.ManagedState)
	if err != nil {
		grant.SecretErrors["TF_HTTP_PASSWORD"] = "managed state is unavailable for this attempt"
		return
	}
	if grant.Secrets == nil {
		grant.Secrets = map[string]string{}
	}
	for name, value := range binding {
		delete(grant.SecretFiles, name)
		delete(grant.SecretErrors, name)
		grant.Locked = append(grant.Locked, name)
		if name == "TF_HTTP_PASSWORD" {
			delete(env, name)
			grant.Secrets[name] = value
		} else {
			delete(grant.Secrets, name)
			env[name] = value
		}
	}
}

func requestedSecrets(grant *Grant) map[string]struct{} {
	out := map[string]struct{}{}
	if grant.SecretScope != nil {
		for _, name := range *grant.SecretScope {
			out[name] = struct{}{}
		}
	}
	var visit func([]compiler.Step)
	visit = func(steps []compiler.Step) {
		for _, step := range steps {
			for _, name := range step.ShellSecrets {
				out[name] = struct{}{}
			}
			for _, ref := range step.SecretRefs {
				out[ref.Name] = struct{}{}
			}
			visit(step.Children)
		}
	}
	visit(grant.Steps)
	return out
}

func requestedSecretErrors(grant *Grant, requested map[string]struct{}, denied map[string]string) map[string]string {
	out := map[string]string{}
	for name := range requested {
		if _, exists := grant.Secrets[name]; exists {
			continue
		}
		if _, exists := grant.SecretFiles[name]; exists {
			continue
		}
		reason := denied[name]
		if reason == "" {
			reason = "the secret was not found"
		}
		out[name] = reason
	}
	return out
}

func (s *Store) applyDeployment(ctx context.Context, tx pgx.Tx, grant *Grant) error {
	if grant == nil {
		return nil
	}
	if s.Deploy == nil {
		if grant.requiresPlan {
			return deploy.ErrForbidden
		}
		return nil
	}
	creds, err := s.Deploy.Credentials(ctx, tx, grant.JobID)
	if err != nil {
		return err
	}
	if grant.requiresPlan {
		if creds.InfrastructurePlan == nil {
			return deploy.ErrRevoked
		}
		grant.approvedPlan = creds.InfrastructurePlan
		grant.ApprovedPlanReport = &creds.InfrastructurePlan.Report
		if err := applyPlanDigest(grant, grant.approvedPlan.ObjectID, grant.approvedPlan.SHA256, grant.approvedPlan.ApplyStep); err != nil {
			return err
		}
	}
	if grant.Env == nil {
		grant.Env = map[string]string{}
	}
	for key, value := range creds.Env {
		grant.Env[key] = value
	}
	grant.Locked = append(grant.Locked, creds.Locked...)
	grant.Services = creds.Services
	grant.NetworkEnforced = creds.NetworkEnforced
	grant.JobCA = creds.JobCA
	grant.HTTPProxy = creds.HTTPProxy
	grant.HTTPSProxy = creds.HTTPSProxy
	grant.NoProxy = creds.NoProxy
	grant.DNS = append([]string{}, creds.DNS...)
	grant.KnownHosts = creds.KnownHosts
	return nil
}

func (s *Store) recheckLease(ctx context.Context, tx pgx.Tx, grant *Grant, now time.Time) error {
	if grant == nil {
		return nil
	}
	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM job_runs WHERE id = $1`, grant.JobID).Scan(&status); err != nil {
		return err
	}
	if status != "leased" {
		return nil
	}
	allowed, err := executionAllowed(ctx, tx, grant.JobID)
	if err != nil {
		return err
	}
	if !allowed {
		err = deploy.ErrRevoked
	} else if s.Deploy != nil {
		err = s.applyDeployment(ctx, tx, grant)
	}
	if err != nil {
		if errors.Is(err, deploy.ErrRevoked) || errors.Is(err, deploy.ErrForbidden) {
			attempt, loadErr := s.attempt(ctx, tx, grant.AttemptID)
			if loadErr != nil {
				return loadErr
			}
			if err := s.finishLocked(ctx, tx, attempt, now, "failed"); err != nil {
				return err
			}
			return commitResult{err: errCollisionConsumed}
		}
		return err
	}
	return nil
}

func (s *Store) prepareGrant(ctx context.Context, grant *Grant) error {
	if s.Checkout != nil && grant.Repository != "" {
		user, secret, err := s.Checkout(ctx, grant.PipelineID)
		if err != nil || strings.ContainsAny(secret, "\r\n") || strings.ContainsAny(user, "\r\n") {
			return ErrConflict
		}
		grant.CheckoutUser, grant.CheckoutSecret = user, secret
	}
	return s.attachEnv(ctx, grant)
}

func (s *Store) fillGrant(ctx context.Context, tx pgx.Tx, grant *Grant, runner Runner) error {
	spec, err := s.jobSpec(ctx, tx, grant.JobID, runner, false)
	if err != nil {
		return err
	}
	grant.ManagedState = spec.ManagedState
	grant.Artifacts = spec.Artifacts
	grant.Files = spec.Files
	grant.PrivatePublish = spec.PrivatePublish
	grant.PlanProducer = spec.PlanProducer
	private, err := readPrivateBindings(ctx, tx, grant.AttemptID)
	if err != nil {
		return err
	}
	grant.Files = append(grant.Files, private...)
	projectFiles, err := readProjectBindings(ctx, tx, grant.AttemptID)
	if err != nil {
		return err
	}
	grant.Files = append(grant.Files, projectFiles...)
	grant.StoragePublish = spec.StoragePublish
	grant.privateFiles = private
	grant.requiresPlan = spec.requiresPlan
	if err := readApprovedPlan(ctx, tx, grant); err != nil {
		return err
	}
	grant.UseDocker = spec.UseDocker
	grant.Language = spec.Language
	grant.JobOutputDecls = spec.JobOutputDecls
	grant.SecretScope = spec.SecretScope
	grant.JobEnv = spec.JobEnv
	grant.Environment = spec.Environment
	grant.Inputs = spec.Inputs
	grant.Matrix = spec.Matrix
	grant.Shell = spec.Shell
	grant.Workdir = spec.Workdir
	grant.FinallyTimeoutSeconds = spec.FinallyTimeoutSeconds
	return nil
}

func (s *Store) jobSpec(ctx context.Context, tx pgx.Tx, jobID uuid.UUID, runner Runner, loadOutputs bool) (Grant, error) {
	var spec Grant
	var steps, tags, needs, compiled []byte
	var pipelineID uuid.UUID
	var name, trigger, ref string
	var jobProtected bool
	err := tx.QueryRow(ctx, `
		SELECT j.image, j.steps, j.timeout_seconds, j.tags, j.needs, j.name, j.protected, pr.id, pr.repository, pr.sha, pr.trigger_source, pr.git_ref, s.compiled
		FROM job_runs j
		JOIN pipeline_runs pr ON pr.id = j.pipeline_id
		JOIN pipeline_snapshots s ON s.id = pr.snapshot_id
		WHERE j.id = $1`, jobID).Scan(&spec.Image, &steps, &spec.TimeoutSeconds, &tags, &needs, &name, &jobProtected, &pipelineID, &spec.Repository, &spec.SHA, &trigger, &ref, &compiled)
	if err != nil {
		return Grant{}, err
	}
	if err := json.Unmarshal(steps, &spec.Steps); err != nil {
		return Grant{}, err
	}
	if spec.Steps == nil {
		spec.Steps = []compiler.Step{}
	}
	var tagList []string
	_ = json.Unmarshal(tags, &tagList)
	if containsTag(tagList, dockerSocketTag) && socketAllowed(jobProtected, runner.Protected, runner.Tags, trigger, ref) {
		spec.UseDocker = true
	}
	var dependencies []string
	_ = json.Unmarshal(needs, &dependencies)
	var snapshot compiler.Snapshot
	if json.Unmarshal(compiled, &snapshot) == nil {
		spec.Inputs = snapshot.Inputs
		for _, job := range snapshot.Jobs {
			if job.Name != name {
				continue
			}
			spec.Artifacts = append([]string{}, job.Artifacts...)
			spec.PrivatePublish = job.DataPublish
			spec.StoragePublish = job.StoragePublish
			spec.PlanProducer = job.PlanProducer
			spec.requiresPlan = job.ApprovedPlan != nil
			if job.PlanProducer && loadOutputs {
				var available bool
				err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM infrastructure_states st JOIN pipeline_runs pr ON pr.project_id=st.project_id
					WHERE pr.id=$1 AND pr.protected AND st.name=$2)`, pipelineID, job.ManagedState).Scan(&available)
				if err != nil {
					return Grant{}, err
				}
				if !available {
					return Grant{}, ErrPrivateInput
				}
			}
			spec.Language = job.Language
			spec.Environment = job.Environment
			spec.Matrix = job.Matrix
			spec.JobOutputDecls = job.Outputs
			if job.UsesJobOutputs && loadOutputs {
				needsOutputs, err := dependencyOutputs(ctx, tx, pipelineID, dependencies)
				if err != nil {
					return Grant{}, err
				}
				spec.NeedsOutputs = needsOutputs
			}
			spec.SecretScope = job.SecretScope
			spec.ManagedState = job.ManagedState
			spec.JobEnv = job.Env
			spec.Shell = job.Shell
			spec.Workdir = job.Workdir
			spec.FinallyTimeoutSeconds = job.FinallyTimeoutSeconds
			files, err := s.dependencyFiles(ctx, tx, pipelineID, dependencies, job.Dotenv)
			if err != nil {
				return Grant{}, err
			}
			spec.Files = files
			if loadOutputs && len(job.DataConsume) > 0 {
				spec.privateFiles, err = privateDependencies(ctx, tx, pipelineID, jobProtected || runner.Protected, job.DataConsume, files)
				if err != nil {
					return Grant{}, err
				}
			}
			if loadOutputs {
				other := append(append([]GrantFile{}, spec.Files...), spec.privateFiles...)
				spec.projectBindings, spec.projectFiles, err = projectStorageContracts(ctx, tx, pipelineID, jobID, jobProtected && runner.Protected, job, other)
				if err != nil {
					return Grant{}, err
				}
			}
		}
	}
	return spec, nil
}

func (s *Store) requireArtifacts(ctx context.Context, tx pgx.Tx, attempt attemptRow) error {
	var name string
	var compiled []byte
	if err := tx.QueryRow(ctx, `
		SELECT j.name, s.compiled
		FROM job_runs j
		JOIN pipeline_runs pr ON pr.id = j.pipeline_id
		JOIN pipeline_snapshots s ON s.id = pr.snapshot_id
		WHERE j.id = $1`, attempt.JobID).Scan(&name, &compiled); err != nil {
		return err
	}
	var snapshot compiler.Snapshot
	if json.Unmarshal(compiled, &snapshot) != nil {
		return ErrInvalid
	}
	var paths []string
	var private []string
	var environment string
	var storageCount int
	for _, job := range snapshot.Jobs {
		if job.Name == name {
			paths = append(paths, job.Artifacts...)
			environment = job.Environment
			storageCount = len(job.StoragePublish)
			for _, item := range job.DataPublish {
				private = append(private, item.Name)
			}
		}
	}
	if strings.Contains(strings.Join(paths, "\n"), "${{") {
		resolved, err := s.materializeArtifacts(ctx, tx, attempt.JobID, name, environment, paths)
		if err != nil {
			return ErrInvalid
		}
		paths = resolved
	}
	if storageCount > 0 {
		var count int
		err := tx.QueryRow(ctx, `SELECT count(*) FROM project_storage_versions
			WHERE attempt_id=$1 AND published_at IS NOT NULL AND cleanup_claim_until IS NULL`, attempt.ID).Scan(&count)
		if err != nil {
			return err
		}
		if count != storageCount {
			return ErrInvalid
		}
	}
	if len(private) > 0 {
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM private_job_objects
			WHERE producer_attempt_id=$1 AND name=ANY($2::text[]) AND published_at IS NOT NULL AND cleanup_claim_until IS NULL`,
			attempt.ID, private).Scan(&count); err != nil {
			return err
		}
		if count != len(private) {
			return ErrInvalid
		}
	}
	if len(paths) == 0 {
		return nil
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM artifacts WHERE attempt_id = $1 AND path = ANY($2::text[])`, attempt.ID, paths).Scan(&count); err != nil {
		return err
	}
	if count != len(paths) {
		return ErrInvalid
	}
	return nil
}

func (s *Store) dependencyFiles(ctx context.Context, tx pgx.Tx, pipelineID uuid.UUID, needs []string, dotenv []string) ([]GrantFile, error) {
	if len(needs) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT j.name, a.id, a.path, a.sha256
		FROM artifacts a
		JOIN job_runs j ON j.id = a.job_id
		JOIN job_attempts att ON att.id = a.attempt_id
		WHERE j.pipeline_id = $1 AND j.name = ANY($2) AND j.status = 'succeeded'
		AND att.status = 'succeeded' AND att.result = 'succeeded'
		AND att.number = (
			SELECT max(number) FROM job_attempts
			WHERE job_id = j.id AND status = 'succeeded' AND result = 'succeeded'
		)
		AND a.expires_at > $3
		ORDER BY j.name, a.path`, pipelineID, needs, s.now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type stored struct {
		name string
		file GrantFile
	}
	var storedFiles []stored
	for rows.Next() {
		var item stored
		if err := rows.Scan(&item.name, &item.file.ID, &item.file.Path, &item.file.SHA256); err != nil {
			return nil, err
		}
		storedFiles = append(storedFiles, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	byPath := map[string]GrantFile{}
	var order []string
	for _, name := range needs {
		for _, item := range storedFiles {
			if item.name != name {
				continue
			}
			if _, ok := byPath[item.file.Path]; ok {
				return nil, ErrArtifactCollision
			}
			order = append(order, item.file.Path)
			item.file.Dotenv = containsValue(dotenv, item.file.Path)
			byPath[item.file.Path] = item.file
		}
	}
	files := make([]GrantFile, 0, len(order))
	for _, path := range order {
		files = append(files, byPath[path])
	}
	return files, nil
}

func containsValue(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// SettleApproval propagates gate decisions to dependents and the event outbox.
func (s *Store) SettleApproval(ctx context.Context, tx pgx.Tx, pipelineID uuid.UUID, now time.Time) error {
	if err := s.settle(ctx, tx, pipelineID, now); err != nil {
		return err
	}
	return s.outbox(ctx, tx, pipelineID, "job.updated", now)
}

func (s *Store) settle(ctx context.Context, tx pgx.Tx, pipelineID uuid.UUID, now time.Time) error {
	for {
		jobs, err := s.jobs(ctx, tx, pipelineID)
		if err != nil {
			return err
		}
		byName := map[string]jobRow{}
		for _, job := range jobs {
			byName[job.Name] = job
		}
		changed := false
		for _, job := range jobs {
			if job.Status != "pending" {
				continue
			}
			next := ""
			if blocked(job, byName) {
				next = "skipped"
			} else if satisfied(job, jobs) {
				next = "queued"
				if job.Manual {
					next = "manual"
				}
			}
			if next == "" {
				continue
			}
			if s.Deploy != nil && next != "skipped" {
				decided, err := s.Deploy.Place(ctx, tx, job.ID, next)
				if err != nil {
					return err
				}
				next = decided
			}
			var finished *time.Time
			if next == "skipped" || deploy.TerminalStatus(next) {
				finished = &now
			}
			if _, err := tx.Exec(ctx, `UPDATE job_runs SET status = $2, finished_at = $3, version = version + 1 WHERE id = $1 AND version = $4`, job.ID, next, finished, job.Version); err != nil {
				return err
			}
			changed = true
		}
		if !changed {
			break
		}
	}
	return s.refresh(ctx, tx, pipelineID, now)
}

func satisfied(job jobRow, jobs []jobRow) bool {
	byName := map[string]jobRow{}
	for _, item := range jobs {
		byName[item.Name] = item
	}
	for _, need := range job.Needs {
		other, ok := byName[need]
		if !ok {
			return false
		}
		switch other.Status {
		case "succeeded", "skipped":
		case "failed", "approval_rejected", "approval_expired":
			if !other.AllowFailure {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func blocked(job jobRow, byName map[string]jobRow) bool {
	for _, need := range job.Needs {
		other := byName[need]
		if other.Status == "canceled" || other.Status == "skipped" || ((other.Status == "failed" || other.Status == "approval_rejected" || other.Status == "approval_expired") && !other.AllowFailure) {
			return true
		}
	}
	return false
}

func (s *Store) refresh(ctx context.Context, tx pgx.Tx, pipelineID uuid.UUID, now time.Time) error {
	jobs, err := s.jobs(ctx, tx, pipelineID)
	if err != nil {
		return err
	}
	var cancel bool
	if err := tx.QueryRow(ctx, `SELECT cancel_requested FROM pipeline_runs WHERE id = $1`, pipelineID).Scan(&cancel); err != nil {
		return err
	}
	facts := make([]JobFact, len(jobs))
	for i, job := range jobs {
		facts[i] = JobFact{Status: job.Status, Manual: job.Manual, Optional: job.Optional, AllowFailure: job.AllowFailure}
	}
	status := PipelineStatus(facts, cancel)
	finished := status == "succeeded" || status == "failed" || status == "canceled" || status == "unknown"
	if finished {
		_, err = tx.Exec(ctx, `UPDATE pipeline_runs SET status = $2, finished_at = coalesce(finished_at, $3) WHERE id = $1`, pipelineID, status, now)
	} else {
		_, err = tx.Exec(ctx, `UPDATE pipeline_runs SET status = $2, finished_at = NULL WHERE id = $1`, pipelineID, status)
	}
	return err
}

func (s *Store) jobs(ctx context.Context, tx pgx.Tx, pipelineID uuid.UUID) ([]jobRow, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, pipeline_id, name, stage, status, manual, optional, allow_failure, needs, tags, version, cancel_requested
		FROM job_runs WHERE pipeline_id = $1 ORDER BY name`, pipelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanJobs(rows, false)
}

func scanJobs(rows pgx.Rows, includeSteps bool) ([]jobRow, error) {
	var jobs []jobRow
	for rows.Next() {
		var job jobRow
		var needs, tags []byte
		fields := []any{&job.ID, &job.PipelineID, &job.Name, &job.Stage, &job.Status, &job.Manual, &job.Optional, &job.AllowFailure, &needs, &tags, &job.Version, &job.CancelRequested}
		if includeSteps {
			fields = append(fields, &job.Steps, &job.PathReason)
		}
		if err := rows.Scan(fields...); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(needs, &job.Needs); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(tags, &job.Tags); err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}

func (s *Store) withRun(ctx context.Context, actor, runID uuid.UUID, permission string, fn func(pgx.Tx, []jobRow) error) error {
	var projectID uuid.UUID
	err := s.Pool.QueryRow(ctx, `SELECT project_id FROM pipeline_runs WHERE id = $1`, runID).Scan(&projectID)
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
	if !project.Allows(permission) {
		return identity.ErrForbidden
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT id FROM pipeline_runs WHERE id = $1 FOR UPDATE`, runID); err != nil {
			return err
		}
		jobs, err := s.jobs(ctx, tx, runID)
		if err != nil {
			return err
		}
		return fn(tx, jobs)
	})
}

func (s *Store) withJob(ctx context.Context, actor, jobID uuid.UUID, permission string, fn func(pgx.Tx, jobRow, []jobRow) error) error {
	var pipelineID uuid.UUID
	err := s.Pool.QueryRow(ctx, `SELECT pipeline_id FROM job_runs WHERE id = $1`, jobID).Scan(&pipelineID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return s.withRun(ctx, actor, pipelineID, permission, func(tx pgx.Tx, jobs []jobRow) error {
		for _, job := range jobs {
			if job.ID == jobID {
				return fn(tx, job, jobs)
			}
		}
		return ErrNotFound
	})
}

func (s *Store) loadRun(ctx context.Context, q queryer, runID uuid.UUID) (Run, error) {
	var run Run
	var definitionID string
	var systemRaw []byte
	err := q.QueryRow(ctx, `
		SELECT r.id, r.project_id, r.number, r.status, r.cancel_requested, r.created_at, r.finished_at, r.sha,
		       coalesce(s.compiled->'stages', '[]'::jsonb), coalesce(s.compiled->>'name', ''), r.git_ref, r.trigger_source,
		       CASE WHEN r.trigger_source = 'webhook' THEN r.trigger_actor ELSE u.display_name END,
		       r.protected, r.trust_reason, coalesce(r.diff_resolution->>'warning', ''), coalesce(s.compiled->'inputs', '[]'::jsonb),
		       coalesce(r.definition_id::text, ''), coalesce(r.system_context, '{}'::jsonb)
		FROM pipeline_runs r JOIN pipeline_snapshots s ON s.id = r.snapshot_id
		JOIN users u ON u.id = r.created_by
		WHERE r.id = $1`, runID).
		Scan(&run.ID, &run.ProjectID, &run.Number, &run.Status, &run.CancelRequested, &run.CreatedAt, &run.FinishedAt, &run.SHA, &run.Stages, &run.Name, &run.Ref, &run.Trigger, &run.Initiator, &run.Protected, &run.TrustReason, &run.PathWarning, &run.Inputs, &definitionID, &systemRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		return Run{}, ErrNotFound
	}
	if err != nil {
		return Run{}, err
	}
	run.System = runSystem(run, definitionID, systemRaw, s.PublicURL)
	rows, err := q.Query(ctx, `
		SELECT j.id, j.pipeline_id, j.name, j.stage, j.status, j.manual, j.optional, j.allow_failure, j.needs, j.tags, j.version, j.cancel_requested,
		       ARRAY(SELECT coalesce(value->>'name', '') FROM jsonb_array_elements(j.steps) WITH ORDINALITY AS step(value, position) ORDER BY position),
		       CASE WHEN g.reason IN ('changes', 'path_filter_unavailable') THEN g.reason ELSE '' END
		FROM job_runs j LEFT JOIN job_gates g ON g.job_id = j.id
		WHERE j.pipeline_id = $1 ORDER BY j.stage, j.name`, runID)
	if err != nil {
		return Run{}, err
	}
	defer rows.Close()
	jobs, err := scanJobs(rows, true)
	if err != nil {
		return Run{}, err
	}
	var reasons map[uuid.UUID][]string
	var locks map[uuid.UUID]string
	for _, job := range jobs {
		if job.Status == "queued" && reasons == nil {
			reasons, err = s.queueReasons(ctx, q, runID)
			if err != nil {
				return Run{}, err
			}
		}
		if job.Status == "waiting_lock" && locks == nil {
			locks, err = s.lockWaitReasons(ctx, q, runID)
			if err != nil {
				return Run{}, err
			}
		}
	}
	presentation, err := jobPresentation(ctx, q, runID)
	if err != nil {
		return Run{}, err
	}
	waits, err := jobWaitStarts(ctx, q, runID)
	if err != nil {
		return Run{}, err
	}
	now := s.now()
	run.Jobs = make([]Job, 0, len(jobs))
	index := make(map[uuid.UUID]int, len(jobs))
	for _, job := range jobs {
		index[job.ID] = len(run.Jobs)
		factors := reasons[job.ID]
		reason := ""
		if len(factors) > 0 {
			reason = factors[0]
		}
		switch job.Status {
		case "pending":
			reason = "dependencies"
			factors = []string{reason}
		case "manual":
			reason = "manual_action"
			factors = []string{reason}
		case "awaiting_approval":
			reason = "approval"
			factors = []string{reason}
		case "waiting_lock":
			reason = locks[job.ID]
			if reason == "" {
				reason = "resource_lock"
			}
			factors = []string{reason}
		}
		view := Job{ID: job.ID, Name: job.Name, Stage: job.Stage, Status: job.Status, Manual: job.Manual, Optional: job.Optional, AllowFailure: job.AllowFailure, Needs: nonNil(job.Needs), CancelRequested: job.CancelRequested, Attempts: []Attempt{}, Steps: job.Steps, QueueReason: reason, QueueReasons: factors, PathReason: job.PathReason}
		if start, ok := waits[job.ID]; ok && waitingStatus(job.Status) {
			wait := now.Sub(start).Milliseconds()
			if wait < 0 {
				wait = 0
			}
			view.QueueWaitMS = &wait
		}
		if meta, ok := presentation[job.Name]; ok {
			view.Group = meta.Group
			view.LogicalName = meta.LogicalName
			view.InstanceKey = meta.InstanceKey
			view.DisplayName = meta.DisplayName
			view.Environment = meta.Environment
			view.Matrix = meta.Matrix
			view.GroupKey = presentationKey(job.Stage, meta.Group, meta.LogicalName)
		}
		run.Jobs = append(run.Jobs, view)
	}
	attempts, err := q.Query(ctx, `
		SELECT a.job_id, a.id, a.number, a.status, a.fencing_epoch, a.result, a.created_at, a.finished_at, coalesce(r.name, '')
		FROM job_attempts a
		JOIN job_runs j ON j.id = a.job_id
		LEFT JOIN leases l ON l.attempt_id = a.id
		LEFT JOIN runners r ON r.id = l.runner_id
		WHERE j.pipeline_id = $1
		ORDER BY a.job_id, a.number`, runID)
	if err != nil {
		return Run{}, err
	}
	defer attempts.Close()
	for attempts.Next() {
		var jobID uuid.UUID
		var attempt Attempt
		if err := attempts.Scan(&jobID, &attempt.ID, &attempt.Number, &attempt.Status, &attempt.FencingEpoch, &attempt.Result, &attempt.CreatedAt, &attempt.FinishedAt, &attempt.Runner); err != nil {
			return Run{}, err
		}
		if jobIndex, ok := index[jobID]; ok {
			run.Jobs[jobIndex].Attempts = append(run.Jobs[jobIndex].Attempts, attempt)
		}
	}
	if err := attempts.Err(); err != nil {
		return Run{}, err
	}
	return run, nil
}

type planMeta struct {
	Group       string
	LogicalName string
	InstanceKey string
	DisplayName string
	Environment string
	Matrix      map[string]string
}

func presentationKey(stage, group, logical string) string {
	if group != "" {
		return stage + "/" + group
	}
	if logical != "" {
		return stage + "/matrix/" + logical
	}
	return ""
}

func jobPresentation(ctx context.Context, q queryer, runID uuid.UUID) (map[string]planMeta, error) {
	rows, err := q.Query(ctx, `
		SELECT coalesce(spec->>'name', ''),
		       coalesce(spec->>'group', ''),
		       coalesce(spec->>'logical_name', ''),
		       coalesce(spec->>'instance_key', ''),
		       coalesce(spec->>'display_name', ''),
		       coalesce(spec->>'environment', ''),
		       coalesce(spec->'matrix', '{}'::jsonb)
		FROM pipeline_runs r
		JOIN pipeline_snapshots s ON s.id = r.snapshot_id
		CROSS JOIN LATERAL jsonb_array_elements(
			CASE WHEN jsonb_typeof(s.compiled->'jobs') = 'array' THEN s.compiled->'jobs' ELSE '[]'::jsonb END
		) AS spec
		WHERE r.id = $1`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]planMeta{}
	for rows.Next() {
		var name string
		var meta planMeta
		var matrix []byte
		if err := rows.Scan(&name, &meta.Group, &meta.LogicalName, &meta.InstanceKey, &meta.DisplayName, &meta.Environment, &matrix); err != nil {
			return nil, err
		}
		if name == "" {
			continue
		}
		if len(matrix) > 0 && string(matrix) != "{}" && string(matrix) != "null" {
			if err := json.Unmarshal(matrix, &meta.Matrix); err != nil {
				return nil, err
			}
		}
		out[name] = meta
	}
	return out, rows.Err()
}

type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type commitResult struct{ err error }

func (e commitResult) Error() string { return e.err.Error() }
func (e commitResult) Unwrap() error { return e.err }

func (s *Store) tx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	bag := &closeBag{}
	s.closing.Store(tx, bag)
	defer s.closing.Delete(tx)
	err = fn(tx)
	var done commitResult
	if errors.As(err, &done) {
		if cerr := tx.Commit(ctx); cerr != nil {
			return cerr
		}
		s.forgetClosed(bag)
		return done.err
	}
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.forgetClosed(bag)
	return nil
}

func (s *Store) forgetClosed(bag *closeBag) {
	bag.mu.Lock()
	ids := append([]uuid.UUID(nil), bag.ids...)
	bag.mu.Unlock()
	for _, id := range ids {
		s.forgetAttempt(id)
	}
}

func (s *Store) notify(ctx context.Context, pipelineID uuid.UUID) {
	if s.Changed != nil && pipelineID != uuid.Nil {
		s.Changed(ctx, pipelineID)
	}
}

func (s *Store) notifyAttempt(ctx context.Context, attemptID uuid.UUID) {
	var pipelineID uuid.UUID
	if err := s.Pool.QueryRow(ctx, `SELECT j.pipeline_id FROM job_attempts a JOIN job_runs j ON j.id = a.job_id WHERE a.id = $1`, attemptID).Scan(&pipelineID); err != nil {
		return
	}
	s.notify(ctx, pipelineID)
}

func (s *Store) outbox(ctx context.Context, tx pgx.Tx, pipelineID uuid.UUID, kind string, now time.Time) error {
	if _, err := tx.Exec(ctx, `SELECT pg_notify('aflow_queue', $1)`, pipelineID.String()); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO event_outbox (id, pipeline_id, kind, payload, created_at) VALUES ($1, $2, $3, '{}'::jsonb, $4)`, uuid.New(), pipelineID, kind, now)
	return err
}

func (s *Store) audit(ctx context.Context, tx pgx.Tx, actor uuid.UUID, action, target, requestID string, now time.Time) error {
	_, err := tx.Exec(ctx, `INSERT INTO audit_events (id, actor_id, action, target, result, request_id, created_at) VALUES ($1, $2, $3, $4, 'ok', $5, $6)`, uuid.New(), actor, action, target, requestID, now)
	return err
}

func waitingStatus(status string) bool {
	switch status {
	case "queued", "pending", "manual", "awaiting_approval", "waiting_lock":
		return true
	default:
		return false
	}
}

func jobWaitStarts(ctx context.Context, q queryer, runID uuid.UUID) (map[uuid.UUID]time.Time, error) {
	rows, err := q.Query(ctx, `SELECT id, coalesce(queued_at, created_at) FROM job_runs WHERE pipeline_id=$1`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]time.Time{}
	for rows.Next() {
		var id uuid.UUID
		var start time.Time
		if err := rows.Scan(&id, &start); err != nil {
			return nil, err
		}
		out[id] = start
	}
	return out, rows.Err()
}

func nullableUUID(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

// executionAllowed revalidates the initiator and any later Play/Retry operator
// before issuing an attempt. An already running attempt continues under its
// separate execution lease until cancel, revoke, or expiry.
func executionAllowed(ctx context.Context, tx pgx.Tx, jobID uuid.UUID) (bool, error) {
	var initiator, operator identity.Project
	var protected bool
	var trigger, action string
	var operatorID *uuid.UUID
	err := tx.QueryRow(ctx, `SELECT j.protected,pr.trigger_source,j.operator_id,j.operator_action,
 CASE WHEN m.role IN ('owner','admin') THEN m.role ELSE coalesce(pm.role,'') END,pm.permissions
 FROM job_runs j JOIN pipeline_runs pr ON pr.id=j.pipeline_id JOIN projects p ON p.id=pr.project_id
 JOIN users u ON u.id=pr.created_by AND u.status='active'
 LEFT JOIN memberships m ON m.organization_id=p.organization_id AND m.user_id=u.id
 LEFT JOIN effective_project_memberships pm ON pm.project_id=p.id AND pm.user_id=u.id
 WHERE j.id=$1`, jobID).Scan(&protected, &trigger, &operatorID, &action, &initiator.Role, &initiator.Permissions)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	permission := identity.PermPipelineRun
	if trigger == "rerun" {
		permission = identity.PermPipelineRetry
	}
	if !initiator.Allows(permission) || (protected && !initiator.Allows(identity.PermPipelineRunProtected)) {
		return false, nil
	}
	if operatorID == nil {
		return true, nil
	}
	err = tx.QueryRow(ctx, `SELECT CASE WHEN m.role IN ('owner','admin') THEN m.role ELSE coalesce(pm.role,'') END,pm.permissions
 FROM job_runs j JOIN pipeline_runs pr ON pr.id=j.pipeline_id JOIN projects p ON p.id=pr.project_id
 JOIN users u ON u.id=j.operator_id AND u.status='active'
 LEFT JOIN memberships m ON m.organization_id=p.organization_id AND m.user_id=u.id
 LEFT JOIN effective_project_memberships pm ON pm.project_id=p.id AND pm.user_id=u.id
 WHERE j.id=$1`, jobID).Scan(&operator.Role, &operator.Permissions)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	needed := identity.PermPlay
	if action == "retry" {
		needed = identity.PermPipelineRetry
	}
	return operator.Allows(needed) && (!protected || operator.Allows(identity.PermPipelineRunProtected)), nil
}
