package engine

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/identity"
)

// Schedule is one project schedule. Cron, timezone, and ref come from the saved
// pipeline document. Pause is an operational flag and does not rewrite YAML.
type Schedule struct {
	ID             uuid.UUID  `json:"id"`
	ProjectID      uuid.UUID  `json:"project_id"`
	Cron           string     `json:"cron"`
	Timezone       string     `json:"timezone"`
	Ref            string     `json:"ref,omitempty"`
	Active         bool       `json:"active"`
	Paused         bool       `json:"paused"`
	Misfire        string     `json:"misfire"`
	NextOccurrence *time.Time `json:"next_occurrence,omitempty"`
	LastOccurrence *time.Time `json:"last_occurrence,omitempty"`
	LastSkipReason string     `json:"last_skip_reason,omitempty"`
	LastSkipAt     *time.Time `json:"last_skip_at,omitempty"`
	DefinitionID   *uuid.UUID `json:"definition_id,omitempty"`
}

func (s *Store) ListSchedules(ctx context.Context, actor, projectID uuid.UUID) ([]Schedule, error) {
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return nil, err
	}
	if !project.Allows(identity.PermPipelineRead) {
		return nil, identity.ErrNotFound
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, project_id, cron, timezone, git_ref, active, paused, misfire, next_occurrence, last_occurrence, last_skip_reason, last_skip_at, definition_id
		FROM pipeline_schedules WHERE project_id=$1 ORDER BY cron, timezone, git_ref`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Schedule{}
	for rows.Next() {
		var item Schedule
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.Cron, &item.Timezone, &item.Ref, &item.Active, &item.Paused, &item.Misfire, &item.NextOccurrence, &item.LastOccurrence, &item.LastSkipReason, &item.LastSkipAt, &item.DefinitionID); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// ScheduleRun is one historical start attributed to a project schedule.
type ScheduleRun struct {
	ID        uuid.UUID `json:"id"`
	Number    int       `json:"number"`
	Status    string    `json:"status"`
	Trigger   string    `json:"trigger"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Store) ListScheduleHistory(ctx context.Context, actor, projectID uuid.UUID) ([]ScheduleRun, error) {
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return nil, err
	}
	if !project.Allows(identity.PermPipelineRead) {
		return nil, identity.ErrNotFound
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, number, status, trigger_source, created_at
		FROM pipeline_runs
		WHERE project_id=$1 AND trigger_source IN ('schedule', 'manual')
		  AND (trigger_source='schedule' OR idempotency_key LIKE 'schedule-manual:%')
		ORDER BY created_at DESC, number DESC
		LIMIT 20`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []ScheduleRun{}
	for rows.Next() {
		var item ScheduleRun
		if err := rows.Scan(&item.ID, &item.Number, &item.Status, &item.Trigger, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) SetSchedulePaused(ctx context.Context, actor, scheduleID uuid.UUID, paused bool, requestID string) error {
	var projectID uuid.UUID
	if err := s.Pool.QueryRow(ctx, `SELECT project_id FROM pipeline_schedules WHERE id=$1`, scheduleID).Scan(&projectID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !project.Allows(identity.PermScheduleManage) {
		return identity.ErrForbidden
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE pipeline_schedules SET paused=$2 WHERE id=$1`, scheduleID, paused)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	action := "engine.schedule.resume"
	if paused {
		action = "engine.schedule.pause"
	}
	if err := s.audit(ctx, tx, actor, action, scheduleID.String(), requestID, s.now()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) RunSchedule(ctx context.Context, actor, scheduleID uuid.UUID, requestID string) (Run, error) {
	var projectID, snapshotID uuid.UUID
	var ref string
	var authorized bool
	if err := s.Pool.QueryRow(ctx, `SELECT project_id, snapshot_id, git_ref, trust_authorized FROM pipeline_schedules WHERE id=$1 AND active`, scheduleID).Scan(&projectID, &snapshotID, &ref, &authorized); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Run{}, ErrNotFound
		}
		return Run{}, err
	}
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return Run{}, err
	}
	if !project.Allows(identity.PermPipelineRun) {
		return Run{}, identity.ErrForbidden
	}
	run, _, err := s.CreateRun(ctx, actor, projectID, "schedule-manual:"+scheduleID.String()+":"+uuid.NewString(), requestID, RunMeta{
		Trigger: "manual", SnapshotID: snapshotID, Ref: ref, ScheduleAuthorized: authorized,
	})
	return run, err
}
