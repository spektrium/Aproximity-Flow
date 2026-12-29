//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/deploy"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/platform/health"
	"aproximity.dev/flow/internal/server"
)

func TestEngineQueueAndLeases(t *testing.T) {
	dsn := disposableDatabase(t)
	ctx := context.Background()
	files, err := db.MigrationFS("")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Up(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	pool, err := db.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	accounts, err := identity.NewService(pool, "local-bootstrap-token-1", time.Hour, 2*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	clock := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	queue := &engine.Store{Pool: pool, Accounts: accounts, LeaseFor: time.Minute, Now: func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return clock
	}}
	advance := func(by time.Duration) {
		mu.Lock()
		clock = clock.Add(by)
		mu.Unlock()
	}
	handler := server.NewHandler(server.Options{
		Config:   config.Config{Environment: config.EnvDevelopment, ReadyTimeout: time.Second},
		Logger:   log,
		Store:    health.NewPGStore(pool),
		Version:  "engine-test",
		Identity: &identity.Handler{Service: accounts, Log: log},
		Compiler: &compiler.Handler{Store: &compiler.Store{Pool: pool, Accounts: accounts}, Log: log},
		Engine:   &engine.Handler{Store: queue, Log: log},
	})
	csrf, csrfCookie := csrfToken(t, handler)
	session := bootstrapAdmin(t, handler, csrf, csrfCookie)
	org := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations", map[string]string{"name": "Platform"}, []http.Cookie{session, csrfCookie}, csrf))
	project := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/projects", map[string]string{"name": "flow"}, []http.Cookie{session, csrfCookie}, csrf))
	source := "version: 1\nstages: [build, test]\ndefaults:\n  image: alpine:3.22\njobs:\n  compile:\n    stage: build\n    steps: [{run: echo compile}]\n  gate:\n    stage: build\n    when: manual\n    steps: [{run: echo gate}]\n  ship:\n    stage: test\n    needs: [compile]\n    steps: [{run: echo ship}]\n"
	saved := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipeline", map[string]string{"source": source}, []http.Cookie{session, csrfCookie}, csrf)
	if saved.Code != http.StatusCreated {
		t.Fatalf("snapshot %d %s", saved.Code, saved.Body.String())
	}
	actor := userFrom(t, handler, session)
	_, token := createRunner(t, queue, actor, org)
	run, created, err := queue.CreateRun(ctx, actor, mustParse(t, project), "", "test", engine.RunMeta{})
	if err != nil || !created || run.Status != "queued" {
		t.Fatalf("run %+v created %v err %v", run.Status, created, err)
	}
	grant, err := queue.Acquire(ctx, token)
	if err != nil || grant == nil || grant.JobName != "compile" {
		t.Fatalf("acquire %+v %v", grant, err)
	}
	if statusOf(runJobs(t, queue, actor, run.ID), "gate") != "manual" {
		t.Fatal("manual job took a slot")
	}
	again, err := queue.Acquire(ctx, token)
	if err != nil || again == nil || again.AttemptID != grant.AttemptID {
		t.Fatalf("duplicate acquire %+v %v", again, err)
	}
	if err := queue.Start(ctx, token, grant.AttemptID, grant.FencingEpoch); err != nil {
		t.Fatal(err)
	}
	if err := queue.Finish(ctx, token, grant.AttemptID, grant.FencingEpoch, "succeeded"); err != nil {
		t.Fatal(err)
	}
	if err := queue.Finish(ctx, token, grant.AttemptID, grant.FencingEpoch, "succeeded"); err != nil {
		t.Fatal(err)
	}
	if err := queue.Finish(ctx, token, grant.AttemptID, grant.FencingEpoch, "failed"); err != engine.ErrStale {
		t.Fatalf("changed result %v", err)
	}
	if statusOf(runJobs(t, queue, actor, run.ID), "ship") != "queued" {
		t.Fatalf("ship %s", statusOf(runJobs(t, queue, actor, run.ID), "ship"))
	}

	_ = secondRun(t, queue, actor, project)
	staleGrant, err := queue.Acquire(ctx, token)
	if err != nil || staleGrant == nil {
		t.Fatal(err)
	}
	advance(2 * time.Minute)
	if err := queue.Finish(ctx, token, staleGrant.AttemptID, staleGrant.FencingEpoch, "succeeded"); err != engine.ErrStale {
		t.Fatalf("stale finish %v", err)
	}
	if statusOf(runJobs(t, queue, actor, staleGrant.PipelineID), staleGrant.JobName) != "unknown" {
		t.Fatal("expired finish was accepted")
	}
	if follow, err := queue.Acquire(ctx, token); err != nil || (follow != nil && follow.JobID == staleGrant.JobID) {
		t.Fatalf("lost job was queued again %+v %v", follow, err)
	}

	_ = secondRun(t, queue, actor, project)
	recoverGrant, err := queue.Acquire(ctx, token)
	if err != nil || recoverGrant == nil {
		t.Fatal(err)
	}
	advance(2 * time.Minute)
	count, err := queue.Recover(ctx)
	if err != nil || count != 1 {
		t.Fatalf("recover %d %v", count, err)
	}
	if statusOf(runJobs(t, queue, actor, recoverGrant.PipelineID), recoverGrant.JobName) != "unknown" {
		t.Fatal("restart did not mark the lease unknown")
	}

	raceRun := secondRun(t, queue, actor, project)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = queue.Acquire(ctx, token)
	}()
	go func() {
		defer wg.Done()
		_ = queue.Cancel(ctx, actor, raceRun.ID, "race")
	}()
	wg.Wait()
	for _, job := range runJobs(t, queue, actor, raceRun.ID) {
		if job.Status == "queued" || job.Status == "ready" || job.Status == "pending" {
			t.Fatalf("cancel race left %s %s", job.Name, job.Status)
		}
	}
}

