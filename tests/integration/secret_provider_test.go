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
	"testing"
	"time"

	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/platform/health"
	"aproximity.dev/flow/internal/secretbridge"
	"aproximity.dev/flow/internal/secretprovider"
	"aproximity.dev/flow/internal/server"
	"aproximity.dev/flow/internal/variables"
)

func TestExternalSecretProviderLifecycle(t *testing.T) {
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
	var version int64
	if err := pool.QueryRow(ctx, `SELECT max(version_id) FROM goose_db_version`).Scan(&version); err != nil || version != db.RequiredSchema {
		t.Fatalf("schema %d %v", version, err)
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v1/auth/universal-auth/login":
			_ = json.NewEncoder(w).Encode(map[string]any{"accessToken": "issued-token", "expiresIn": 3600, "accessTokenMaxTTL": 3600, "tokenType": "Bearer"})
		case r.URL.Path == "/api/v1/identities/details":
			if r.Header.Get("Authorization") != "Bearer issued-token" {
				http.Error(w, "no", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"identity": map[string]any{"id": "machine"}})
		case strings.HasPrefix(r.URL.Path, "/api/v4/secrets/"):
			_ = json.NewEncoder(w).Encode(map[string]any{"secret": map[string]any{"secretKey": "DEPLOY_PRIVATE_KEY", "secretValue": "external-secret-value", "version": 1}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(upstream.Close)
	key := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32}
	accounts, err := identity.NewService(pool, "local-bootstrap-token-1", time.Hour, 2*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	providers := &secretprovider.Store{Pool: pool, Accounts: accounts, Key: key, Metrics: &secretprovider.Metrics{}}
	projectVariables := &variables.Store{Pool: pool, Accounts: accounts, Key: key, External: secretbridge.Resolver{Store: providers}}
	handler := server.NewHandler(server.Options{
		Config:    config.Config{Environment: config.EnvDevelopment, ReadyTimeout: time.Second},
		Logger:    log,
		Store:     health.NewPGStore(pool),
		Identity:  &identity.Handler{Service: accounts, Log: log},
		Variables: &variables.Handler{Store: projectVariables, Log: log},
		Providers: &secretprovider.Handler{Store: providers, Log: log},
	})
	csrf, csrfCookie := csrfToken(t, handler)
	session := bootstrapAdmin(t, handler, csrf, csrfCookie)
	cookies := []http.Cookie{session, csrfCookie}
	org := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations", map[string]string{"name": "Lab"}, cookies, csrf))
	project := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/projects", map[string]string{"name": "infra"}, cookies, csrf))
	policy := call(t, handler, http.MethodPut, "/api/v1/admin/secret-provider-network-policy", map[string]any{
		"allow_private": false, "allow_http": true, "allow_loopback": true, "allowed_hosts": []string{},
	}, cookies, csrf)
	if policy.Code != http.StatusOK {
		t.Fatalf("policy %d %s", policy.Code, policy.Body.String())
	}
	created := call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/secret-providers", map[string]any{
		"name": "Homelab Infisical", "provider_type": "infisical", "client_secret": "client-secret-value",
		"public_config": map[string]string{"deployment": "self_hosted", "base_url": upstream.URL, "auth_method": "universal_auth", "client_id": "client"},
	}, cookies, csrf)
	if created.Code != http.StatusCreated || strings.Contains(created.Body.String(), "client-secret-value") {
		t.Fatalf("create %d %s", created.Code, created.Body.String())
	}
	var provider struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &provider); err != nil {
		t.Fatal(err)
	}
	tested := call(t, handler, http.MethodPost, "/api/v1/secret-providers/"+provider.ID+"/test", map[string]any{}, cookies, csrf)
	if tested.Code != http.StatusOK || strings.Contains(tested.Body.String(), "issued-token") {
		t.Fatalf("test %d %s", tested.Code, tested.Body.String())
	}
	mapped := call(t, handler, http.MethodPut, "/api/v1/secret-providers/"+provider.ID+"/mappings", map[string]any{
		"project_id": project, "external_project_id": "proj", "allowed_environments": []string{"prod"}, "allowed_path_prefixes": []string{"/infrastructure"},
	}, cookies, csrf)
	if mapped.Code != http.StatusOK {
		t.Fatalf("mapping %d %s", mapped.Code, mapped.Body.String())
	}
	var mapping struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(mapped.Body.Bytes(), &mapping); err != nil {
		t.Fatal(err)
	}
	binding := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/variables", map[string]any{
		"name": "SSH_PRIVATE_KEY", "kind": "secret", "source": "external", "delivery": "file",
		"provider_id": provider.ID, "mapping_id": mapping.ID, "external_environment": "prod",
		"external_path": "/infrastructure/ssh", "external_key": "DEPLOY_PRIVATE_KEY",
	}, cookies, csrf)
	if binding.Code != http.StatusCreated || strings.Contains(binding.Body.String(), "external-secret-value") {
		t.Fatalf("binding %d %s", binding.Code, binding.Body.String())
	}
	traversal := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/variables", map[string]any{
		"name": "ESCAPED", "kind": "secret", "source": "external", "delivery": "env",
		"provider_id": provider.ID, "mapping_id": mapping.ID, "external_environment": "prod",
		"external_path": "/infrastructure/../other", "external_key": "DEPLOY_PRIVATE_KEY",
	}, cookies, csrf)
	if traversal.Code == http.StatusCreated {
		t.Fatal("path traversal accepted")
	}
	var stored string
	if err := pool.QueryRow(ctx, `SELECT coalesce(value, '') FROM variables WHERE name = 'SSH_PRIVATE_KEY'`).Scan(&stored); err != nil || stored != "" {
		t.Fatalf("stored value %q %v", stored, err)
	}
}

