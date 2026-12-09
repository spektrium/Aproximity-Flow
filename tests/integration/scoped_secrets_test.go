//go:build integration

package integration

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/runnerauth"
	"aproximity.dev/flow/internal/server"
	"aproximity.dev/flow/internal/variables"
)

func TestScopedSecretsRequireCompatibleRunner(t *testing.T) {
	ctx := t.Context()
	queue, actor, project, _ := engineFixture(t, `version: 3
jobs:
  verify:
    image: alpine:3.22
    secrets: [REQUIRED, WEBHOOK_ONLY]
    steps:
      - secrets: [KEY_FILE]
        run: test -n "$REQUIRED"
`)
	store := &variables.Store{Pool: queue.Pool, Accounts: queue.Accounts, Key: bytes.Repeat([]byte{9}, 32)}
	queue.AttemptEnvironment = store.ForAttempt
	for _, name := range []string{"REQUIRED", "KEY_FILE", "WEBHOOK_ONLY", "UNUSED"} {
		if _, err := store.Create(ctx, actor, project, name, "synthetic-"+name, true, "test"); err != nil {
			t.Fatal(err)
		}
	}
	// The ciphertext format is identical for both delivery methods.
	if _, err := queue.Pool.Exec(ctx, "UPDATE variables SET delivery = 'file' WHERE project_id = $1 AND name = 'KEY_FILE'", project); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Pool.Exec(ctx, "UPDATE variables SET allowed_sources = ARRAY['webhook'] WHERE project_id = $1 AND name = 'WEBHOOK_ONLY'", project); err != nil {
		t.Fatal(err)
	}
	var org uuid.UUID
	if err := queue.Pool.QueryRow(ctx, "SELECT organization_id FROM projects WHERE id = $1", project).Scan(&org); err != nil {
		t.Fatal(err)
	}
	_, enrollment := mustRunner(t, queue, actor, org.String(), nil, true)
	session := uuid.New()
	token, _, err := queue.EnrollWithProof(ctx, enrollment, "test", engine.CurrentProtocolVersion, session, validRegistrationProof(t))
	if err != nil {
		t.Fatal(err)
	}
	run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{Trigger: "manual", Protected: true})
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := server.NewHandler(server.Options{Config: config.Config{Environment: config.EnvDevelopment, RunnerAllowHTTP: true},
		Logger: logger, Engine: &engine.Handler{Store: queue, Log: logger}})
	key := uuid.NewString()
	acquire := func(abi int) *httptest.ResponseRecorder {
		t.Helper()
		if err := queue.HeartbeatSession(runnerauth.WithSession(ctx, session), token, "test", engine.CurrentProtocolVersion, false, nil, &abi, nil); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/runner/v1/acquire", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set(engine.SecretCapabilityHeader, "1")
		req.Header.Set("Idempotency-Key", key)
		req.Header.Set(runnerauth.SessionHeader, session.String())
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	if rec := acquire(1); rec.Code != http.StatusNoContent {
		t.Fatalf("ABI 1 runner received a scoped assignment: HTTP %d", rec.Code)
	}
	rec := acquire(2)
	var grant engine.Grant
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &grant) != nil || grant.PipelineID != run.ID {
		t.Fatalf("ABI 2 runner did not receive the scoped assignment: HTTP %d", rec.Code)
	}
	if len(grant.Secrets) != 1 || grant.Secrets["REQUIRED"] != "synthetic-REQUIRED" ||
		len(grant.SecretFiles) != 1 || grant.SecretFiles["KEY_FILE"] != "synthetic-KEY_FILE" || grant.Env["REQUIRED"] != "" {
		t.Fatal("scoped assignment returned unexpected credentials")
	}
	if grant.SecretErrors["WEBHOOK_ONLY"] != "the secret is unavailable for this launch source" {
		t.Fatal("source policy denial was not reported")
	}
}
