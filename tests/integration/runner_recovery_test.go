//go:build integration

package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/logs"
	"aproximity.dev/flow/internal/runnerauth"
)

func TestAssignmentReplaySurvivesServerReplacement(t *testing.T) {
	ctx := context.Background()
	queue, actor, project, tokens := recoveryFixture(t)
	run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	key := uuid.New()
	first, err := queue.AcquireForRequest(ctx, tokens[0], key)
	if err != nil || first == nil {
		t.Fatalf("initial assignment: %+v %v", first, err)
	}
	// The caller discards the reply. A replacement server has only PostgreSQL state.
	restarted := &engine.Store{Pool: queue.Pool, Accounts: queue.Accounts}
	replayed, err := restarted.AcquireForRequest(ctx, tokens[0], key)
	if err != nil || replayed == nil || replayed.AttemptID != first.AttemptID || replayed.LeaseID != first.LeaseID {
		t.Fatalf("assignment replay: %+v %v", replayed, err)
	}
	if err := restarted.Start(ctx, tokens[0], replayed.AttemptID, replayed.FencingEpoch); err != nil {
		t.Fatal(err)
	}
	if err := restarted.Start(ctx, tokens[0], replayed.AttemptID, replayed.FencingEpoch); err != nil {
		t.Fatalf("lost start response: %v", err)
	}
	if err := restarted.Finish(ctx, tokens[0], replayed.AttemptID, replayed.FencingEpoch, "succeeded"); err != nil {
		t.Fatal(err)
	}
	if err := queue.Finish(ctx, tokens[0], replayed.AttemptID, replayed.FencingEpoch, "succeeded"); err != nil {
		t.Fatalf("lost terminal response: %v", err)
	}
	if grant, err := queue.AcquireForRequest(ctx, tokens[0], key); grant != nil || !errors.Is(err, engine.ErrStale) {
		t.Fatalf("settled key acquired more work: %+v %v", grant, err)
	}
	jobs := runJobs(t, queue, actor, run.ID)
	for _, job := range jobs {
		if job.Name == "first" && len(job.Attempts) != 1 || job.Name == "second" && (len(job.Attempts) != 0 || job.Status != "queued") {
			t.Fatalf("unexpected attempts: %+v", jobs)
		}
	}
}

func TestHeartbeatExpiryDoesNotReleaseLeaseAndCancelStaysUncertain(t *testing.T) {
	ctx := context.Background()
	queue, actor, project, tokens := recoveryFixture(t)
	clock := time.Now().UTC()
	queue.Now = func() time.Time { return clock }
	if err := queue.Heartbeat(ctx, tokens[0], "test", 1); err != nil {
		t.Fatal(err)
	}
	run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	grant, err := queue.Acquire(ctx, tokens[0])
	if err != nil || grant == nil {
		t.Fatalf("claim: %+v %v", grant, err)
	}
	if err := queue.Start(ctx, tokens[0], grant.AttemptID, grant.FencingEpoch); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(engine.HeartbeatTTL + time.Second)
	if count, err := queue.Sweep(ctx); err != nil || count == 0 {
		t.Fatalf("heartbeat sweep: %d %v", count, err)
	}
	if err := queue.Cancel(ctx, actor, run.ID, "test"); err != nil {
		t.Fatal(err)
	}
	renewed, err := queue.Renew(ctx, tokens[0], grant.LeaseID, grant.FencingEpoch)
	if err != nil || !renewed.CancelRequested {
		t.Fatalf("renew after reconnect: %+v %v", renewed, err)
	}
	clock = renewed.ExpiresAt.Add(time.Second)
	if count, err := queue.Recover(ctx); err != nil || count != 1 {
		t.Fatalf("recover: %d %v", count, err)
	}
	if count, err := queue.Recover(ctx); err != nil || count != 0 {
		t.Fatalf("repeated recover: %d %v", count, err)
	}
	loaded, err := queue.GetRun(ctx, actor, run.ID)
	if err != nil || loaded.Status != "unknown" || statusOf(loaded.Jobs, "first") != "unknown" {
		t.Fatalf("cancel after loss: %+v %v", loaded, err)
	}
	if err := queue.Finish(ctx, tokens[0], grant.AttemptID, grant.FencingEpoch, "canceled"); !errors.Is(err, engine.ErrStale) {
		t.Fatalf("late finish: %v", err)
	}
}

