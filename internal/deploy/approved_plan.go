package deploy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/planreport"
)

var errPlanUnavailable = errors.New("private plan is missing, expired or stale")

type InfrastructurePlan struct {
	Report          planreport.Report `json:"report"`
	ObjectID        uuid.UUID         `json:"object_id"`
	ProducerAttempt uuid.UUID         `json:"producer_attempt_id"`
	ProducerJob     string            `json:"producer_job"`
	Pipeline        uuid.UUID         `json:"pipeline_id"`
	Snapshot        uuid.UUID         `json:"snapshot_id"`
	Commit          string            `json:"commit_sha"`
	State           uuid.UUID         `json:"state_id"`
	StateName       string            `json:"state_name"`
	Version         *uuid.UUID        `json:"state_version,omitempty"`
	Lineage         *string           `json:"state_lineage,omitempty"`
	Serial          *int64            `json:"state_serial,omitempty"`
	SHA256          string            `json:"sha256"`
	Published       time.Time         `json:"published_at"`
	Expires         time.Time         `json:"expires_at"`
	ApplyPath       string            `json:"apply_path"`
	ApplyStep       string            `json:"apply_step"`
}

func planDigest(digest string, plan *InfrastructurePlan) string {
	if plan == nil {
		return digest
	}
	raw, _ := json.Marshal(plan)
	sum := sha256.Sum256(append([]byte("flow/approval-plan/v1/"+digest+"/"), raw...))
	return hex.EncodeToString(sum[:])
}

func loadInfrastructurePlan(ctx context.Context, tx pgx.Tx, job uuid.UUID, now time.Time) (*InfrastructurePlan, error) {
	var source []byte
	var project, pipeline, snapshot uuid.UUID
	var sha, stateName string
	var protected, targetMismatch bool
	err := tx.QueryRow(ctx, `SELECT pr.project_id,pr.id,pr.snapshot_id,pr.sha,pr.protected,
		coalesce(spec->>'managed_state',''),spec->'approved_plan',
		EXISTS (
			SELECT 1 FROM jsonb_array_elements(ps.compiled->'jobs') other
			WHERE other->>'environment' IS DISTINCT FROM spec->>'environment'
			AND ((other->>'name'=spec->'approved_plan'->>'from' AND coalesce(other->>'environment','')<>'')
				OR (other->'approved_plan'->>'from'=spec->'approved_plan'->>'from'
					AND other->'approved_plan'->>'name'=spec->'approved_plan'->>'name'))
		)
		FROM job_runs j JOIN pipeline_runs pr ON pr.id=j.pipeline_id
		JOIN pipeline_snapshots ps ON ps.id=pr.snapshot_id
		LEFT JOIN LATERAL (SELECT spec FROM jsonb_array_elements(ps.compiled->'jobs') spec WHERE spec->>'name'=j.name) def ON true
		WHERE j.id=$1`, job).Scan(&project, &pipeline, &snapshot, &sha, &protected, &stateName, &source, &targetMismatch)
	if err != nil {
		return nil, err
	}
	if len(source) == 0 || string(source) == "null" {
		return nil, nil
	}
	var request compiler.ApprovedPlan
	if err := json.Unmarshal(source, &request); err != nil {
		return nil, err
	}
	// Recheck persisted plans compiled before environment binding was enforced.
	if targetMismatch || !protected || !exactPlanCommit(sha) {
		return nil, errPlanUnavailable
	}
	plan := InfrastructurePlan{ProducerJob: request.From, Pipeline: pipeline, Snapshot: snapshot, Commit: sha, StateName: stateName,
		ApplyPath: request.Path, ApplyStep: request.ApplyStep}
	err = tx.QueryRow(ctx, `SELECT o.id,o.producer_attempt_id,o.sha256,o.published_at,o.expires_at,o.plan_report,
			st.id,origin.state_version,origin.state_lineage,origin.state_serial
		FROM private_job_objects o JOIN job_runs p ON p.id=o.producer_job_id
		JOIN job_attempts a ON a.id=o.producer_attempt_id
		JOIN infrastructure_plan_origins origin ON origin.attempt_id=a.id
		JOIN infrastructure_states st ON st.id=origin.state_id AND st.project_id=o.project_id
		WHERE o.project_id=$1 AND o.pipeline_id=$2 AND o.snapshot_id=$3 AND p.name=$4 AND o.name=$5
		    AND o.protected AND o.plan_report IS NOT NULL AND o.published_at IS NOT NULL AND o.cleanup_claim_until IS NULL AND o.expires_at>$6
		    AND st.name=$7 AND st.archived_at IS NULL AND st.current_id IS NOT DISTINCT FROM origin.state_version
		    AND st.lineage IS NOT DISTINCT FROM origin.state_lineage AND st.serial IS NOT DISTINCT FROM origin.state_serial
		    AND p.status='succeeded' AND a.status='succeeded' AND a.result='succeeded'
		    AND a.number=(SELECT max(x.number) FROM job_attempts x WHERE x.job_id=p.id AND x.status='succeeded' AND x.result='succeeded')
		FOR SHARE OF o`, project, pipeline, snapshot, request.From, request.Name, now, stateName).
		Scan(&plan.ObjectID, &plan.ProducerAttempt, &plan.SHA256, &plan.Published, &plan.Expires, &plan.Report,
			&plan.State, &plan.Version, &plan.Lineage, &plan.Serial)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errPlanUnavailable
	}
	if err != nil {
		return nil, err
	}
	if !plan.Report.Valid(plan.SHA256) {
		return nil, errPlanUnavailable
	}
	return &plan, nil
}

func exactPlanCommit(sha string) bool {
	if len(sha) != 40 && len(sha) != 64 {
		return false
	}
	_, err := hex.DecodeString(sha)
	return err == nil
}

func hasApprovedPlan(ctx context.Context, tx pgx.Tx, job uuid.UUID) (bool, error) {
	var found bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM job_runs j
		JOIN pipeline_runs pr ON pr.id=j.pipeline_id JOIN pipeline_snapshots s ON s.id=pr.snapshot_id,
		jsonb_array_elements(s.compiled->'jobs') spec WHERE j.id=$1 AND spec->>'name'=j.name AND spec ? 'approved_plan')`, job).Scan(&found)
	return found, err
}

func validatePlanDecision(ctx context.Context, tx pgx.Tx, id, job uuid.UUID, now time.Time) error {
	var expected []byte
	if err := tx.QueryRow(ctx, `SELECT plan_binding FROM approvals WHERE id=$1`, id).Scan(&expected); err != nil {
		return err
	}
	if len(expected) == 0 || string(expected) == "null" {
		return nil
	}
	var stored InfrastructurePlan
	if err := json.Unmarshal(expected, &stored); err != nil {
		return err
	}
	current, err := loadInfrastructurePlan(ctx, tx, job, now)
	if errors.Is(err, errPlanUnavailable) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	if current == nil || planDigest("", current) != planDigest("", &stored) {
		return ErrConflict
	}
	return nil
}
