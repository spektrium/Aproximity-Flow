//go:build integration

package integration

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"os/exec"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/agent"
	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/executor"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/logs"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/platform/health"
	"aproximity.dev/flow/internal/server"
)

func TestRunnerEnrollsAndRunsAContainer(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Fatal("docker is required for the runner acceptance test")
	}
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
	source := "version: 1\nstages: [build]\ndefaults:\n  image: alpine:3.22\njobs:\n  compile:\n    stage: build\n    tags: [linux]\n    steps: [{run: echo runner-ok}]\n"
	saved := call(t, handler, http.MethodPost, "/api/v1/projects/"+project.String()+"/pipeline", map[string]string{"source": source}, []http.Cookie{session, csrfCookie}, csrf)
	if saved.Code != http.StatusCreated {
		t.Fatalf("snapshot %d %s", saved.Code, saved.Body.String())
	}
	_, wrongEnrollment := mustRunner(t, queue, actor, org, []string{"gpu"}, false)
	wrongToken, _, err := queue.Enroll(ctx, wrongEnrollment, "dev", 1)
	if err != nil {
		t.Fatal(err)
	}
	run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	if grant, err := queue.Acquire(ctx, wrongToken); err != nil || grant != nil {
		t.Fatalf("gpu runner matched a linux job: %+v %v", grant, err)
	}
	_, token := mustRunner(t, queue, actor, org, []string{"linux"}, false)
	credential, runner, err := queue.Enroll(ctx, token, "dev", engine.ProtocolVersion)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := queue.Enroll(ctx, token, "dev", engine.ProtocolVersion); err != engine.ErrConflict {
		t.Fatalf("duplicate enrollment %v", err)
	}
	if _, _, err := queue.Enroll(ctx, token, "dev", 99); err != engine.ErrConflict && err != engine.ErrUnsupported {
		t.Fatalf("bad protocol %v", err)
	}
	_ = runner
	grant, err := queue.Acquire(ctx, credential)
	if err != nil || grant == nil || grant.Image != "alpine:3.22" {
		t.Fatalf("grant %+v %v", grant, err)
	}
	if err := (storeClient{queue, credential}).run(ctx, *grant); err != nil {
		t.Fatal(err)
	}
	if statusOf(runJobs(t, queue, actor, run.ID), "compile") != "succeeded" {
		t.Fatal("container run did not succeed")
	}

	protectedRun, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{Protected: true})
	if err != nil {
		t.Fatal(err)
	}
	if grant, err := queue.Acquire(ctx, credential); err != nil || grant != nil {
		t.Fatalf("unprotected runner took a protected job %+v %v", grant, err)
	}
	_, protectedToken := mustRunner(t, queue, actor, org, []string{"linux"}, true)
	protectedCredential, _, err := queue.Enroll(ctx, protectedToken, "dev", 1)
	if err != nil {
		t.Fatal(err)
	}
	protectedGrant, err := queue.Acquire(ctx, protectedCredential)
	if err != nil || protectedGrant == nil || protectedGrant.PipelineID != protectedRun.ID {
		t.Fatalf("protected match %+v %v", protectedGrant, err)
	}
	if err := queue.Finish(ctx, protectedCredential, protectedGrant.AttemptID, protectedGrant.FencingEpoch, "canceled"); err != nil {
		t.Fatal(err)
	}

	if err := queue.Heartbeat(ctx, credential, "dev", 1); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	clock = clock.Add(2 * time.Minute)
	mu.Unlock()
	count, err := queue.Sweep(ctx)
	if err != nil || count < 1 {
		t.Fatalf("sweep %d %v", count, err)
	}

	revokedRunner, revokedEnrollment := mustRunner(t, queue, actor, org, nil, false)
	revokedCredential, _, err := queue.Enroll(ctx, revokedEnrollment, "dev", 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := queue.Revoke(ctx, actor, revokedRunner.ID, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Acquire(ctx, revokedCredential); err != engine.ErrUnauthenticated {
		t.Fatalf("revoked acquire %v", err)
	}

	if err := queue.Heartbeat(ctx, credential, "dev", 1); err != nil {
		t.Fatal(err)
	}
	sleepSource := "version: 1\nstages: [build]\ndefaults:\n  image: alpine:3.22\njobs:\n  compile:\n    stage: build\n    tags: [linux]\n    timeout: 60\n    steps: [{run: sleep 30}]\n"
	saved = call(t, handler, http.MethodPost, "/api/v1/projects/"+project.String()+"/pipeline", map[string]string{"source": sleepSource}, []http.Cookie{session, csrfCookie}, csrf)
	if saved.Code != http.StatusCreated {
		t.Fatalf("sleep snapshot %d %s", saved.Code, saved.Body.String())
	}
	sleepRun, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	sleepGrant, err := queue.Acquire(ctx, credential)
	if err != nil || sleepGrant == nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	go func() {
		finished <- (storeClient{queue, credential}).run(context.Background(), *sleepGrant)
	}()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if statusOf(runJobs(t, queue, actor, sleepRun.ID), "compile") == "running" {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if err := queue.Cancel(ctx, actor, sleepRun.ID, "cancel"); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-finished:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(40 * time.Second):
		t.Fatal("cancel did not stop the container")
	}
	if statusOf(runJobs(t, queue, actor, sleepRun.ID), "compile") != "canceled" {
		t.Fatalf("status %s", statusOf(runJobs(t, queue, actor, sleepRun.ID), "compile"))
	}
	out, err := exec.Command("docker", "ps", "-aq", "--filter", "label=aflow.attempt="+sleepGrant.AttemptID.String()).Output()
	if err != nil || len(out) != 0 {
		t.Fatalf("container left behind %q %v", out, err)
	}
}

func mustRunner(t *testing.T, queue *engine.Store, actor uuid.UUID, org string, tags []string, protected bool) (engine.Runner, string) {
	t.Helper()
	runner, token, _, err := queue.CreateEnrollment(context.Background(), actor, mustParse(t, org), "slot-"+uuid.NewString()[:8], tags, 1, protected, "test")
	if err != nil || token == "" {
		t.Fatalf("enrollment %v", err)
	}
	return runner, token
}

type storeClient struct {
	store *engine.Store
	token string
}

func (c storeClient) run(ctx context.Context, grant engine.Grant) error {
	return agent.Execute(ctx, c, executor.Docker{}, grant)
}

func (c storeClient) Start(ctx context.Context, attemptID string, epoch int64) error {
	return c.store.Start(ctx, c.token, mustParseID(attemptID), epoch)
}

func (c storeClient) Renew(ctx context.Context, leaseID string, epoch int64) (engine.Renewal, error) {
	return c.store.Renew(ctx, c.token, mustParseID(leaseID), epoch)
}

func (c storeClient) Finish(ctx context.Context, attemptID string, epoch int64, result string) error {
	return c.store.Finish(ctx, c.token, mustParseID(attemptID), epoch, result)
}

func (c storeClient) Upload(ctx context.Context, attemptID string, epoch, sequence int64, payload []byte) error {
	_, err := (&logs.Store{Pool: c.store.Pool, Accounts: c.store.Accounts, Now: c.store.Now}).Append(ctx, c.token, mustParseID(attemptID), epoch, sequence, payload)
	return err
}

func mustParseID(id string) uuid.UUID {
	parsed, _ := uuid.Parse(id)
	return parsed
}
