//go:build integration

package integration

import (
	"context"
	"encoding/json"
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
