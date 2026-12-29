//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/health"
	"aproximity.dev/flow/internal/runnerauth"
	"aproximity.dev/flow/internal/secretbridge"
	"aproximity.dev/flow/internal/secretprovider"
	"aproximity.dev/flow/internal/server"
	"aproximity.dev/flow/internal/variables"
)

const barrierSecret = "barrier-canary-value-91c2"

type barrierLab struct {
	queue     *engine.Store
	actor     uuid.UUID
	project   uuid.UUID
	org       uuid.UUID
	provider  uuid.UUID
	mapping   uuid.UUID
	providers *secretprovider.Store
	variables *variables.Store
	handler   http.Handler
	token     string
	session   uuid.UUID
	run       engine.Run
	entered   chan struct{}
	release   chan struct{}
	value     atomic.Value
	fetches   atomic.Int32
}

func newBarrierLab(t *testing.T) *barrierLab {
	t.Helper()
	ctx := t.Context()
	queue, actor, project, _ := engineFixture(t, `version: 3
jobs:
  verify:
    image: alpine:3.22
    secrets: [USED]
    steps:
      - run: "true"
`)
	lab := &barrierLab{
		queue:   queue,
		actor:   actor,
		project: project,
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	lab.value.Store(barrierSecret)
	var once sync.Once
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v1/auth/universal-auth/login":
			_ = json.NewEncoder(w).Encode(map[string]any{"accessToken": "issued-token", "expiresIn": 3600, "accessTokenMaxTTL": 3600, "tokenType": "Bearer"})
		case r.URL.Path == "/api/v1/identities/details":
			_ = json.NewEncoder(w).Encode(map[string]any{"identity": map[string]any{"id": "machine"}})
		case strings.HasPrefix(r.URL.Path, "/api/v4/secrets/"):
			lab.fetches.Add(1)
			once.Do(func() { close(lab.entered) })
			select {
			case <-lab.release:
			case <-r.Context().Done():
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"secret": map[string]any{"secretKey": "USED", "secretValue": lab.value.Load().(string), "version": 1}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(upstream.Close)
	key := bytesRepeat()
	lab.providers = &secretprovider.Store{Pool: queue.Pool, Accounts: queue.Accounts, Key: key, Metrics: &secretprovider.Metrics{}}
	lab.variables = &variables.Store{Pool: queue.Pool, Accounts: queue.Accounts, Key: key, External: secretbridge.Resolver{Store: lab.providers}}
	queue.AttemptEnvironment = lab.variables.ForAttempt
	if err := queue.Pool.QueryRow(ctx, `SELECT organization_id FROM projects WHERE id = $1`, project).Scan(&lab.org); err != nil {
		t.Fatal(err)
	}
	if _, err := lab.providers.SetPolicy(ctx, actor, secretprovider.NetworkPolicy{AllowHTTP: true, AllowLoopback: true}, "test"); err != nil {
		t.Fatal(err)
	}
	created, err := lab.providers.Create(ctx, actor, lab.org, "lab", "", "infisical", secretprovider.PublicConfig{
		Deployment: "self_hosted", BaseURL: upstream.URL, AuthMethod: "universal_auth", ClientID: "client",
	}, secretprovider.Credentials{ClientSecret: "client-secret-value"}, "test")
	if err != nil {
		t.Fatal(err)
	}
	lab.provider = created.ID
	mapping, err := lab.providers.PutMapping(ctx, actor, created.ID, project, "proj", []string{"prod"}, []string{"/"}, "test")
	if err != nil {
		t.Fatal(err)
	}
	lab.mapping = mapping.ID
	if _, err := lab.variables.CreateExternal(ctx, actor, project, "USED", "", "env", nil, variables.ExternalBinding{
		ProviderID: created.ID, MappingID: mapping.ID, Environment: "prod", Path: "/", Key: "USED",
	}, "test"); err != nil {
		t.Fatal(err)
	}
	_, enrollment := mustRunner(t, queue, actor, lab.org.String(), nil, true)
	lab.session = uuid.New()
	token, _, err := queue.EnrollWithProof(ctx, enrollment, "test", engine.CurrentProtocolVersion, lab.session, validRegistrationProof(t))
	if err != nil {
		t.Fatal(err)
	}
	lab.token = token
	run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{Trigger: "manual", Protected: true})
	if err != nil {
		t.Fatal(err)
	}
	lab.run = run
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	t.Cleanup(func() {
		select {
		case <-lab.release:
		default:
			close(lab.release)
		}
	})
	lab.handler = server.NewHandler(server.Options{
		Config: config.Config{Environment: config.EnvDevelopment, RunnerAllowHTTP: true},
		Logger: logger, Store: health.NewPGStore(queue.Pool),
		Identity:  &identity.Handler{Service: queue.Accounts, Log: logger},
		Engine:    &engine.Handler{Store: queue, Log: logger},
		Variables: &variables.Handler{Store: lab.variables, Log: logger},
		Providers: &secretprovider.Handler{Store: lab.providers, Log: logger},
	})
	abi := 2
	if err := queue.HeartbeatSession(runnerauth.WithSession(ctx, lab.session), token, "test", engine.CurrentProtocolVersion, false, nil, &abi, nil); err != nil {
		t.Fatal(err)
	}
	return lab
}

func (lab *barrierLab) acquire(resume bool, key string) *httptest.ResponseRecorder {
	path := "/runner/v1/acquire"
	if resume {
		path += "?resume=true"
	}
	req := httptest.NewRequest(http.MethodPost, path, nil)
	req.Header.Set("Authorization", "Bearer "+lab.token)
	req.Header.Set(engine.SecretCapabilityHeader, "1")
	req.Header.Set("Idempotency-Key", key)
	req.Header.Set(runnerauth.SessionHeader, lab.session.String())
	rec := httptest.NewRecorder()
	lab.handler.ServeHTTP(rec, req)
	return rec
}

func assertNoSecret(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if strings.Contains(rec.Body.String(), barrierSecret) {
		t.Fatalf("secret delivered: HTTP %d %s", rec.Code, rec.Body.String())
	}
	if rec.Code == http.StatusOK {
		t.Fatalf("stale acquire succeeded: %s", rec.Body.String())
	}
}

func TestExternalSecretBarrierCancel(t *testing.T) {
	lab := newBarrierLab(t)
	done := make(chan *httptest.ResponseRecorder, 1)
	key := uuid.NewString()
	go func() { done <- lab.acquire(false, key) }()
	select {
	case <-lab.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("provider fetch did not start")
	}
	if err := lab.queue.Cancel(t.Context(), lab.actor, lab.run.ID, "test"); err != nil {
		t.Fatal(err)
	}
	close(lab.release)
	assertNoSecret(t, <-done)
}

func TestExternalSecretBarrierLeaseExpiry(t *testing.T) {
	lab := newBarrierLab(t)
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- lab.acquire(false, uuid.NewString()) }()
	select {
	case <-lab.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("provider fetch did not start")
	}
	if _, err := lab.queue.Pool.Exec(t.Context(), `UPDATE leases SET expires_at = now() - interval '1 second' WHERE released_at IS NULL`); err != nil {
		t.Fatal(err)
	}
	close(lab.release)
	assertNoSecret(t, <-done)
}

