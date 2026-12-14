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
	"aproximity.dev/flow/internal/variables"
)

func TestOrdinaryJobsStayQueuedWhenDeploymentsAreAttached(t *testing.T) {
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
	queue.Deploy = &deploy.Service{Pool: pool, Accounts: accounts}
	handler := server.NewHandler(server.Options{
		Config:   config.Config{Environment: config.EnvDevelopment, ReadyTimeout: time.Second, RunnerAllowHTTP: true},
		Logger:   log,
		Store:    health.NewPGStore(pool),
		Identity: &identity.Handler{Service: accounts, Log: log},
		Compiler: &compiler.Handler{Store: &compiler.Store{Pool: pool, Accounts: accounts}, Log: log},
		Engine:   &engine.Handler{Store: queue, Log: log},
	})
	csrf, csrfCookie := csrfToken(t, handler)
	session := bootstrapAdmin(t, handler, csrf, csrfCookie)
	org := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations", map[string]string{"name": "Platform"}, []http.Cookie{session, csrfCookie}, csrf))
	project := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/projects", map[string]string{"name": "logs-1"}, []http.Cookie{session, csrfCookie}, csrf))
	source := "version: 1\nstages: [test]\ndefaults:\n  tags: [logs-1]\n  image: alpine:3.22\njobs:\n  alpha:\n    stage: test\n    steps: [{run: echo alpha}]\n  beta:\n    stage: test\n    needs: [alpha]\n    steps: [{name: Check beta, run: echo beta}]\n"
	if saved := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipeline", map[string]string{"source": source}, []http.Cookie{session, csrfCookie}, csrf); saved.Code != http.StatusCreated {
		t.Fatalf("snapshot %d %s", saved.Code, saved.Body.String())
	}
	created := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipelines", map[string]any{}, []http.Cookie{session, csrfCookie}, csrf)
	if created.Code != http.StatusCreated {
		t.Fatalf("run %d %s", created.Code, created.Body.String())
	}
	var run struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &run); err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(ctx, `SELECT j.name, j.status, j.protected, j.tags::text, coalesce(g.services::text, '<none>'), coalesce(g.network_enforced, '') FROM job_runs j LEFT JOIN job_gates g ON g.job_id = j.id WHERE j.pipeline_id = $1 ORDER BY j.name`, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name, status, tags, services, network string
		var protected bool
		if err := rows.Scan(&name, &status, &protected, &tags, &services, &network); err != nil {
			t.Fatal(err)
		}
		if services != "<none>" {
			t.Fatalf("job %s stored a gate for an ordinary plan: services=%s network=%s", name, services, network)
		}
		if name == "alpha" && status != "queued" {
			t.Fatalf("alpha %s", status)
		}
		if name == "beta" && status != "pending" {
			t.Fatalf("beta %s", status)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	registration := call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/runners", map[string]any{"name": "logs-1", "tags": []string{"logs-1"}, "concurrency": 1}, []http.Cookie{session, csrfCookie}, csrf)
	if registration.Code != http.StatusCreated {
		t.Fatalf("runner %d %s", registration.Code, registration.Body.String())
	}
	var enrolled struct {
		Token string `json:"enrollment_token"`
	}
	if err := json.Unmarshal(registration.Body.Bytes(), &enrolled); err != nil {
		t.Fatal(err)
	}
	exchange := call(t, handler, http.MethodPost, "/runner/v1/enroll", map[string]any{"token": enrolled.Token, "version": "e2e", "protocol": 1}, nil)
	if exchange.Code != http.StatusCreated {
		t.Fatalf("enroll %d %s", exchange.Code, exchange.Body.String())
	}
	var credential struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(exchange.Body.Bytes(), &credential); err != nil {
		t.Fatal(err)
	}
	first := acquireJob(t, handler, credential.Token)
	if first.PipelineID != run.ID || first.JobName != "alpha" {
		t.Fatalf("first grant %+v", first)
	}
	if err := queue.Start(ctx, credential.Token, first.AttemptID, first.Epoch); err != nil {
		t.Fatal(err)
	}
	if err := queue.Finish(ctx, credential.Token, first.AttemptID, first.Epoch, "succeeded"); err != nil {
		t.Fatal(err)
	}
	second := acquireJob(t, handler, credential.Token)
	if second.PipelineID != run.ID || second.JobName != "beta" {
		t.Fatalf("second grant %+v", second)
	}
}

func acquireJob(t *testing.T, handler http.Handler, token string) struct {
	PipelineID string    `json:"pipeline_id"`
	JobName    string    `json:"job_name"`
	AttemptID  uuid.UUID `json:"attempt_id"`
	Epoch      int64     `json:"fencing_epoch"`
} {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/runner/v1/acquire", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("acquire %d", res.Code)
	}
	var grant struct {
		PipelineID string    `json:"pipeline_id"`
		JobName    string    `json:"job_name"`
		AttemptID  uuid.UUID `json:"attempt_id"`
		Epoch      int64     `json:"fencing_epoch"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &grant); err != nil {
		t.Fatal(err)
	}
	return grant
}

func TestEnvironmentSecretsFollowProtectionAndStayMaskedUntilFinish(t *testing.T) {
	const document = `version: 3
jobs:
  ship:
    image: alpine:3.22
    environment: staging
    steps:
      - run: echo job
`
	queue, actor, project, ordinary := engineFixture(t, document)
	ctx := t.Context()
	key := make([]byte, 32)
	service := &deploy.Service{Pool: queue.Pool, Accounts: queue.Accounts, Key: key}
	queue.Deploy = service
	configured, err := service.CreateEnvironment(ctx, actor, project, deploy.Environment{Name: "staging", Kind: "testing"}, "test")
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{"ENV_MODE": "fixture", "ENV_TOKEN": "overlapping-test-secret"} {
		if err := service.PutVariable(ctx, actor, configured.ID, name, value, name == "ENV_TOKEN", "test"); err != nil {
			t.Fatal(err)
		}
	}
	stored := &variables.Store{Pool: queue.Pool, Accounts: queue.Accounts, Key: key, AdditionalLogMasks: service.LogMasks}
	queue.Environment = stored.ForJob
	if _, err := stored.Create(ctx, actor, project, "SHORT_TOKEN", "overlapping", true, "test"); err != nil {
		t.Fatal(err)
	}

	member, err := queue.Accounts.GetProject(ctx, actor, project)
	if err != nil {
		t.Fatal(err)
	}
	_, enrollment, _, err := queue.CreateEnrollment(ctx, actor, member.OrganizationID, "protected", nil, 1, true, "test")
	if err != nil {
		t.Fatal(err)
	}
	protected, _, err := queue.Enroll(ctx, enrollment, "test", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Pool.Exec(ctx, "UPDATE runners SET module_abi = 1"); err != nil {
		t.Fatal(err)
	}

	run, _, err := queue.CreateRun(ctx, actor, project, "", "ordinary", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	open, err := queue.Acquire(ctx, ordinary[0])
	if err != nil || open == nil || open.PipelineID != run.ID {
		t.Fatalf("ordinary lease: %v", err)
	}
	if open.Env["ENV_MODE"] != "fixture" || open.Env["ENV_TOKEN"] != "" {
		t.Fatal("ordinary lease received the wrong environment values")
	}
	if err := queue.Start(ctx, ordinary[0], open.AttemptID, open.FencingEpoch); err != nil {
		t.Fatal(err)
	}
	if err := queue.Finish(ctx, ordinary[0], open.AttemptID, open.FencingEpoch, "succeeded"); err != nil {
		t.Fatal(err)
	}

	run, _, err = queue.CreateRun(ctx, actor, project, "", "protected", engine.RunMeta{Protected: true})
	if err != nil {
		t.Fatal(err)
	}
	closed, err := queue.Acquire(ctx, protected)
	if err != nil || closed == nil || closed.PipelineID != run.ID {
		t.Fatalf("protected lease: %v", err)
	}
	if closed.Env["ENV_TOKEN"] != "overlapping-test-secret" {
		t.Fatal("protected lease did not receive the scoped secret")
	}
	masked, err := stored.Redact(ctx, closed.AttemptID, []byte("value=overlapping-test-secret"))
	if err != nil || string(masked) != "value=***" {
		t.Fatal("protected environment secret was not fully masked")
	}
	if err := service.PutVariable(ctx, actor, configured.ID, "ENV_TOKEN", "replacement-fixture", true, "test"); !errors.Is(err, deploy.ErrConflict) {
		t.Fatalf("replaced a secret issued to an active deployment: %v", err)
	}
	if err := queue.Start(ctx, protected, closed.AttemptID, closed.FencingEpoch); err != nil {
		t.Fatal(err)
	}
	if err := queue.Finish(ctx, protected, closed.AttemptID, closed.FencingEpoch, "succeeded"); err != nil {
		t.Fatal(err)
	}
	if err := service.PutVariable(ctx, actor, configured.ID, "ENV_TOKEN", "replacement-fixture", true, "test"); err != nil {
		t.Fatal(err)
	}
}

func TestDeploymentApprovalDoesNotLeaseAndSameEnvironmentSerializes(t *testing.T) {
	const document = `version: 3
jobs:
  ship:
    image: alpine:3.22
    environment: staging
    steps:
      - run: echo job
`
	queue, actor, project, runners := engineFixture(t, document)
	ctx := t.Context()
	service := &deploy.Service{Pool: queue.Pool, Accounts: queue.Accounts}
	queue.Deploy = service
	env, err := service.CreateEnvironment(ctx, actor, project, deploy.Environment{
		Name: "staging", Kind: "testing", ApprovalPolicy: json.RawMessage(`{"required_count":1}`),
	}, "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Pool.Exec(ctx, "UPDATE runners SET module_abi = 1"); err != nil {
		t.Fatal(err)
	}
	first, _, err := queue.CreateRun(ctx, actor, project, "", "first", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := queue.CreateRun(ctx, actor, project, "", "second", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	if grant, err := queue.Acquire(ctx, runners[0]); err != nil || grant != nil {
		t.Fatalf("unapproved deployment leased: %v", err)
	}
	approvals, err := service.ListApprovals(ctx, actor, project)
	if err != nil || len(approvals) != 2 {
		t.Fatalf("pending approvals: %d %v", len(approvals), err)
	}
	for _, run := range []uuid.UUID{first.ID, second.ID} {
		for _, approval := range approvals {
			if approval.PipelineID == run {
				if err := service.DecideApproval(ctx, actor, approval.ID, "approve", "fixture", "test"); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	grant, err := queue.Acquire(ctx, runners[0])
	if err != nil || grant == nil || grant.PipelineID != first.ID {
		t.Fatalf("first deployment did not lease: %v", err)
	}
	if next, err := queue.Acquire(ctx, runners[1]); err != nil || next != nil {
		t.Fatalf("second deployment leased while the environment was occupied: %v", err)
	}
	if err := queue.Start(ctx, runners[0], grant.AttemptID, grant.FencingEpoch); err != nil {
		t.Fatal(err)
	}
	if err := queue.Finish(ctx, runners[0], grant.AttemptID, grant.FencingEpoch, "succeeded"); err != nil {
		t.Fatal(err)
	}
	records, err := service.ListDeployments(ctx, actor, env.ID)
	if err != nil || len(records) != 1 || records[0].Result != "succeeded" || records[0].Health != "unknown" {
		t.Fatalf("first deployment record: %+v %v", records, err)
	}
	next, err := queue.Acquire(ctx, runners[1])
	if err != nil || next == nil || next.PipelineID != second.ID {
		t.Fatalf("second deployment did not lease after lock release: %v", err)
	}
}

func TestManualDeploymentChecksTheActorAfterApproval(t *testing.T) {
	const document = `version: 3
jobs:
  deploy:
    image: alpine:3.22
    environment: staging
    manual: true
    steps: [{run: echo deploy}]
  verify:
    image: alpine:3.22
    needs: [deploy]
    steps: [{run: echo verify}]
`
	queue, owner, project, runners := engineFixture(t, document)
	ctx := t.Context()
	service := &deploy.Service{Pool: queue.Pool, Accounts: queue.Accounts}
	queue.Deploy = service
	_, err := service.CreateEnvironment(ctx, owner, project, deploy.Environment{
		Name: "staging", Kind: "testing", Protected: true, AllowedRefs: []string{"refs/heads/main"},
		ApprovalPolicy: json.RawMessage(`{"required_count":1}`),
	}, "test")
	if err != nil {
		t.Fatal(err)
	}
	p, err := queue.Accounts.GetProject(ctx, owner, project)
	if err != nil {
		t.Fatal(err)
	}
	writer, _, err := queue.Accounts.CreateUser(ctx, owner, "operator", "operator@example.com", "Operator", "member", "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := queue.Accounts.AddMember(ctx, owner, p.OrganizationID, "operator", "member", "test"); err != nil {
		t.Fatal(err)
	}
	if err := queue.Accounts.GrantProject(ctx, owner, project, "operator", "write", "test"); err != nil {
		t.Fatal(err)
	}
	run, _, err := queue.CreateRun(ctx, owner, project, "", "test", engine.RunMeta{
		Trigger: "manual", Ref: "refs/heads/main", Protected: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	approvals, err := service.ListApprovals(ctx, owner, project)
	if err != nil || len(approvals) != 1 {
		t.Fatalf("expected one approval: %+v %v", approvals, err)
	}
	if err := service.DecideApproval(ctx, writer.ID, approvals[0].ID, "approve", "", "test"); !errors.Is(err, deploy.ErrForbidden) {
		t.Fatalf("write access authorized approval: %v", err)
	}
	if err := service.DecideApproval(ctx, owner, approvals[0].ID, "approve", "", "test"); err != nil {
		t.Fatal(err)
	}
	// A new engine instance must observe the same manual gate from PostgreSQL.
	restarted := &engine.Store{Pool: queue.Pool, Accounts: queue.Accounts, Deploy: service}
	jobs := runJobs(t, restarted, owner, run.ID)
	if statusOf(jobs, "deploy") != "manual" || statusOf(jobs, "verify") != "pending" {
		t.Fatalf("manual and downstream state: %+v", jobs)
	}
	if grant, err := restarted.Acquire(ctx, runners[0]); err != nil || grant != nil {
		t.Fatalf("manual deployed before Play: %+v %v", grant, err)
	}
	if err := restarted.Play(ctx, writer.ID, approvals[0].JobID, "test"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("write access started a protected deployment: %v", err)
	}
	if err := restarted.Play(ctx, owner, approvals[0].JobID, "test"); err != nil {
		t.Fatal(err)
	}
	if err := restarted.Play(ctx, owner, approvals[0].JobID, "test"); !errors.Is(err, engine.ErrConflict) {
		t.Fatalf("duplicate Play: %v", err)
	}
	if statusOf(runJobs(t, restarted, owner, run.ID), "verify") != "pending" {
		t.Fatal("verify became ready before deployment finished")
	}
}

func TestProtectedPlayAndRetryRequireTheSamePermission(t *testing.T) {
	const document = `version: 3
jobs:
  deploy:
    image: alpine:3.22
    environment: staging
    manual: true
    steps: [{run: echo deploy}]
`
	queue, owner, project, _ := engineFixture(t, document)
	ctx := t.Context()
	service := &deploy.Service{Pool: queue.Pool, Accounts: queue.Accounts}
	queue.Deploy = service
	if _, err := queue.Pool.Exec(ctx, `UPDATE runners SET module_abi = 1`); err != nil {
		t.Fatal(err)
	}
	env, err := service.CreateEnvironment(ctx, owner, project, deploy.Environment{Name: "staging", Kind: "testing"}, "test")
	if err != nil {
		t.Fatal(err)
	}
	writer, _, err := queue.Accounts.CreateUser(ctx, owner, "operator", "operator@example.com", "Operator", "member", "test")
	if err != nil {
		t.Fatal(err)
	}
	member, err := queue.Accounts.GetProject(ctx, owner, project)
	if err != nil {
		t.Fatal(err)
	}
	if err := queue.Accounts.AddMember(ctx, owner, member.OrganizationID, "operator", "member", "test"); err != nil {
		t.Fatal(err)
	}
	if err := queue.Accounts.GrantProject(ctx, owner, project, "operator", "write", "test"); err != nil {
		t.Fatal(err)
	}
	ordinary, _, err := queue.CreateRun(ctx, owner, project, "", "ordinary", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	ordinaryJob := jobID(t, runJobs(t, queue, owner, ordinary.ID), "deploy")
	if got := runJobs(t, queue, writer.ID, ordinary.ID)[0].PlayBlocked; got != "forbidden" {
		t.Fatalf("play hint before grant: %q", got)
	}
	if err := queue.Play(ctx, writer.ID, ordinaryJob, "test"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("deploy permission was not required: %v", err)
	}
	if err := service.SetAccess(ctx, owner, env.ID, []deploy.Access{{
		Kind: "user", Subject: writer.ID.String(), Permission: "deploy",
	}}, "test"); err != nil {
		t.Fatal(err)
	}

	protected, _, err := queue.CreateRun(ctx, owner, project, "", "protected", engine.RunMeta{Protected: true})
	if err != nil {
		t.Fatal(err)
	}
	protectedJob := jobID(t, runJobs(t, queue, owner, protected.ID), "deploy")
	if got := runJobs(t, queue, writer.ID, ordinary.ID)[0].PlayBlocked; got != "" {
		t.Fatalf("play hint after grant: %q", got)
	}
	if got := runJobs(t, queue, writer.ID, protected.ID)[0].PlayBlocked; got != "forbidden" {
		t.Fatalf("protected play hint: %q", got)
	}
	if err := queue.Play(ctx, writer.ID, protectedJob, "test"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("deploy permission started a protected job: %v", err)
	}
	if statusOf(runJobs(t, queue, owner, protected.ID), "deploy") != "manual" {
		t.Fatal("forbidden Play changed the protected job")
	}
	if err := queue.Play(ctx, owner, protectedJob, "test"); err != nil {
		t.Fatal(err)
	}
	_, enrollment, _, err := queue.CreateEnrollment(ctx, owner, member.OrganizationID, "protected-slot", nil, 1, true, "test")
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := queue.Enroll(ctx, enrollment, "test", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Pool.Exec(ctx, `UPDATE runners SET module_abi = 1`); err != nil {
		t.Fatal(err)
	}
	grant, err := queue.Acquire(ctx, token)
	if err != nil || grant == nil || grant.JobID != protectedJob {
		t.Fatalf("protected job was not leased: %+v %v", grant, err)
	}
	if err := queue.Start(ctx, token, grant.AttemptID, grant.FencingEpoch); err != nil {
		t.Fatal(err)
	}
	if err := queue.Finish(ctx, token, grant.AttemptID, grant.FencingEpoch, "failed"); err != nil {
		t.Fatal(err)
	}
	if err := queue.Retry(ctx, writer.ID, protectedJob, "test"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("deploy permission retried a protected job: %v", err)
	}
	if err := queue.Retry(ctx, owner, protectedJob, "test"); err != nil {
		t.Fatal(err)
	}
	if got := statusOf(runJobs(t, queue, owner, protected.ID), "deploy"); got != "queued" {
		var reason string
		_ = queue.Pool.QueryRow(ctx, `SELECT coalesce(reason, '') FROM job_gates WHERE job_id = $1`, protectedJob).Scan(&reason)
		t.Fatalf("owner retry left %s (%s)", got, reason)
	}
	if err := queue.Play(ctx, writer.ID, ordinaryJob, "test"); err != nil {
		t.Fatalf("writer with deploy could not play an ordinary job: %v", err)
	}
	if got := statusOf(runJobs(t, queue, owner, ordinary.ID), "deploy"); got != "queued" && got != "waiting_lock" {
		t.Fatalf("ordinary deployment status %s", got)
	}
}

func TestRevokedInitiatorBlocksDeployment(t *testing.T) {
	const document = `version: 3
jobs:
  deploy:
    image: alpine:3.22
    environment: staging
    manual: true
    steps: [{run: echo deploy}]
`
	queue, owner, project, _ := engineFixture(t, document)
	ctx := t.Context()
	service := &deploy.Service{Pool: queue.Pool, Accounts: queue.Accounts}
	queue.Deploy = service
	if _, err := service.CreateEnvironment(ctx, owner, project, deploy.Environment{Name: "staging", Kind: "testing"}, "test"); err != nil {
		t.Fatal(err)
	}
	planner, _, err := queue.Accounts.CreateUser(ctx, owner, "planner", "planner@example.com", "Planner", "member", "test")
	if err != nil {
		t.Fatal(err)
	}
	member, err := queue.Accounts.GetProject(ctx, owner, project)
	if err != nil {
		t.Fatal(err)
	}
	if err := queue.Accounts.AddMember(ctx, owner, member.OrganizationID, "planner", "member", "test"); err != nil {
		t.Fatal(err)
	}
	if err := queue.Accounts.GrantProject(ctx, owner, project, "planner", "admin", "test"); err != nil {
		t.Fatal(err)
	}
	run, _, err := queue.CreateRun(ctx, planner.ID, project, "", "planner", engine.RunMeta{Protected: true})
	if err != nil {
		t.Fatal(err)
	}
	job := jobID(t, runJobs(t, queue, owner, run.ID), "deploy")
	if statusOf(runJobs(t, queue, owner, run.ID), "deploy") != "manual" {
		t.Fatal("planner did not leave a manual deployment")
	}
	if err := queue.Accounts.GrantProject(ctx, owner, project, "planner", "write", "test"); err != nil {
		t.Fatal(err)
	}
	if err := queue.Play(ctx, owner, job, "test"); err != nil {
		t.Fatal(err)
	}
	if statusOf(runJobs(t, queue, owner, run.ID), "deploy") != "failed" {
		t.Fatal("revoked initiator did not fail the deployment")
	}
	var reason string
	if err := queue.Pool.QueryRow(ctx, `SELECT reason FROM job_gates WHERE job_id = $1`, job).Scan(&reason); err != nil {
		t.Fatal(err)
	}
	if reason != "environment_forbidden" {
		t.Fatalf("reason %s", reason)
	}
}

func jobID(t *testing.T, jobs []engine.Job, name string) uuid.UUID {
	t.Helper()
	for _, job := range jobs {
		if job.Name == name {
			return job.ID
		}
	}
	t.Fatalf("missing job %s", name)
	return uuid.Nil
}
