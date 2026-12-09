//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/engine"
)

func TestInputRunDoesNotReplaceTheActiveConfiguration(t *testing.T) {
	source := `version: 2
on:
  schedule:
    - cron: "* * * * *"
      timezone: UTC
inputs:
  color:
    type: string
    default: blue
jobs:
  build:
    image: alpine:3.22
    env:
      COLOR: "${{ inputs.color }}"
    run: echo "$COLOR"
`
	queue, actor, project, _ := engineFixture(t, source)
	ctx := context.Background()
	when := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	queue.Now = func() time.Time { return when }
	overridden, _, err := queue.CreateRun(ctx, actor, project, "red", "test", engine.RunMeta{
		Trigger: "manual",
		Inputs:  map[string]json.RawMessage{"color": []byte(`"red"`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	defaults, _, err := queue.CreateRun(ctx, actor, project, "blue", "test", engine.RunMeta{Trigger: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	if colorOf(t, ctx, queue, overridden.ID) != "red" || colorOf(t, ctx, queue, defaults.ID) != "blue" {
		t.Fatalf("overridden %s defaults %s", colorOf(t, ctx, queue, overridden.ID), colorOf(t, ctx, queue, defaults.ID))
	}
	if len(overridden.Inputs) != 1 || string(overridden.Inputs[0].Value) != `"red"` ||
		len(defaults.Inputs) != 1 || string(defaults.Inputs[0].Value) != `"blue"` {
		t.Fatalf("run inputs did not follow their snapshots: %v %v", overridden.Inputs, defaults.Inputs)
	}
	var configID, execID, defaultID uuid.UUID
	if err := queue.Pool.QueryRow(ctx, `SELECT id FROM pipeline_snapshots WHERE project_id = $1 AND role = 'configuration'`, project).Scan(&configID); err != nil {
		t.Fatal(err)
	}
	if err := queue.Pool.QueryRow(ctx, `SELECT snapshot_id FROM pipeline_runs WHERE id = $1`, overridden.ID).Scan(&execID); err != nil {
		t.Fatal(err)
	}
	if err := queue.Pool.QueryRow(ctx, `SELECT snapshot_id FROM pipeline_runs WHERE id = $1`, defaults.ID).Scan(&defaultID); err != nil {
		t.Fatal(err)
	}
	if execID == configID || defaultID != configID {
		t.Fatalf("config %s execution %s default run %s", configID, execID, defaultID)
	}
	var roles int
	if err := queue.Pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_snapshots WHERE project_id = $1 AND role = 'execution'`, project).Scan(&roles); err != nil || roles != 1 {
		t.Fatalf("execution snapshots %d %v", roles, err)
	}
	latest, err := (&compiler.Store{Pool: queue.Pool, Accounts: queue.Accounts}).Latest(ctx, actor, project)
	if err != nil || latest.ID != configID {
		t.Fatalf("latest %+v %v", latest.ID, err)
	}
	queue.TickSchedules(ctx, nil)
	var scheduled uuid.UUID
	var trigger string
	if err := queue.Pool.QueryRow(ctx, `
		SELECT snapshot_id, trigger_source FROM pipeline_runs
		WHERE project_id = $1 AND trigger_source = 'schedule'`, project).Scan(&scheduled, &trigger); err != nil {
		t.Fatal(err)
	}
	if scheduled != configID || colorOf(t, ctx, queue, mustScheduled(t, ctx, queue, project)) != "blue" {
		t.Fatalf("schedule followed the input snapshot %s", scheduled)
	}
}

func colorOf(t *testing.T, ctx context.Context, queue *engine.Store, runID uuid.UUID) string {
	t.Helper()
	var color string
	err := queue.Pool.QueryRow(ctx, `
		SELECT s.compiled #>> '{jobs,0,steps,0,env,COLOR}'
		FROM pipeline_runs r JOIN pipeline_snapshots s ON s.id = r.snapshot_id
		WHERE r.id = $1`, runID).Scan(&color)
	if err != nil {
		t.Fatal(err)
	}
	return color
}

func mustScheduled(t *testing.T, ctx context.Context, queue *engine.Store, project uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := queue.Pool.QueryRow(ctx, `SELECT id FROM pipeline_runs WHERE project_id = $1 AND trigger_source = 'schedule'`, project).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
