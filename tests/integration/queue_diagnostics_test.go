//go:build integration

package integration

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
)

func TestQueueReasonsFollowRunnerStateWithoutNamingRunners(t *testing.T) {
	ctx := context.Background()
	queue, actor, project, tokens := engineFixture(t, `version: 1
stages: [build]
defaults:
  image: alpine:3.22
jobs:
  first:
    stage: build
    tags: [special]
    steps: [{run: echo first}]
  second:
    stage: build
    tags: [special]
    steps: [{run: echo second}]
`)
	run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	assertReasons(t, queue, actor, run.ID, map[string]string{
		"first":  "runner_tags_mismatch",
		"second": "runner_tags_mismatch",
	})

	var organization uuid.UUID
	if err := queue.Pool.QueryRow(ctx, `SELECT organization_id FROM projects WHERE id = $1`, project).Scan(&organization); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Pool.Exec(ctx, `UPDATE runners SET tags = '["special"]'::jsonb, status = 'offline' WHERE organization_id = $1`, organization); err != nil {
		t.Fatal(err)
	}
	assertReasons(t, queue, actor, run.ID, map[string]string{
		"first":  "runners_offline",
		"second": "runners_offline",
	})

	if _, err := queue.Pool.Exec(ctx, `UPDATE runners SET status = 'online' WHERE organization_id = $1`, organization); err != nil {
		t.Fatal(err)
	}
	assertReasons(t, queue, actor, run.ID, map[string]string{"first": "", "second": ""})

	poison := `[{"name":"echo","run":"echo first","env":{"AFLOW_REF_PROTECTED":"true","AFLOW_GIT_SHA":"deadbeefdeadbeefdeadbeefdeadbeefdeadbeef"}}]`
	if _, err := queue.Pool.Exec(ctx, `UPDATE job_runs SET steps = $2::jsonb WHERE pipeline_id = $1 AND name = 'first'`, run.ID, poison); err != nil {
		t.Fatal(err)
	}
	grant, err := queue.Acquire(ctx, tokens[0])
	if err != nil || grant == nil || grant.JobName != "first" {
		t.Fatalf("acquire: %+v %v", grant, err)
	}
	if grant.Env["AFLOW_REF_PROTECTED"] != "false" || grant.Env["AFLOW_GIT_SHA"] != "" || strings.Contains(grant.Env["AFLOW_GIT_SHA"], "deadbeef") {
		t.Fatalf("system context followed the job document: %#v", grant.Env)
	}
	if grant.SystemContext != 1 {
		t.Fatalf("system context marker: %d", grant.SystemContext)
	}
	for name, value := range grant.Env {
		if strings.HasPrefix(name, "AFLOW_") && strings.Contains(strings.ToLower(value), "deadbeef") {
			t.Fatalf("poisoned system value %s=%s", name, value)
		}
	}

	if _, err := queue.Pool.Exec(ctx, `UPDATE runners SET status = 'offline' WHERE organization_id = $1 AND id NOT IN (
		SELECT runner_id FROM leases WHERE released_at IS NULL)`, organization); err != nil {
		t.Fatal(err)
	}
	assertReasons(t, queue, actor, run.ID, map[string]string{"second": "runners_busy"})

	if _, err := queue.Pool.Exec(ctx, `UPDATE runners SET status = 'revoked' WHERE organization_id = $1`, organization); err != nil {
		t.Fatal(err)
	}
	assertReasons(t, queue, actor, run.ID, map[string]string{"second": "no_matching_runner"})
}

func TestWaitingStatesNameTheGate(t *testing.T) {
	ctx := context.Background()
	queue, actor, project, _ := engineFixture(t, `version: 1
stages: [build]
defaults:
  image: alpine:3.22
jobs:
  first:
    stage: build
    when: manual
    steps: [{run: echo first}]
  second:
    stage: build
    needs: [first]
    steps: [{run: echo second}]
`)
	run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	assertReasons(t, queue, actor, run.ID, map[string]string{
		"first":  "manual_action",
		"second": "dependencies",
	})

	var projectID uuid.UUID
	var first, second uuid.UUID
	if err := queue.Pool.QueryRow(ctx, `SELECT project_id FROM pipeline_runs WHERE id = $1`, run.ID).Scan(&projectID); err != nil {
		t.Fatal(err)
	}
	if err := queue.Pool.QueryRow(ctx, `SELECT id FROM job_runs WHERE pipeline_id = $1 AND name = 'first'`, run.ID).Scan(&first); err != nil {
		t.Fatal(err)
	}
	if err := queue.Pool.QueryRow(ctx, `SELECT id FROM job_runs WHERE pipeline_id = $1 AND name = 'second'`, run.ID).Scan(&second); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Pool.Exec(ctx, `UPDATE job_runs SET status = 'waiting_lock' WHERE id = $1`, second); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Pool.Exec(ctx, `
		INSERT INTO job_gates (job_id, concurrency_key, updated_at)
		VALUES ($1, 'release', now())
		ON CONFLICT (job_id) DO UPDATE SET concurrency_key = 'release'`, second); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Pool.Exec(ctx, `
		INSERT INTO resource_locks (id, project_id, lock_key, holder_job_id, state, acquired_at)
		VALUES ($1, $2, $3, $4, 'held', now())`, uuid.New(), projectID, "group:"+projectID.String()+":release", first); err != nil {
		t.Fatal(err)
	}
	assertReasons(t, queue, actor, run.ID, map[string]string{
		"first":  "manual_action",
		"second": "concurrency_lock",
	})

	envID := uuid.New()
	if _, err := queue.Pool.Exec(ctx, `
		INSERT INTO environments (id, project_id, name, slug, kind, created_by, created_at, updated_at)
		VALUES ($1, $2, 'lab', 'lab', 'testing', $3, now(), now())`, envID, project, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Pool.Exec(ctx, `UPDATE resource_locks SET state = 'released', released_at = now() WHERE project_id = $1 AND state = 'held'`, projectID); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Pool.Exec(ctx, `UPDATE job_gates SET environment_id = $2, concurrency_key = '' WHERE job_id = $1`, second, envID); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Pool.Exec(ctx, `
		INSERT INTO resource_locks (id, project_id, lock_key, environment_id, holder_job_id, state, acquired_at)
		VALUES ($1, $2, $3, $4, $5, 'held', now())`, uuid.New(), projectID, "env:"+envID.String(), envID, first); err != nil {
		t.Fatal(err)
	}
	assertReasons(t, queue, actor, run.ID, map[string]string{"second": "environment_lock"})

	if _, err := queue.Pool.Exec(ctx, `UPDATE job_gates SET reason = 'lock_unknown' WHERE job_id = $1`, second); err != nil {
		t.Fatal(err)
	}
	assertReasons(t, queue, actor, run.ID, map[string]string{"second": "lock_unknown"})
}

func assertReasons(t *testing.T, queue *engine.Store, actor, runID uuid.UUID, want map[string]string) {
	t.Helper()
	loaded, err := queue.GetRun(context.Background(), actor, runID)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, job := range loaded.Jobs {
		if _, ok := want[job.Name]; ok {
			got[job.Name] = job.QueueReason
		}
		if strings.Contains(job.QueueReason, " ") || strings.Contains(job.QueueReason, "/") {
			t.Fatalf("queue reason is not a category: %s", job.QueueReason)
		}
	}
	for name, reason := range want {
		if got[name] != reason {
			t.Fatalf("queue reason %s: got %q want %q in %+v", name, got[name], reason, loaded.Jobs)
		}
	}
}