func TestExternalSecretBarrierRunnerRevoke(t *testing.T) {
	lab := newBarrierLab(t)
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- lab.acquire(false, uuid.NewString()) }()
	select {
	case <-lab.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("provider fetch did not start")
	}
	var runnerID uuid.UUID
	if err := lab.queue.Pool.QueryRow(t.Context(), `SELECT runner_id FROM leases WHERE released_at IS NULL`).Scan(&runnerID); err != nil {
		t.Fatal(err)
	}
	if err := lab.queue.Revoke(t.Context(), lab.actor, runnerID, "test"); err != nil {
		t.Fatal(err)
	}
	close(lab.release)
	assertNoSecret(t, <-done)
}

func TestExternalSecretBarrierMappingChange(t *testing.T) {
	lab := newBarrierLab(t)
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- lab.acquire(false, uuid.NewString()) }()
	select {
	case <-lab.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("provider fetch did not start")
	}
	if _, err := lab.providers.PutMapping(t.Context(), lab.actor, lab.provider, lab.project, "proj", []string{"prod"}, []string{"/other"}, "test"); err != nil {
		t.Fatal(err)
	}
	close(lab.release)
	assertNoSecret(t, <-done)
}

func TestExternalSecretBarrierProviderDisable(t *testing.T) {
	lab := newBarrierLab(t)
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- lab.acquire(false, uuid.NewString()) }()
	select {
	case <-lab.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("provider fetch did not start")
	}
	if _, err := lab.providers.SetEnabled(t.Context(), lab.actor, lab.provider, false, "test"); err != nil {
		t.Fatal(err)
	}
	close(lab.release)
	assertNoSecret(t, <-done)
}