func TestStageRotationRefusesStoredSecretOnNewOrigin(t *testing.T) {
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
	var leaked atomicSeen
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/universal-auth/login":
			_ = json.NewEncoder(w).Encode(map[string]any{"accessToken": "issued-token", "expiresIn": 3600, "accessTokenMaxTTL": 3600, "tokenType": "Bearer"})
		case "/api/v1/identities/details":
			_ = json.NewEncoder(w).Encode(map[string]any{"identity": map[string]any{"id": "machine"}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(origin.Close)
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/auth/universal-auth/login" {
			var body struct {
				ClientSecret string `json:"clientSecret"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.ClientSecret == "client-secret-value" {
				leaked.hit()
			}
		}
		http.Error(w, "no", http.StatusUnauthorized)
	}))
	t.Cleanup(other.Close)
	key := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32}
	accounts, err := identity.NewService(pool, "local-bootstrap-token-1", time.Hour, 2*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	providers := &secretprovider.Store{Pool: pool, Accounts: accounts, Key: key, Metrics: &secretprovider.Metrics{}}
	handler := server.NewHandler(server.Options{
		Config: config.Config{Environment: config.EnvDevelopment, ReadyTimeout: time.Second},
		Logger: log, Store: health.NewPGStore(pool),
		Identity:  &identity.Handler{Service: accounts, Log: log},
		Providers: &secretprovider.Handler{Store: providers, Log: log},
	})
	csrf, csrfCookie := csrfToken(t, handler)
	session := bootstrapAdmin(t, handler, csrf, csrfCookie)
	cookies := []http.Cookie{session, csrfCookie}
	org := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations", map[string]string{"name": "Lab"}, cookies, csrf))
	policy := call(t, handler, http.MethodPut, "/api/v1/admin/secret-provider-network-policy", map[string]any{
		"allow_private": false, "allow_http": true, "allow_loopback": true, "allowed_hosts": []string{},
	}, cookies, csrf)
	if policy.Code != http.StatusOK {
		t.Fatalf("policy %d %s", policy.Code, policy.Body.String())
	}
	created := call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/secret-providers", map[string]any{
		"name": "Homelab Infisical", "provider_type": "infisical", "client_secret": "client-secret-value",
		"public_config": map[string]string{"deployment": "self_hosted", "base_url": origin.URL, "auth_method": "universal_auth", "client_id": "client"},
	}, cookies, csrf)
	if created.Code != http.StatusCreated {
		t.Fatalf("create %d %s", created.Code, created.Body.String())
	}
	var provider struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &provider); err != nil {
		t.Fatal(err)
	}
	rotated := call(t, handler, http.MethodPost, "/api/v1/secret-providers/"+provider.ID+"/rotate", map[string]any{
		"public_config": map[string]string{"deployment": "self_hosted", "base_url": other.URL, "auth_method": "universal_auth", "client_id": "client"},
	}, cookies, csrf)
	if rotated.Code == http.StatusOK {
		t.Fatalf("rotation reused the stored secret for a new origin: %s", rotated.Body.String())
	}
	activated := call(t, handler, http.MethodPost, "/api/v1/secret-providers/"+provider.ID+"/rotate/activate", map[string]any{}, cookies, csrf)
	if activated.Code == http.StatusOK {
		t.Fatal("activation contacted a new origin with the stored secret")
	}
	if leaked.seen() {
		t.Fatal("stored client secret was sent to the new origin")
	}
}

type atomicSeen struct {
	mu sync.Mutex
	ok bool
}

func (a *atomicSeen) hit() {
	a.mu.Lock()
	a.ok = true
	a.mu.Unlock()
}

func (a *atomicSeen) seen() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ok
}
