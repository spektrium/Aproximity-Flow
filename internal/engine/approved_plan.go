package engine

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/deploy"
)

func pinPlanOrigin(ctx context.Context, tx pgx.Tx, g *Grant, attempt uuid.UUID) error {
	if !g.PlanProducer {
		return nil
	}
	tag, err := tx.Exec(ctx, `INSERT INTO infrastructure_plan_origins (attempt_id,state_id,state_version,state_lineage,state_serial)
		SELECT $1,s.id,s.current_id,s.lineage,s.serial FROM infrastructure_states s
		JOIN pipeline_runs p ON p.project_id=s.project_id WHERE p.id=$2 AND p.protected AND s.name=$3`,
		attempt, g.PipelineID, g.ManagedState)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrPrivateInput
	}
	return nil
}

func pinApprovedPlan(ctx context.Context, tx pgx.Tx, g *Grant, attempt uuid.UUID) error {
	p := g.approvedPlan
	if p == nil {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO infrastructure_plan_consumers
		(attempt_id,object_id,sha256,apply_step,state_id,state_version,state_lineage,state_serial,plan_report)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, attempt, p.ObjectID, p.SHA256, p.ApplyStep, p.State, p.Version, p.Lineage, p.Serial, p.Report)
	return err
}

func applyPlanDigest(g *Grant, object uuid.UUID, digest, stepID string) error {
	pinned := false
	for _, file := range g.privateFiles {
		if file.ID == object && file.SHA256 == digest {
			pinned = true
			break
		}
	}
	if !pinned || stepID == "" {
		return deploy.ErrRevoked
	}
	for i := range g.Steps {
		step := &g.Steps[i]
		if step.ExecutionID == stepID && (step.Uses == "tofu.apply" || step.Uses == "terraform.apply") {
			step.With["plan_checksum"] = digest
			return nil
		}
	}
	return deploy.ErrRevoked
}

func readApprovedPlan(ctx context.Context, tx pgx.Tx, g *Grant) error {
	if !g.requiresPlan {
		return nil
	}
	var object uuid.UUID
	var digest, step string
	if err := tx.QueryRow(ctx, `SELECT object_id,sha256,apply_step,plan_report FROM infrastructure_plan_consumers WHERE attempt_id=$1`,
		g.AttemptID).Scan(&object, &digest, &step, &g.ApprovedPlanReport); err != nil {
		return err
	}
	return applyPlanDigest(g, object, digest, step)
}