func TestExternalSecretBarrierPolicyRevision(t *testing.T) {
	lab := newBarrierLab(t)
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- lab.acquire(false, uuid.NewString()) }()
	select {
	case <-lab.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("provider fetch did not start")
	}
	if _, err := lab.providers.SetPolicy(t.Context(), lab.actor, secretprovider.NetworkPolicy{AllowHTTP: true, AllowLoopback: true, AllowPrivate: true}, "test"); err != nil {
		t.Fatal(err)
	}
	close(lab.release)
	assertNoSecret(t, <-done)
}

func TestExternalSecretBarrierPermissionLoss(t *testing.T) {
	lab := newBarrierLab(t)
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- lab.acquire(false, uuid.NewString()) }()
	select {
	case <-lab.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("provider fetch did not start")
	}
	if _, err := lab.providers.PutMapping(t.Context(), lab.actor, lab.provider, lab.project, "proj", []string{"staging"}, []string{"/"}, "test"); err != nil {
		t.Fatal(err)
	}
	close(lab.release)
	assertNoSecret(t, <-done)
}

func TestExternalSecretBarrierBindingChange(t *testing.T) {
	lab := newBarrierLab(t)
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- lab.acquire(false, uuid.NewString()) }()
	select {
	case <-lab.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("provider fetch did not start")
	}
	if _, err := lab.queue.Pool.Exec(t.Context(), `UPDATE variables SET external_key = 'OTHER' WHERE project_id = $1 AND name = 'USED'`, lab.project); err != nil {
		t.Fatal(err)
	}
	close(lab.release)
	assertNoSecret(t, <-done)
}

func TestExternalSecretReplayRejectsRotatedValue(t *testing.T) {
	lab := newBarrierLab(t)
	close(lab.release)
	key := uuid.NewString()
	first := lab.acquire(false, key)
	var grant engine.Grant
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &grant) != nil || grant.Secrets["USED"] != barrierSecret {
		t.Fatalf("first acquire %d %s", first.Code, first.Body.String())
	}
	lab.value.Store("rotated-canary-value-44aa")
	replay := lab.acquire(true, key)
	if strings.Contains(replay.Body.String(), "rotated-canary-value-44aa") || strings.Contains(replay.Body.String(), barrierSecret) && replay.Code == http.StatusOK {
		t.Fatalf("replay returned a secret after rotation: %d %s", replay.Code, replay.Body.String())
	}
	if replay.Code == http.StatusOK {
		t.Fatalf("replay succeeded after the Infisical value changed: %s", replay.Body.String())
	}
}

func TestExternalSecretRedactFailsClosedAfterMaskLoss(t *testing.T) {
	lab := newBarrierLab(t)
	close(lab.release)
	rec := lab.acquire(false, uuid.NewString())
	var grant engine.Grant
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &grant) != nil {
		t.Fatalf("acquire %d %s", rec.Code, rec.Body.String())
	}
	redacted, err := lab.variables.Redact(t.Context(), grant.AttemptID, []byte("log "+barrierSecret))
	if err != nil || strings.Contains(string(redacted), barrierSecret) {
		t.Fatalf("live redact %v %q", err, redacted)
	}
	lab.providers.ForgetAttempt(grant.AttemptID)
	if _, err := lab.variables.Redact(t.Context(), grant.AttemptID, []byte("log "+barrierSecret)); err == nil {
		t.Fatal("redact stored a chunk after the in-memory masks were lost")
	}
	stored, err := lab.variables.RedactStored(t.Context(), grant.AttemptID, redacted)
	if err != nil || strings.Contains(string(stored), barrierSecret) {
		t.Fatalf("stored redact after mask loss %v %q", err, stored)
	}
}

