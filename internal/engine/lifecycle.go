package engine

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/deploy"
)

// Rollback starts a new run from the snapshot of a recorded deployment.
// It is a new deployment. It does not undo Terraform, migrations, or Ansible.
func (s *Store) Rollback(ctx context.Context, actor, environmentID, deploymentID uuid.UUID, requestID string) (Run, error) {
	if s.Deploy == nil {
		return Run{}, ErrInvalid
	}
	source, err := s.Deploy.RollbackSource(ctx, actor, environmentID, deploymentID)
	if err != nil {
		return Run{}, err
	}
	run, _, err := s.createRun(ctx, actor, source.ProjectID, source.PipelineID, "", requestID, RunMeta{
		Trigger:         "rollback",
		OriginalTrigger: source.Trigger,
		SHA:             source.SHA,
		Ref:             source.Ref,
		Repository:      source.Repository,
		Verified:        true,
		RollbackOf:      source.DeploymentID,
	}, nil)
	return run, err
}

// ExpireApprovals records approvals whose deadline passed and finishes those jobs.
// The five-second sweep remains the source of truth if a notification is missed.
func (s *Store) ExpireApprovals(ctx context.Context) error {
	if s.Deploy == nil {
		return nil
	}
	ids, err := s.Deploy.Expiring(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		var pipelineID uuid.UUID
		err := s.tx(ctx, func(tx pgx.Tx) error {
			var version int
			var status string
			err := tx.QueryRow(ctx, `SELECT pipeline_id, version, status FROM job_runs WHERE id = $1 FOR UPDATE`, id).Scan(&pipelineID, &version, &status)
			if err != nil {
				return err
			}
			if status != "awaiting_approval" {
				return nil
			}
			decided, err := s.Deploy.Place(ctx, tx, id, status)
			if err != nil || decided == status {
				return err
			}
			now := s.now()
			var finished *time.Time
			if deploy.TerminalStatus(decided) {
				finished = &now
			}
			if _, err := tx.Exec(ctx, `UPDATE job_runs SET status = $2, finished_at = $3, version = version + 1 WHERE id = $1 AND version = $4`, id, decided, finished, version); err != nil {
				return err
			}
			if err := s.settle(ctx, tx, pipelineID, now); err != nil {
				return err
			}
			return s.outbox(ctx, tx, pipelineID, "job.finished", now)
		})
		if err != nil {
			return err
		}
		if pipelineID != uuid.Nil {
			s.notify(ctx, pipelineID)
		}
	}
	return nil
}
