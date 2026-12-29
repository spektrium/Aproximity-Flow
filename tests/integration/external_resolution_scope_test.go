//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/runnerauth"
	"aproximity.dev/flow/internal/server"
	"aproximity.dev/flow/internal/variables"
)

type recordingResolver struct {
	mu    sync.Mutex
	keys  []string
	block map[string]error
}

func (r *recordingResolver) ValidateBinding(context.Context, uuid.UUID, variables.ExternalBinding) error {
	return nil
}

func (r *recordingResolver) ResolveBinding(_ context.Context, _ uuid.UUID, binding variables.ExternalBinding) (string, error) {
	r.mu.Lock()
	r.keys = append(r.keys, binding.Key)
	err := r.block[binding.Key]
	r.mu.Unlock()
	if err != nil {
		return "", err
	}
	return "external-" + binding.Key + "-value", nil
}

func (r *recordingResolver) CheckDelivery(context.Context, uuid.UUID, string, string) error {
	return nil
}
func (r *recordingResolver) RememberMasks(uuid.UUID, []string) {}
func (r *recordingResolver) AttemptMasks(uuid.UUID) []string   { return nil }
func (r *recordingResolver) DeliveryMasks(context.Context, uuid.UUID) ([]string, error) {
	return nil, nil
}

func TestV3ResolvesOnlyRequestedExternalAlias(t *testing.T) {
	t.Run("one", func(t *testing.T) { checkV3Scope(t, true) })
	t.Run("empty", func(t *testing.T) { checkV3Scope(t, false) })
}
func checkV3Scope(t *testing.T, requested bool) {
	ctx := t.Context()
	secrets := ""
	if requested {
		secrets = "    secrets: [USED]\n"
	}
	queue, actor, project, _ := engineFixture(t, `version: 3
jobs:
  verify:
    image: alpine:3.22
`+secrets+`    steps:
      - run: "true"
`)
	recorder := &recordingResolver{block: map[string]error{"OTHER": variables.ErrUnavailable, "BROKEN": variables.ErrUnavailable}}
	store := &variables.Store{Pool: queue.Pool, Accounts: queue.Accounts, Key: bytesRepeat(), External: recorder}
	queue.AttemptEnvironment = store.ForAttempt
	var org uuid.UUID
	if err := queue.Pool.QueryRow(ctx, `SELECT organization_id FROM projects WHERE id = $1`, project).Scan(&org); err != nil {
		t.Fatal(err)
	}
	provider, mapping := uuid.New(), uuid.New()
	now := time.Now().UTC()
	if _, err := queue.Pool.Exec(ctx, `
		INSERT INTO secret_providers (id, organization_id, name, provider_type, description, enabled, public_config, credential_ciphertext, credential_key_id, config_revision, created_by, created_at, updated_at)
		VALUES ($1,$2,'lab','infisical','',true,'{}'::jsonb,'\x00','k',1,$3,$4,$4)`, provider, org, actor, now); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Pool.Exec(ctx, `
		INSERT INTO secret_provider_mappings (id, provider_id, project_id, external_project_id, allowed_environments, allowed_path_prefixes, created_at, updated_at)
		VALUES ($1,$2,$3,'proj',ARRAY['prod'],ARRAY['/infrastructure'],$4,$4)`, mapping, provider, project, now); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"USED", "OTHER", "BROKEN"} {
		if _, err := store.CreateExternal(ctx, actor, project, name, "", "env", nil, variables.ExternalBinding{
			ProviderID: provider, MappingID: mapping, Environment: "prod", Path: "/infrastructure", Key: name,
		}, "test"); err != nil {
			t.Fatal(name, err)
		}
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
	abi := 2
	if err := queue.HeartbeatSession(runnerauth.WithSession(ctx, session), token, "test", engine.CurrentProtocolVersion, false, nil, &abi, nil); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/runner/v1/acquire", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set(engine.SecretCapabilityHeader, "1")
	req.Header.Set("Idempotency-Key", uuid.NewString())
	req.Header.Set(runnerauth.SessionHeader, session.String())
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	var grant engine.Grant
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &grant) != nil || grant.PipelineID != run.ID {
		t.Fatalf("acquire %d %s", rec.Code, rec.Body.String())
	}
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	if !requested {
		if len(grant.Secrets) != 0 || len(recorder.keys) != 0 {
			t.Fatal("empty scope resolved aliases")
		}
		return
	}
	if grant.Secrets["USED"] != "external-USED-value" || grant.Secrets["OTHER"] != "" || grant.Secrets["BROKEN"] != "" {
		t.Fatal("wrong alias scope")
	}
	if len(recorder.keys) != 1 || recorder.keys[0] != "USED" {
		t.Fatalf("provider calls %#v", recorder.keys)
	}
}

func bytesRepeat() []byte {
	return []byte{9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9}
}