func TestConcurrentAcquireTakesDistinctJobs(t *testing.T) {
	queue, actor, project, tokens := engineFixture(t, "version: 1\nstages: [build]\ndefaults:\n  image: alpine:3.22\njobs:\n  alpha:\n    stage: build\n    steps: [{run: echo a}]\n  beta:\n    stage: build\n    steps: [{run: echo b}]\n")
	run, _, err := queue.CreateRun(context.Background(), actor, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	_ = run
	var grants [2]*engine.Grant
	var wg sync.WaitGroup
	wg.Add(2)
	for i := range grants {
		go func(i int) {
			defer wg.Done()
			grants[i], _ = queue.Acquire(context.Background(), tokens[i])
		}(i)
	}
	wg.Wait()
	if grants[0] == nil || grants[1] == nil || grants[0].JobID == grants[1].JobID {
		t.Fatalf("grants %+v %+v", grants[0], grants[1])
	}
}

func TestConcurrentRunCreationReusesIdempotencyKey(t *testing.T) {
	queue, actor, project, _ := engineFixture(t, "version: 1\nname: Release\nstages: [build]\njobs:\n  alpha:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	type outcome struct {
		run     engine.Run
		created bool
		err     error
	}
	start := make(chan struct{})
	results := make(chan outcome, 2)
	for range 2 {
		go func() {
			<-start
			run, created, err := queue.CreateRun(ctx, actor, project, "repeat", "test", engine.RunMeta{})
			results <- outcome{run, created, err}
		}()
	}
	close(start)
	first, second := <-results, <-results
	if first.err != nil || second.err != nil || first.run.ID != second.run.ID || first.created == second.created {
		t.Fatalf("concurrent runs: %+v %+v", first, second)
	}
	if first.run.Number != 1 || first.run.Name != "Release" || len(first.run.Stages) != 1 || first.run.Stages[0] != "build" {
		t.Fatalf("run metadata %+v", first.run)
	}
	summary, err := queue.ListRuns(ctx, actor, project, true, nil)
	if err != nil || len(summary) != 1 || summary[0].ID != first.run.ID || len(summary[0].Jobs) != 0 {
		t.Fatalf("summary %+v: %v", summary, err)
	}
	later := first.run.CreatedAt.Add(time.Second)
	summary, err = queue.ListRuns(ctx, actor, project, true, &later)
	if err != nil || len(summary) != 0 {
		t.Fatalf("summary after run creation %+v: %v", summary, err)
	}
}

func TestRerunUsesTheOriginalSnapshot(t *testing.T) {
	queue, actor, project, _ := engineFixture(t, "version: 1\nname: Original\nstages: [test]\njobs:\n  test:\n    stage: test\n    image: alpine:3.22\n    steps: [{name: Verify, run: echo old}]\n")
	ctx := context.Background()
	meta := engine.RunMeta{SHA: "0123456789abcdef0123456789abcdef01234567", Ref: "refs/heads/main", Protected: true, Trigger: "manual"}
	run, _, err := queue.CreateRun(ctx, actor, project, "", "test", meta)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := queue.Rerun(ctx, actor, run.ID, "", "test"); !errors.Is(err, engine.ErrConflict) {
		t.Fatalf("rerun active job: %v", err)
	}
	if err := queue.Cancel(ctx, actor, run.ID, "test"); err != nil {
		t.Fatal(err)
	}
	snapshots := compiler.Store{Pool: queue.Pool, Accounts: queue.Accounts}
	if _, err := snapshots.Save(ctx, actor, project, "version: 1\nname: Latest\nstages: [test]\njobs:\n  other:\n    stage: test\n    image: alpine:3.22\n    steps: [{run: echo new}]\n", "test"); err != nil {
		t.Fatal(err)
	}
	repeated, created, err := queue.Rerun(ctx, actor, run.ID, "same", "test")
	if err != nil || !created || repeated.ID == run.ID || repeated.Name != "Original" || repeated.SHA != meta.SHA ||
		repeated.Ref != meta.Ref || repeated.Trigger != "rerun" || len(repeated.Jobs) != 1 || len(repeated.Jobs[0].Steps) != 1 || repeated.Jobs[0].Steps[0] != "Verify" {
		t.Fatalf("rerun: %+v, created %v, error %v", repeated, created, err)
	}
	var protected bool
	if err := queue.Pool.QueryRow(ctx, `SELECT protected FROM job_runs WHERE pipeline_id = $1`, repeated.ID).Scan(&protected); err != nil || protected {
		t.Fatalf("rerun kept a protected flag that no repository policy granted: %v %v", protected, err)
	}
	duplicate, created, err := queue.Rerun(ctx, actor, run.ID, "same", "test")
	if err != nil || created || duplicate.ID != repeated.ID {
		t.Fatalf("duplicate rerun: %+v, created %v, error %v", duplicate, created, err)
	}
}

func engineFixture(t *testing.T, source string) (*engine.Store, uuid.UUID, uuid.UUID, [2]string) {
	t.Helper()
	dsn := disposableDatabase(t)
	ctx := context.Background()
	files, err := db.MigrationFS("")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Up(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	pool, err := db.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	accounts, err := identity.NewService(pool, "local-bootstrap-token-1", time.Hour, 2*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	queue := &engine.Store{Pool: pool, Accounts: accounts}
	handler := server.NewHandler(server.Options{
		Config:   config.Config{Environment: config.EnvDevelopment, ReadyTimeout: time.Second},
		Logger:   log,
		Store:    health.NewPGStore(pool),
		Identity: &identity.Handler{Service: accounts, Log: log},
		Compiler: &compiler.Handler{Store: &compiler.Store{Pool: pool, Accounts: accounts}, Log: log},
		Engine:   &engine.Handler{Store: queue, Log: log},
	})
	csrf, csrfCookie := csrfToken(t, handler)
	session := bootstrapAdmin(t, handler, csrf, csrfCookie)
	actor := userFrom(t, handler, session)
	org := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations", map[string]string{"name": "Platform"}, []http.Cookie{session, csrfCookie}, csrf))
	project := mustParse(t, decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/projects", map[string]string{"name": "flow"}, []http.Cookie{session, csrfCookie}, csrf)))
	saved := call(t, handler, http.MethodPost, "/api/v1/projects/"+project.String()+"/pipeline", map[string]string{"source": source}, []http.Cookie{session, csrfCookie}, csrf)
	if saved.Code != http.StatusCreated {
		t.Fatalf("snapshot %d %s", saved.Code, saved.Body.String())
	}
	_, first := createRunner(t, queue, actor, org)
	_, second := createRunner(t, queue, actor, org)
	return queue, actor, project, [2]string{first, second}
}

func bootstrapAdmin(t *testing.T, handler http.Handler, csrf string, csrfCookie http.Cookie) http.Cookie {
	t.Helper()
	created := call(t, handler, http.MethodPost, "/api/v1/auth/bootstrap", map[string]string{
		"token": "local-bootstrap-token-1", "username": "ada", "email": "ada@example.com", "display_name": "Ada", "password": "correct horse battery",
	}, []http.Cookie{csrfCookie}, csrf)
	if created.Code != http.StatusCreated {
		t.Fatalf("bootstrap %d %s", created.Code, created.Body.String())
	}
	return cookieNamed(t, created, "aflow_session")
}

func createRunner(t *testing.T, queue *engine.Store, actor uuid.UUID, org string) (engine.Runner, string) {
	t.Helper()
	runner, token, err := queue.CreateRunner(context.Background(), actor, mustParse(t, org), "slot", nil, 1, "test")
	if err != nil || token == "" {
		t.Fatalf("runner %v", err)
	}
	return runner, token
}

func userFrom(t *testing.T, handler http.Handler, session http.Cookie) uuid.UUID {
	t.Helper()
	res := call(t, handler, http.MethodGet, "/api/v1/auth/me", nil, []http.Cookie{session})
	var body struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil || res.Code != http.StatusOK {
		t.Fatalf("me %d %s", res.Code, res.Body.String())
	}
	return mustParse(t, body.User.ID)
}

func decodeID(t *testing.T, res *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil || res.Code != http.StatusCreated || body.ID == "" {
		t.Fatalf("id %d %s", res.Code, res.Body.String())
	}
	return body.ID
}

func mustParse(t *testing.T, id string) uuid.UUID {
	t.Helper()
	parsed, err := uuid.Parse(id)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func secondRun(t *testing.T, queue *engine.Store, actor uuid.UUID, project string) engine.Run {
	t.Helper()
	run, _, err := queue.CreateRun(context.Background(), actor, mustParse(t, project), "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	return run
}

func runJobs(t *testing.T, queue *engine.Store, actor uuid.UUID, runID uuid.UUID) []engine.Job {
	t.Helper()
	run, err := queue.GetRun(context.Background(), actor, runID)
	if err != nil {
		t.Fatal(err)
	}
	return run.Jobs
}

func statusOf(jobs []engine.Job, name string) string {
	for _, job := range jobs {
		if job.Name == name {
			return job.Status
		}
	}
	return ""
}

func TestWorkspaceHistory(t *testing.T) {
	queue, actor, project, _ := engineFixture(t, "version: 1\nname: Release\nstages: [build]\njobs:\n  alpha:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n")
	ctx := context.Background()
	var org uuid.UUID
	if err := queue.Pool.QueryRow(ctx, "select organization_id from projects where id=$1", project).Scan(&org); err != nil {
		t.Fatal(err)
	}
	check := func(user, workspace uuid.UUID, filter engine.HistoryFilter, count int, more bool) {
		t.Helper()
		rows, hasMore, err := queue.History(ctx, user, workspace, filter)
		if err != nil || len(rows) != count || more != hasMore {
			t.Fatalf("history length=%d more=%v error=%v", len(rows), hasMore, err)
		}
		for _, row := range rows {
			if row.ProjectID != project || row.JobCount != 1 || row.ProjectName == "" {
				t.Fatal(row)
			}
		}
	}
	check(actor, org, engine.HistoryFilter{}, 0, false)
	for range 26 {
		if _, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := queue.Pool.Exec(ctx, `INSERT INTO projects(id,organization_id,name,slug,created_at) SELECT gen_random_uuid(),$1,'Service '||i,'service-'||i,now() FROM generate_series(1,499) i`, org); err != nil {
		t.Fatal(err)
	}
	days, err := queue.Activity(ctx, actor, org, time.Unix(0, 0))
	if err != nil || len(days) == 0 {
		t.Fatal(days, err)
	}
	var total int
	for _, day := range days {
		total += day.Succeeded + day.Failed + day.Other
	}
	if total != 26 {
		t.Fatal(total)
	}
	if hidden, err := queue.Activity(ctx, uuid.New(), org, time.Unix(0, 0)); err != nil || len(hidden) > 0 {
		t.Fatal(hidden, err)
	}
	check(actor, org, engine.HistoryFilter{Search: "release"}, 25, true)
	check(actor, org, engine.HistoryFilter{Page: 2, Project: project.String()}, 1, false)
	check(actor, org, engine.HistoryFilter{Status: "failed"}, 0, false)
	check(actor, uuid.New(), engine.HistoryFilter{}, 0, false)
	check(uuid.New(), org, engine.HistoryFilter{Project: project.String()}, 0, false)
}

func TestAccessibleHistoryIsGloballyChronological(t *testing.T) {
	queue, actor, project, _ := engineFixture(t, "version: 1\nname: Release\nstages: [build]\njobs:\n  alpha:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n")
	ctx := context.Background()
	var org uuid.UUID
	if err := queue.Pool.QueryRow(ctx, "select organization_id from projects where id=$1", project).Scan(&org); err != nil {
		t.Fatal(err)
	}
	otherOrg := uuid.New()
	otherProject := uuid.New()
	if _, err := queue.Pool.Exec(ctx, `INSERT INTO organizations(id,name,slug,created_at) VALUES ($1,'Other',$2,now())`, otherOrg, "other-"+otherOrg.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Pool.Exec(ctx, `INSERT INTO memberships(organization_id,user_id,role,created_at) VALUES ($1,$2,'owner',now())`, otherOrg, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Pool.Exec(ctx, `INSERT INTO projects(id,organization_id,name,slug,created_at) VALUES ($1,$2,'Other service','other-service',now())`, otherProject, otherOrg); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Pool.Exec(ctx, `
INSERT INTO pipeline_snapshots(id, project_id, source_yaml, compiled, compiler_version, digest, created_by, created_at)
SELECT gen_random_uuid(), $1, source_yaml, compiled, compiler_version, digest, created_by, now()
FROM pipeline_snapshots WHERE project_id=$2 ORDER BY created_at DESC LIMIT 1`, otherProject, project); err != nil {
		t.Fatal(err)
	}
	first, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := queue.CreateRun(ctx, actor, otherProject, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Pool.Exec(ctx, `UPDATE pipeline_runs SET created_at=now() - interval '2 minutes' WHERE id=$1`, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Pool.Exec(ctx, `UPDATE pipeline_runs SET created_at=now() - interval '1 minutes' WHERE id=$1`, second.ID); err != nil {
		t.Fatal(err)
	}
	rows, more, err := queue.HistoryAccessible(ctx, actor, engine.HistoryFilter{})
	if err != nil || more || len(rows) != 2 || rows[0].ID != second.ID || rows[1].ID != first.ID {
		t.Fatalf("global history order: %+v more=%v err=%v", rows, more, err)
	}
	hidden, more, err := queue.HistoryAccessible(ctx, uuid.New(), engine.HistoryFilter{})
	if err != nil || more || len(hidden) != 0 {
		t.Fatalf("stranger history: %+v %v %v", hidden, more, err)
	}
	active, err := queue.ActiveAccessible(ctx, actor)
	if err != nil || active != 2 {
		t.Fatalf("active count: %d %v", active, err)
	}
	hiddenActive, err := queue.ActiveAccessible(ctx, uuid.New())
	if err != nil || hiddenActive != 0 {
		t.Fatalf("stranger active count: %d %v", hiddenActive, err)
	}
	items, more, total, err := queue.Attention(ctx, actor, engine.AttentionFilter{Page: 1})
	if err != nil || more || total != len(items) {
		t.Fatalf("attention: %+v more=%v total=%d err=%v", items, more, total, err)
	}
}

func TestAttentionApprovalUsesRealCapability(t *testing.T) {
	queue, actor, project, _ := engineFixture(t, "version: 3\nname: Gate\njobs:\n  ship:\n    image: alpine:3.22\n    environment: review\n    steps: [{run: echo ship}]\n")
	ctx := context.Background()
	queue.Deploy = &deploy.Service{Pool: queue.Pool, Accounts: queue.Accounts}
	if _, err := queue.Deploy.CreateEnvironment(ctx, actor, project, deploy.Environment{
		Name: "review", Kind: "staging", ApprovalPolicy: json.RawMessage(`{"required_count":1,"prevent_self":true}`),
	}, "test"); err != nil {
		t.Fatal(err)
	}
	run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Jobs) != 1 || run.Jobs[0].Status != "awaiting_approval" {
		t.Fatalf("job status: %+v", run.Jobs)
	}
	author, more, total, err := queue.Attention(ctx, actor, engine.AttentionFilter{Page: 1, Project: project.String()})
	if err != nil || more || total != 1 || len(author) != 1 || author[0].Reason != "approval" || author[0].CanAct {
		t.Fatalf("author attention: %+v more=%v total=%d err=%v", author, more, total, err)
	}
	reviewer, _, err := queue.Accounts.CreateUser(ctx, actor, "reviewer", "reviewer@example.test", "Reviewer", "member", "test")
	if err != nil {
		t.Fatal(err)
	}
	details, err := queue.Accounts.GetProject(ctx, actor, project)
	if err != nil {
		t.Fatal(err)
	}
	if err := queue.Accounts.AddMember(ctx, actor, details.OrganizationID, "reviewer", "member", "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Pool.Exec(ctx, `INSERT INTO project_memberships(project_id,user_id,role,created_at) VALUES ($1,$2,'admin',now())`, project, reviewer.ID); err != nil {
		t.Fatal(err)
	}
	listed, more, total, err := queue.Attention(ctx, reviewer.ID, engine.AttentionFilter{Page: 1, Project: project.String()})
	if err != nil || more || total != 1 || len(listed) != 1 || !listed[0].CanAct {
		t.Fatalf("reviewer attention: %+v more=%v total=%d err=%v", listed, more, total, err)
	}
	for _, mutation := range []string{"expires_at=now()-interval '1 minute'", "expires_at=NULL,status='rejected'"} {
		if _, err := queue.Pool.Exec(ctx, "UPDATE approvals SET "+mutation+" WHERE job_id=$1", run.Jobs[0].ID); err != nil {
			t.Fatal(err)
		}
		if items, _, count, err := queue.Attention(ctx, reviewer.ID, engine.AttentionFilter{Reason: "approval"}); err != nil || count != 0 || len(items) != 0 {
			t.Fatal(items, count, err)
		}
	}
}
