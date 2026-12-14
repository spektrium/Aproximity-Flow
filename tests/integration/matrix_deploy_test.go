//go:build integration

package integration

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/deploy"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/identity"
)

func TestManualMatrixDeploymentLifecycle(t *testing.T) {
	ctx := t.Context()
	queue, actor, project, runners := engineFixture(t, `version: 3
jobs:
  deploy:
    image: alpine:3.22
    group: stands
    matrix: {stand: [test-01, test-02, test-03]}
    environment: "${{ matrix.stand }}"
    concurrency: "deploy-${{ matrix.stand }}"
    manual: {blocking: false}
    steps: [{run: 'echo "$STAND"'}]
`)
	queue.Deploy = &deploy.Service{Pool: queue.Pool, Accounts: queue.Accounts}
	for _, name := range []string{"test-01", "test-02", "test-03"} {
		if _, err := queue.Deploy.CreateEnvironment(ctx, actor, project, deploy.Environment{Name: name, Kind: "testing"}, "test"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := queue.Pool.Exec(ctx, "UPDATE runners SET module_abi=1"); err != nil {
		t.Fatal(err)
	}
	launch := func() uuid.UUID {
		t.Helper()
		run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{})
		if err != nil || run.Status != "succeeded" {
			t.Fatalf("optional matrix: %s %v", run.Status, err)
		}
		return run.ID
	}
	id := func(run uuid.UUID, stand string) uuid.UUID {
		return jobID(t, runJobs(t, queue, actor, run), "deploy-"+stand)
	}
	play := func(job uuid.UUID) {
		t.Helper()
		if err := queue.Play(ctx, actor, job, "test"); err != nil {
			t.Fatal(err)
		}
	}
	claim := func(worker int, job uuid.UUID) *engine.Grant {
		t.Helper()
		grant, err := queue.Acquire(ctx, runners[worker])
		if err != nil || grant == nil || grant.JobID != job {
			t.Fatalf("expected job %s on runner %d, granted=%t err=%v", job, worker, grant != nil, err)
		}
		if err := queue.Start(ctx, runners[worker], grant.AttemptID, grant.FencingEpoch); err != nil {
			t.Fatal(err)
		}
		return grant
	}
	finish := func(worker int, g *engine.Grant, result string) {
		t.Helper()
		if err := queue.Finish(ctx, runners[worker], g.AttemptID, g.FencingEpoch, result); err != nil {
			t.Fatal(err)
		}
	}
	old, newer := launch(), launch()
	second := id(newer, "test-02")
	results := make(chan error, 2)
	for range 2 {
		go func() { results <- queue.Play(ctx, actor, second, "double") }()
	}
	a, b := <-results, <-results
	if !(a == nil && errors.Is(b, engine.ErrConflict) || b == nil && errors.Is(a, engine.ErrConflict)) {
		t.Fatalf("double play: %v %v", a, b)
	}
	finish(0, claim(0, second), "succeeded")
	for _, j := range runJobs(t, queue, actor, newer) {
		if j.ID != second && (j.Status != "manual" || len(j.Attempts) > 0) {
			t.Fatalf("other instance %s changed", j.Name)
		}
	}
	for _, j := range runJobs(t, queue, actor, old) {
		if (j.PlayBlocked == "superseded") != (j.Name == "deploy-test-02") {
			t.Fatalf("incorrect stale hint on %s: %s", j.Name, j.PlayBlocked)
		}
	}
	if err := queue.Play(ctx, actor, id(old, "test-02"), "old"); !errors.Is(err, engine.ErrConflict) {
		t.Fatalf("stale play: %v", err)
	}
	first, third := id(newer, "test-01"), id(newer, "test-03")
	play(first)
	g1 := claim(0, first)
	play(third)
	g3 := claim(1, third)
	finish(0, g1, "failed")
	finish(1, g3, "succeeded")
	if run, err := queue.GetRun(ctx, actor, newer); err != nil || run.Status != "failed" {
		t.Fatalf("late failure %s %v", run.Status, err)
	}
	if err := queue.Retry(ctx, actor, first, "retry"); err != nil {
		t.Fatal(err)
	}
	finish(0, claim(0, first), "succeeded")
	for _, j := range runJobs(t, queue, actor, newer) {
		want := 1
		if j.ID == first {
			want = 2
		}
		if j.Status != "succeeded" || len(j.Attempts) != want {
			t.Fatalf("retry isolation %s %s %d", j.Name, j.Status, len(j.Attempts))
		}
	}
	holder, waiter := launch(), launch()
	play(id(holder, "test-01"))
	waiting := id(waiter, "test-01")
	play(waiting)
	if err := queue.Cancel(ctx, actor, holder, "test"); err != nil {
		t.Fatal(err)
	}
	finish(0, claim(0, waiting), "succeeded")
	// Only once the lock is released does the waiting job become stale.
	older, latest := launch(), launch()
	play(id(latest, "test-03"))
	play(id(older, "test-03"))
	finish(0, claim(0, id(latest, "test-03")), "succeeded")
	if grant, err := queue.Acquire(ctx, runners[1]); err != nil || grant != nil {
		t.Fatalf("stale waiter leased: %v", err)
	}
	for _, job := range runJobs(t, queue, actor, older) {
		if job.Name == "deploy-test-03" && (job.Status != "failed" || len(job.Attempts) > 0) {
			t.Fatalf("stale waiter: %s", job.Status)
		}
	}
	if locks, err := queue.Deploy.ListLocks(ctx, actor, project); err != nil || len(locks) != 0 {
		t.Fatalf("remaining locks: %d %v", len(locks), err)
	}
}

func TestApprovalRejectionRetryAndCancellation(t *testing.T) {
	ctx := t.Context()
	q, actor, project, _ := engineFixture(t, `version: 3
jobs:
  publish:
    image: alpine:3.22
    environment: demo
    steps: [{run: 'echo publish'}]
  verify:
    image: alpine:3.22
    needs: [publish]
    steps: [{run: 'echo verify'}]
`)
	d := &deploy.Service{Pool: q.Pool, Accounts: q.Accounts, Settle: q.SettleApproval}
	q.Deploy = d
	if _, err := d.CreateEnvironment(ctx, actor, project, deploy.Environment{Name: "demo", Kind: "testing", ApprovalPolicy: json.RawMessage(`{"required_count":1}`)}, "test"); err != nil {
		t.Fatal(err)
	}
	run, _, err := q.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	pending := func() uuid.UUID {
		t.Helper()
		list, err := d.ListApprovals(ctx, actor, project)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range list {
			if a.Status == "pending" {
				return a.ID
			}
		}
		t.Fatal("no pending approval")
		return uuid.Nil
	}
	first := pending()
	if err := d.DecideApproval(ctx, actor, first, "reject", "", "test"); err != nil {
		t.Fatal(err)
	}
	failed, err := q.GetRun(ctx, actor, run.ID)
	if err != nil || failed.Status != "failed" || statusOf(failed.Jobs, "verify") != "skipped" {
		t.Fatalf("after rejection %s %v", failed.Status, err)
	}
	if err := q.Retry(ctx, actor, jobID(t, failed.Jobs, "publish"), "test"); err != nil {
		t.Fatal(err)
	}
	second := pending()
	if first == second {
		t.Fatal("old decision reused")
	}
	if err := q.Cancel(ctx, actor, run.ID, "test"); err != nil {
		t.Fatal(err)
	}
	if err := d.DecideApproval(ctx, actor, second, "approve", "", "test"); !errors.Is(err, deploy.ErrConflict) {
		t.Fatalf("approval after cancel: %v", err)
	}
	if got := statusOf(runJobs(t, q, actor, run.ID), "publish"); got != "canceled" {
		t.Fatal(got)
	}
}

func TestMatrixPermissionsAndSecrets(t *testing.T) {
	ctx := t.Context()
	q, owner, project, _ := engineFixture(t, `version: 3
jobs:
  ship:
    group: region
    image: alpine:3.22
    matrix: {target: [east, west]}
    environment: "${{ matrix.target }}"
    manual: {blocking: false}
    steps: [{run: 'echo "$TARGET"'}]
`)
	d := &deploy.Service{Pool: q.Pool, Accounts: q.Accounts, Key: make([]byte, 32)}
	q.Deploy = d
	member, err := q.Accounts.GetProject(ctx, owner, project)
	if err != nil {
		t.Fatal(err)
	}
	operator, _, err := q.Accounts.CreateUser(ctx, owner, "operator", "op@example.com", "Operator", "member", "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := q.Accounts.AddMember(ctx, owner, member.OrganizationID, "operator", "member", "test"); err != nil {
		t.Fatal(err)
	}
	if err := q.Accounts.GrantProject(ctx, owner, project, "operator", "write", "test"); err != nil {
		t.Fatal(err)
	}
	targets := []string{"east", "west"}
	for _, name := range targets {
		env, err := d.CreateEnvironment(ctx, owner, project, deploy.Environment{Name: name, Kind: "testing"}, "test")
		if err != nil {
			t.Fatal(err)
		}
		if name == "east" {
			if err := d.SetAccess(ctx, owner, env.ID, []deploy.Access{{Kind: "user", Subject: operator.ID.String(), Permission: "deploy"}}, "test"); err != nil {
				t.Fatal(err)
			}
		}
		if err := d.PutVariable(ctx, owner, env.ID, "SCOPED", "fixture-"+name, true, "test"); err != nil {
			t.Fatal(err)
		}
	}
	ordinary, _, err := q.CreateRun(ctx, owner, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	for _, job := range runJobs(t, q, operator.ID, ordinary.ID) {
		allowed := job.Name == "ship-east"
		if (job.PlayBlocked == "") != allowed {
			t.Fatalf("hint %s %s", job.Name, job.PlayBlocked)
		}
		err := q.Play(ctx, operator.ID, job.ID, "test")
		if allowed && err != nil || !allowed && !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("play %s %v", job.Name, err)
		}
	}
	if err := q.Cancel(ctx, owner, ordinary.ID, "test"); err != nil {
		t.Fatal(err)
	}
	_, enroll, _, err := q.CreateEnrollment(ctx, owner, member.OrganizationID, "secure", nil, 1, true, "test")
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := q.Enroll(ctx, enroll, "test", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.Pool.Exec(ctx, "UPDATE runners SET module_abi=1"); err != nil {
		t.Fatal(err)
	}
	secure, _, err := q.CreateRun(ctx, owner, project, "", "test", engine.RunMeta{Protected: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range targets {
		id := jobID(t, runJobs(t, q, owner, secure.ID), "ship-"+name)
		if err := q.Play(ctx, owner, id, "test"); err != nil {
			t.Fatal(err)
		}
		g, err := q.Acquire(ctx, token)
		if err != nil || g == nil || g.JobID != id || g.Env["SCOPED"] != "fixture-"+name {
			t.Fatalf("incorrect scoped grant for %s: %v", name, err)
		}
		if err := q.Start(ctx, token, g.AttemptID, g.FencingEpoch); err != nil {
			t.Fatal(err)
		}
		if err := q.Finish(ctx, token, g.AttemptID, g.FencingEpoch, "succeeded"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMatrixRollbackTargetsOneSuccessfulEnvironment(t *testing.T) {
	ctx := t.Context()
	q, actor, project, tokens := engineFixture(t, `version: 3
jobs:
  deploy:
    image: alpine:3.22
    matrix: {stand: [east, west]}
    manual: {blocking: false}
    environment: "${{ matrix.stand }}"
    steps: [{run: 'echo "$STAND"'}]
`)
	q.Deploy = &deploy.Service{Pool: q.Pool, Accounts: q.Accounts}
	var east uuid.UUID
	for _, stand := range []string{"east", "west"} {
		e, err := q.Deploy.CreateEnvironment(ctx, actor, project, deploy.Environment{Name: stand, Kind: "testing"}, "test")
		if err != nil {
			t.Fatal(err)
		}
		if stand == "east" {
			east = e.ID
		}
	}
	if _, err := q.Pool.Exec(ctx, "UPDATE runners SET module_abi=1"); err != nil {
		t.Fatal(err)
	}
	ship := func(result string) (uuid.UUID, uuid.UUID) {
		t.Helper()
		r, _, err := q.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{})
		if err != nil {
			t.Fatal(err)
		}
		if err := q.Play(ctx, actor, jobID(t, runJobs(t, q, actor, r.ID), "deploy-east"), "test"); err != nil {
			t.Fatal(err)
		}
		g, err := q.Acquire(ctx, tokens[0])
		if err != nil || g == nil {
			t.Fatalf("no deployment grant: %v", err)
		}
		if err := q.Start(ctx, tokens[0], g.AttemptID, g.FencingEpoch); err != nil {
			t.Fatal(err)
		}
		if err := q.Finish(ctx, tokens[0], g.AttemptID, g.FencingEpoch, result); err != nil {
			t.Fatal(err)
		}
		records, err := q.Deploy.ListDeployments(ctx, actor, east)
		if err != nil || len(records) == 0 {
			t.Fatalf("deployment history: %v", err)
		}
		return r.ID, records[0].ID
	}
	first, release := ship("succeeded")
	_, bad := ship("failed")
	ship("succeeded")
	if _, _, err := q.Rerun(ctx, actor, first, "", "test"); !errors.Is(err, engine.ErrConflict) {
		t.Errorf("superseded rerun: %v", err)
	}
	if _, err := q.Rollback(ctx, actor, east, bad, "test"); !errors.Is(err, deploy.ErrConflict) {
		t.Errorf("rollback to failed attempt: %v", err)
	}
	rollback, err := q.Rollback(ctx, actor, east, release, "test")
	if err != nil {
		t.Fatal(err)
	}
	jobs := runJobs(t, q, actor, rollback.ID)
	if statusOf(jobs, "deploy-east") != "manual" || statusOf(jobs, "deploy-west") != "skipped" {
		t.Errorf("rollback statuses: east=%s west=%s", statusOf(jobs, "deploy-east"), statusOf(jobs, "deploy-west"))
	}
}