func TestCancelDuringRunOverridesLateSuccess(t *testing.T) {
	ctx := context.Background()
	queue, actor, project, tokens := recoveryFixture(t)
	run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	grant, err := queue.Acquire(ctx, tokens[0])
	if err != nil || grant == nil {
		t.Fatalf("claim: %+v %v", grant, err)
	}
	if err := queue.Start(ctx, tokens[0], grant.AttemptID, grant.FencingEpoch); err != nil {
		t.Fatal(err)
	}
	if err := queue.Cancel(ctx, actor, run.ID, "test"); err != nil {
		t.Fatal(err)
	}
	if err := queue.Finish(ctx, tokens[0], grant.AttemptID, grant.FencingEpoch, "succeeded"); err != nil {
		t.Fatalf("late finish after cancel: %v", err)
	}
	loaded, err := queue.GetRun(ctx, actor, run.ID)
	if err != nil || loaded.Status != "canceled" || statusOf(loaded.Jobs, "first") != "canceled" {
		t.Fatalf("cancel during run: %+v %v", loaded, err)
	}
}

func TestCancelBeforeStartClosesAssignment(t *testing.T) {
	ctx := context.Background()
	queue, actor, project, tokens := recoveryFixture(t)
	run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	grant, err := queue.Acquire(ctx, tokens[0])
	if err != nil || grant == nil {
		t.Fatalf("claim: %+v %v", grant, err)
	}
	for range 2 {
		if err := queue.Cancel(ctx, actor, run.ID, "test"); err != nil {
			t.Fatal(err)
		}
	}
	if err := queue.Start(ctx, tokens[0], grant.AttemptID, grant.FencingEpoch); !errors.Is(err, engine.ErrStale) {
		t.Fatalf("start granted after cancel: %v", err)
	}
	loaded, err := queue.GetRun(ctx, actor, run.ID)
	if err != nil || loaded.Status != "canceled" || statusOf(loaded.Jobs, "first") != "canceled" {
		t.Fatalf("cancel before start: %+v %v", loaded, err)
	}
}

func recoveryFixture(t *testing.T) (*engine.Store, uuid.UUID, uuid.UUID, [2]string) {
	t.Helper()
	return engineFixture(t, `version: 1
stages: [build]
defaults:
  image: alpine:3.22
jobs:
  first:
    stage: build
    steps: [{run: echo first}]
  second:
    stage: build
    needs: [first]
    steps: [{run: echo second}]
`)
}

