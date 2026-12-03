//go:build integration

package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/engine"
)

func TestScheduleOccurrenceSurvivesAFailedInsertAndDST(t *testing.T) {
	queue, actor, project, _ := engineFixture(t, `version: 2
on:
  schedule:
    - cron: "30 2 * * *"
      timezone: Europe/Berlin
jobs:
  tick:
    image: alpine:3.22
    run: echo tick
`)
	ctx := context.Background()
	first := time.Date(2026, 10, 25, 0, 30, 0, 0, time.UTC)
	second := time.Date(2026, 10, 25, 1, 30, 0, 0, time.UTC)
	queue.Now = func() time.Time { return first }
	queue.ScheduleFault = func(context.Context) error { return errors.New("database unavailable") }
	queue.TickSchedules(ctx, nil)
	var runs int
	var reserved *time.Time
	if err := queue.Pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_runs WHERE project_id = $1`, project).Scan(&runs); err != nil || runs != 0 {
		t.Fatalf("failed insert created %d runs %v", runs, err)
	}
	if err := queue.Pool.QueryRow(ctx, `SELECT last_occurrence FROM pipeline_schedules WHERE project_id = $1 AND active`, project).Scan(&reserved); err != nil || reserved != nil {
		t.Fatalf("occurrence consumed without a run: %v %v", reserved, err)
	}
	queue.ScheduleFault = nil
	queue.TickSchedules(ctx, nil)
	restarted := &engine.Store{Pool: queue.Pool, Accounts: queue.Accounts, Now: queue.Now}
	restarted.TickSchedules(ctx, nil)
	if err := queue.Pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_runs WHERE project_id = $1`, project).Scan(&runs); err != nil || runs != 1 {
		t.Fatalf("restarted minute %d %v", runs, err)
	}
	queue.Now = func() time.Time { return second }
	restarted.Now = queue.Now
	restarted.TickSchedules(ctx, nil)
	restarted.TickSchedules(ctx, nil)
	if err := queue.Pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_runs WHERE project_id = $1`, project).Scan(&runs); err != nil || runs != 2 {
		t.Fatalf("repeated local minute %d %v", runs, err)
	}
	var keys int
	if err := queue.Pool.QueryRow(ctx, `SELECT count(DISTINCT idempotency_key) FROM pipeline_runs WHERE project_id = $1`, project).Scan(&keys); err != nil || keys != 2 {
		t.Fatalf("keys %d %v", keys, err)
	}
	var utcKeys int
	if err := queue.Pool.QueryRow(ctx, `
		SELECT count(*) FROM pipeline_runs
		WHERE project_id = $1 AND (idempotency_key LIKE '%2026-10-25T00:30:00Z' OR idempotency_key LIKE '%2026-10-25T01:30:00Z')`, project).Scan(&utcKeys); err != nil || utcKeys != 2 {
		t.Fatalf("utc keys %d %v", utcKeys, err)
	}

	store := &compiler.Store{Pool: queue.Pool, Accounts: queue.Accounts}
	if _, err := store.Save(ctx, actor, project, `version: 2
on:
  schedule:
    - cron: "30 2 * * *"
      timezone: UTC
jobs:
  tick:
    image: alpine:3.22
    run: echo moved
`, "zone"); err != nil {
		t.Fatal(err)
	}
	var active int
	if err := queue.Pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_schedules WHERE project_id = $1 AND active AND timezone = 'Europe/Berlin'`, project).Scan(&active); err != nil || active != 0 {
		t.Fatalf("old timezone still active %d %v", active, err)
	}
	queue.Now = func() time.Time { return second }
	queue.TickSchedules(ctx, nil)
	if err := queue.Pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_runs WHERE project_id = $1`, project).Scan(&runs); err != nil || runs != 2 {
		t.Fatalf("timezone change replayed %d %v", runs, err)
	}
}
