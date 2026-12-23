//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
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

func TestOrdinaryJobReceivesInstanceTrustWithoutEnvironmentGate(t *testing.T) {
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
	service := &deploy.Service{Pool: pool, Accounts: accounts}
	queue := &engine.Store{Pool: pool, Accounts: accounts, Deploy: service}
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
	org := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations", map[string]string{"name": "Trust"}, []http.Cookie{session, csrfCookie}, csrf))
	project := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/projects", map[string]string{"name": "trust-job"}, []http.Cookie{session, csrfCookie}, csrf))
	source := "version: 1\nstages: [test]\ndefaults:\n  image: alpine:3.22\njobs:\n  plan:\n    stage: test\n    steps: [{run: echo plan}]\n"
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
	var jobID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM job_runs WHERE pipeline_id = $1`, run.ID).Scan(&jobID); err != nil {
		t.Fatal(err)
	}
	var gates int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM job_gates WHERE job_id = $1`, jobID).Scan(&gates); err != nil {
		t.Fatal(err)
	}
	if gates != 0 {
		t.Fatalf("ordinary job stored a gate")
	}
	const marker = "job-ca-marker"
	if _, err := pool.Exec(ctx, `
		INSERT INTO instance_trust (id, ca_pem, http_proxy, https_proxy, no_proxy, registry_ca_pem, git_ca_pem, job_ca_pem, ssh_known_hosts, private_dns, updated_at)
		VALUES (1, '', 'http://proxy.example:8080', '', 'localhost', '', '', $1, 'example ssh-ed25519 AAAA', '10.0.0.53', now())
		ON CONFLICT (id) DO UPDATE SET http_proxy = EXCLUDED.http_proxy, no_proxy = EXCLUDED.no_proxy, job_ca_pem = EXCLUDED.job_ca_pem,
			ssh_known_hosts = EXCLUDED.ssh_known_hosts, private_dns = EXCLUDED.private_dns, updated_at = EXCLUDED.updated_at`, marker); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	creds, err := service.Credentials(ctx, tx, jobID)
	if err != nil {
		t.Fatal(err)
	}
	if creds.JobCA != marker || creds.HTTPProxy != "http://proxy.example:8080" || creds.NoProxy != "localhost" || creds.KnownHosts != "example ssh-ed25519 AAAA" {
		t.Fatalf("trust %+v", creds)
	}
	if len(creds.DNS) != 1 || creds.DNS[0] != "10.0.0.53" {
		t.Fatalf("dns %+v", creds.DNS)
	}
	if len(creds.Env) != 0 || len(creds.Locked) != 0 {
		t.Fatalf("ordinary job received environment secrets: %+v", creds)
	}
}