func TestExternalSecretPartialDeliveryKeepsNoGrant(t *testing.T) {
	ctx := t.Context()
	queue, actor, project, _ := engineFixture(t, `version: 3
jobs:
  verify:
    image: alpine:3.22
    secrets: [USED, ZFAIL]
    steps:
      - run: "true"
`)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v1/auth/universal-auth/login":
			_ = json.NewEncoder(w).Encode(map[string]any{"accessToken": "issued-token", "expiresIn": 3600, "accessTokenMaxTTL": 3600, "tokenType": "Bearer"})
		case r.URL.Path == "/api/v1/identities/details":
			_ = json.NewEncoder(w).Encode(map[string]any{"identity": map[string]any{"id": "machine"}})
		case r.URL.Path == "/api/v4/secrets/USED":
			_ = json.NewEncoder(w).Encode(map[string]any{"secret": map[string]any{"secretKey": "USED", "secretValue": barrierSecret, "version": 1}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(upstream.Close)
	key := bytesRepeat()
	providers := &secretprovider.Store{Pool: queue.Pool, Accounts: queue.Accounts, Key: key, Metrics: &secretprovider.Metrics{}}
	store := &variables.Store{Pool: queue.Pool, Accounts: queue.Accounts, Key: key, External: secretbridge.Resolver{Store: providers}}
	queue.AttemptEnvironment = store.ForAttempt
	var org uuid.UUID
	if err := queue.Pool.QueryRow(ctx, `SELECT organization_id FROM projects WHERE id = $1`, project).Scan(&org); err != nil {
		t.Fatal(err)
	}
	if _, err := providers.SetPolicy(ctx, actor, secretprovider.NetworkPolicy{AllowHTTP: true, AllowLoopback: true}, "test"); err != nil {
		t.Fatal(err)
	}
	created, err := providers.Create(ctx, actor, org, "lab", "", "infisical", secretprovider.PublicConfig{
		Deployment: "self_hosted", BaseURL: upstream.URL, AuthMethod: "universal_auth", ClientID: "client",
	}, secretprovider.Credentials{ClientSecret: "client-secret-value"}, "test")
	if err != nil {
		t.Fatal(err)
	}
	mapping, err := providers.PutMapping(ctx, actor, created.ID, project, "proj", []string{"prod"}, []string{"/"}, "test")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"USED", "ZFAIL"} {
		if _, err := store.CreateExternal(ctx, actor, project, name, "", "env", nil, variables.ExternalBinding{
			ProviderID: created.ID, MappingID: mapping.ID, Environment: "prod", Path: "/", Key: name,
		}, "test"); err != nil {
			t.Fatal(err)
		}
	}
	_, enrollment := mustRunner(t, queue, actor, org.String(), nil, true)
	session := uuid.New()
	token, _, err := queue.EnrollWithProof(ctx, enrollment, "test", engine.CurrentProtocolVersion, session, validRegistrationProof(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{Trigger: "manual", Protected: true}); err != nil {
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
	if rec.Code == http.StatusOK || strings.Contains(rec.Body.String(), barrierSecret) {
		t.Fatalf("partial delivery returned a grant: %d %s", rec.Code, rec.Body.String())
	}
	var deliveries int
	if err := queue.Pool.QueryRow(ctx, `SELECT count(*) FROM secret_attempt_deliveries`).Scan(&deliveries); err != nil {
		t.Fatal(err)
	}
	if deliveries == 0 {
		t.Fatal("the first secret was never fetched, so the partial path was not exercised")
	}
	var attempt uuid.UUID
	if err := queue.Pool.QueryRow(ctx, `SELECT attempt_id FROM secret_attempt_deliveries LIMIT 1`).Scan(&attempt); err != nil {
		t.Fatal(err)
	}
	providers.ForgetAttempt(attempt)
	if _, err := store.Redact(ctx, attempt, []byte("log "+barrierSecret)); err == nil {
		t.Fatal("partial delivery left logs redactable only by missing masks")
	}
}

func TestConcurrentRotationKeepsOneCredential(t *testing.T) {
	lab := newBarrierLab(t)
	close(lab.release)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, secret := range []string{"rotated-secret-a", "rotated-secret-b"} {
		wg.Add(1)
		go func(secret string) {
			defer wg.Done()
			_, err := lab.providers.StageRotation(context.Background(), lab.actor, lab.provider, nil, secretprovider.Credentials{ClientSecret: secret}, "test")
			errs <- err
		}(secret)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	activated := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := lab.providers.ActivateRotation(context.Background(), lab.actor, lab.provider, "test")
			activated <- err
		}()
	}
	var wins int
	for range 2 {
		if err := <-activated; err == nil {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("activate winners %d", wins)
	}
	if _, err := lab.providers.TestConnection(t.Context(), lab.actor, lab.provider, false, "test"); err != nil {
		t.Fatal(err)
	}
}

func TestExternalSecretBarrierProjectChange(t *testing.T) {
	lab := newBarrierLab(t)
	done := make(chan error, 1)
	go func() {
		_, err := lab.providers.ResolveBinding(t.Context(), lab.project, secretprovider.Binding{ProviderID: lab.provider, MappingID: lab.mapping, Environment: "prod", Path: "/", Key: "USED"})
		done <- err
	}()
	select {
	case <-lab.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("no provider fetch")
	}
	if _, err := lab.queue.Pool.Exec(t.Context(), `UPDATE secret_provider_mappings SET external_project_id='changed' WHERE id=$1`, lab.mapping); err != nil {
		t.Fatal(err)
	}
	close(lab.release)
	if <-done == nil {
		t.Fatal("accepted result after mapping target changed")
	}
}