func TestRunnerEnrollmentReplayAndSessionFencing(t *testing.T) {
	ctx := t.Context()
	queue, actor, project, _ := recoveryFixture(t)
	now := time.Now().UTC()
	queue.Now = func() time.Time { return now }
	var org uuid.UUID
	if err := queue.Pool.QueryRow(ctx, `SELECT organization_id FROM projects WHERE id = $1`, project).Scan(&org); err != nil {
		t.Fatal(err)
	}
	runner, token, _, err := queue.CreateEnrollment(ctx, actor, org, "v2-fencing", nil, 1, false, "test")
	if err != nil {
		t.Fatal(err)
	}
	requestID, proof := uuid.New(), validRegistrationProof(t)
	credential, enrolled, err := queue.EnrollWithProof(ctx, token, "test", 2, requestID, proof)
	if err != nil || runner.ID != enrolled.ID || enrolled.HeartbeatReceived {
		t.Fatalf("initial enrollment: %+v %v", enrolled, err)
	}
	if replayed, _, err := queue.EnrollWithProof(ctx, token, "test", 2, requestID, proof); err != nil || replayed != credential {
		t.Fatalf("same enrollment proof did not replay: %v", err)
	}
	if _, _, err := queue.EnrollWithProof(ctx, token, "test", 2, requestID, validRegistrationProof(t)); !errors.Is(err, engine.ErrConflict) {
		t.Fatalf("unrelated proof replay: %v", err)
	}
	if err := queue.Heartbeat(ctx, credential, "test", 1); !errors.Is(err, engine.ErrUnsupported) {
		t.Fatalf("protocol downgrade: %v", err)
	}
	old, newer := runnerauth.WithSession(ctx, uuid.New()), runnerauth.WithSession(ctx, uuid.New())
	if err := queue.Heartbeat(old, credential, "test", 2); err != nil {
		t.Fatal(err)
	}
	if err := queue.Heartbeat(newer, credential, "test", 2); !errors.Is(err, engine.ErrSessionBusy) {
		t.Fatalf("clone admitted: %v", err)
	}
	if _, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{}); err != nil {
		t.Fatal(err)
	}
	key := uuid.New()
	grant, err := queue.AcquireForRequest(old, credential, key)
	if err != nil || grant == nil {
		t.Fatalf("assignment: %+v %v", grant, err)
	}
	if err := queue.Start(old, credential, grant.AttemptID, grant.FencingEpoch); err != nil {
		t.Fatal(err)
	}
	if err := queue.ReleaseSession(old, credential); !errors.Is(err, engine.ErrConflict) {
		t.Fatalf("released with live job: %v", err)
	}
	if err := queue.Drain(ctx, actor, runner.ID, "test"); err != nil {
		t.Fatal(err)
	}
	if grant, err := queue.AcquireForRequest(old, credential, uuid.New()); grant != nil || err != nil {
		t.Fatalf("drain accepted work: %+v %v", grant, err)
	}
	now = now.Add(engine.HeartbeatTTL + time.Second)
	if err := queue.Heartbeat(newer, credential, "test", 2); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Renew(old, credential, grant.LeaseID, grant.FencingEpoch); !errors.Is(err, engine.ErrSessionBusy) {
		t.Fatalf("superseded renew: %v", err)
	}
	if err := queue.Finish(old, credential, grant.AttemptID, grant.FencingEpoch, "succeeded"); !errors.Is(err, engine.ErrSessionBusy) {
		t.Fatalf("superseded result: %v", err)
	}
	spool := logs.Store{Pool: queue.Pool, Accounts: queue.Accounts, Now: queue.Now}
	if _, err := spool.Append(old, credential, grant.AttemptID, grant.FencingEpoch, 1, []byte("old\n")); !errors.Is(err, logs.ErrUnauthenticated) {
		t.Fatalf("superseded log: %v", err)
	}
	replayed, err := queue.ReplayAssignment(newer, credential, key)
	if err != nil || replayed == nil || replayed.AttemptID != grant.AttemptID {
		t.Fatalf("reconciliation: %+v %v", replayed, err)
	}
	if err := queue.Finish(newer, credential, grant.AttemptID, grant.FencingEpoch, "succeeded"); err != nil {
		t.Fatal(err)
	}
	replacement, _, err := queue.Reenroll(ctx, actor, runner.ID, "test")
	if err != nil {
		t.Fatal(err)
	}
	fresh, same, err := queue.EnrollWithProof(ctx, replacement, "test", 2, uuid.New(), validRegistrationProof(t))
	if err != nil || same.ID != runner.ID || fresh == credential {
		t.Fatalf("rotation changed identity or retained credential: %+v %v", same, err)
	}
	if err := queue.Heartbeat(newer, credential, "test", 2); !errors.Is(err, engine.ErrUnauthenticated) {
		t.Fatalf("old credential after rotation: %v", err)
	}
	if err := queue.Revoke(ctx, actor, runner.ID, "test"); err != nil {
		t.Fatal(err)
	}
	if err := queue.Heartbeat(newer, fresh, "test", 2); !errors.Is(err, engine.ErrUnauthenticated) {
		t.Fatalf("credential after revoke: %v", err)
	}
}

