//go:build integration

package integration

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/compiler"
)

func TestScheduleIdentityDoesNotFollowAnUnrelatedSnapshot(t *testing.T) {
	when := time.Date(2026, 12, 2, 3, 15, 0, 0, time.UTC)
	queue, actor, project, _ := engineFixture(t, `version: 2
on:
  schedule:
    - cron: "* * * * *"
      timezone: UTC
    - cron: "15 4 * * *"
      timezone: Europe/Berlin
jobs:
  tick:
    image: alpine:3.22
    run: echo tick
`)
	queue.Now = func() time.Time { return when }
	ctx := context.Background()
	var active int
	if err := queue.Pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_schedules WHERE project_id = $1 AND active`, project).Scan(&active); err != nil || active != 2 {
		t.Fatalf("active schedules %d %v", active, err)
	}
	queue.TickSchedules(ctx, nil)
	queue.TickSchedules(ctx, nil)
	var runs int
	if err := queue.Pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_runs WHERE project_id = $1`, project).Scan(&runs); err != nil || runs != 2 {
		t.Fatalf("runs %d %v", runs, err)
	}
	var keys int
	if err := queue.Pool.QueryRow(ctx, `SELECT count(DISTINCT idempotency_key) FROM pipeline_runs WHERE project_id = $1`, project).Scan(&keys); err != nil || keys != 2 {
		t.Fatalf("occurrence keys %d %v", keys, err)
	}

	store := &compiler.Store{Pool: queue.Pool, Accounts: queue.Accounts}
	if _, err := store.Save(ctx, actor, project, "version: 2\njobs:\n  other:\n    image: alpine:3.22\n    run: echo other\n", "replace"); err != nil {
		t.Fatal(err)
	}
	if err := queue.Pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_schedules WHERE project_id = $1 AND active`, project).Scan(&active); err != nil || active != 0 {
		t.Fatalf("deactivated %d %v", active, err)
	}
	queue.TickSchedules(ctx, nil)
	if err := queue.Pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_runs WHERE project_id = $1`, project).Scan(&runs); err != nil || runs != 2 {
		t.Fatalf("runs after deactivation %d %v", runs, err)
	}

	if _, err := store.Save(ctx, actor, project, "version: 2\non:\n  schedule:\n    - cron: \"0 0 1 1 *\"\n      timezone: UTC\njobs:\n  yearly:\n    image: alpine:3.22\n    run: echo yearly\n", "yearly"); err != nil {
		t.Fatal(err)
	}
	queue.TickSchedules(ctx, nil)
	if err := queue.Pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_runs WHERE project_id = $1`, project).Scan(&runs); err != nil || runs != 2 {
		t.Fatalf("missed cron fired %d %v", runs, err)
	}
	queue.Now = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 30, 0, time.UTC) }
	var started sync.WaitGroup
	started.Add(8)
	var ready sync.WaitGroup
	ready.Add(1)
	for range 8 {
		go func() {
			started.Done()
			ready.Wait()
			queue.TickSchedules(ctx, nil)
		}()
	}
	started.Wait()
	ready.Done()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if err := queue.Pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_runs WHERE project_id = $1 AND idempotency_key LIKE '%2026-01-01T00:00:00Z'`, project).Scan(&runs); err != nil {
			t.Fatal(err)
		}
		if runs == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("concurrent ticks %d", runs)
		}
		time.Sleep(100 * time.Millisecond)
	}
	var snapshot uuid.UUID
	if err := queue.Pool.QueryRow(ctx, `
		SELECT pr.snapshot_id FROM pipeline_runs pr
		WHERE pr.project_id = $1 AND pr.trigger_source = 'schedule' AND pr.created_at >= '2026-01-01'`, project).Scan(&snapshot); err != nil {
		t.Fatal(err)
	}
	var cron string
	if err := queue.Pool.QueryRow(ctx, `SELECT cron FROM pipeline_schedules WHERE project_id = $1 AND active`, project).Scan(&cron); err != nil || cron != "0 0 1 1 *" {
		t.Fatalf("active cron %s %v", cron, err)
	}
	if err := queue.Pool.QueryRow(ctx, `SELECT snapshot_id FROM pipeline_schedules WHERE project_id = $1 AND active`, project).Scan(&snapshot); err != nil {
		t.Fatal(err)
	}
}