func validRegistrationProof(t *testing.T) string {
	t.Helper()
	value, err := identity.RandomToken(32)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func TestRetryAfterPipelineCancelDoesNotResumeCanceledSiblings(t *testing.T) {
	ctx := context.Background()
	queue, actor, project, tokens := recoveryFixture(t)
	run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	grant, err := queue.Acquire(ctx, tokens[0])
	if err != nil || grant == nil {
		t.Fatalf("claim: %+v %v", grant, err)
	}
	if err := queue.Start(ctx, tokens[0], grant.AttemptID, grant.FencingEpoch); err != nil {
		t.Fatal(err)
	}
	if err := queue.Cancel(ctx, actor, run.ID, "test"); err != nil {
		t.Fatal(err)
	}
	if err := queue.Finish(ctx, tokens[0], grant.AttemptID, grant.FencingEpoch, "canceled"); err != nil {
		t.Fatal(err)
	}
	jobs := runJobs(t, queue, actor, run.ID)
	var first, second uuid.UUID
	for _, job := range jobs {
		if job.Name == "first" {
			first = job.ID
		}
		if job.Name == "second" {
			second = job.ID
			if job.Status != "canceled" {
				t.Fatalf("sibling after cancel: %+v", job)
			}
		}
	}
	if first == uuid.Nil || second == uuid.Nil {
		t.Fatalf("jobs: %+v", jobs)
	}
	if err := queue.RetryJob(ctx, actor, first, "test", false); err != nil {
		t.Fatal(err)
	}
	loaded, err := queue.GetRun(ctx, actor, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if statusOf(loaded.Jobs, "second") != "canceled" {
		t.Fatalf("retry resumed a canceled sibling: %+v", loaded.Jobs)
	}
	next, err := queue.Acquire(ctx, tokens[1])
	if err != nil || next == nil || next.JobID != first {
		t.Fatalf("retried job was not claimable: %+v %v", next, err)
	}
}

func TestUnknownRequiresExplicitRetryConfirmation(t *testing.T) {
	ctx := t.Context()
	queue, actor, project, tokens := recoveryFixture(t)
	now := time.Now().UTC()
	queue.Now = func() time.Time { return now }
	run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	grant, err := queue.Acquire(ctx, tokens[0])
	if err != nil || grant == nil {
		t.Fatalf("assignment: %+v %v", grant, err)
	}
	if err := queue.Start(ctx, tokens[0], grant.AttemptID, grant.FencingEpoch); err != nil {
		t.Fatal(err)
	}
	now = grant.ExpiresAt.Add(time.Second)
	if _, err := queue.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	if err := queue.Retry(ctx, actor, grant.JobID, "test"); !errors.Is(err, engine.ErrConfirmUnknown) {
		t.Fatalf("unconfirmed retry: %v", err)
	}
	if _, _, err := queue.Rerun(ctx, actor, run.ID, "new", "test"); !errors.Is(err, engine.ErrConfirmUnknown) {
		t.Fatalf("unconfirmed rerun: %v", err)
	}
	if err := queue.RetryJob(ctx, actor, grant.JobID, "test", true); err != nil {
		t.Fatal(err)
	}
	next, err := queue.Acquire(ctx, tokens[1])
	if err != nil || next == nil || next.AttemptID == grant.AttemptID || next.FencingEpoch <= grant.FencingEpoch {
		t.Fatalf("confirmed retry: %+v %v", next, err)
	}
	if err := queue.Finish(ctx, tokens[0], grant.AttemptID, grant.FencingEpoch, "succeeded"); !errors.Is(err, engine.ErrStale) {
		t.Fatalf("late result after retry: %v", err)
	}
}

func TestRunnerQueueReasonsAndMetrics(t *testing.T) {
	ctx := t.Context()
	queue, actor, project, tokens := recoveryFixture(t)
	if err := queue.Heartbeat(ctx, tokens[0], "test", 1); err != nil {
		t.Fatal(err)
	}
	var organization uuid.UUID
	if err := queue.Pool.QueryRow(ctx, `SELECT organization_id FROM projects WHERE id = $1`, project).Scan(&organization); err != nil {
		t.Fatal(err)
	}
	run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{Protected: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, job := range run.Jobs {
		if job.Name == "first" && job.QueueReason != "protected_runner_required" || job.Name == "second" && job.QueueReason != "dependencies" {
			t.Fatalf("queue reasons: %+v", run.Jobs)
		}
	}
	m, err := queue.GetRunnerMetrics(ctx, actor, organization)
	if err != nil || m.ConnectedRunners != 1 || m.QueuedJobs != 1 || m.ActiveAttempts != 0 {
		t.Fatalf("metrics: %+v %v", m, err)
	}
	if _, err := queue.GetRunnerMetrics(ctx, actor, uuid.New()); !errors.Is(err, engine.ErrNotFound) {
		t.Fatalf("metrics scope: %v", err)
	}
}
