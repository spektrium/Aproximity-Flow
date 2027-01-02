//go:build integration

package integration

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/git"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/platform/health"
	"aproximity.dev/flow/internal/server"
)

func TestGitConnectionsIsolateNamesAndStartOnce(t *testing.T) {
	var statuses, catalogs, hooks atomic.Int32
	var hidden, denyHooks atomic.Bool
	provider := func(token string) *httptest.Server {
		var server *httptest.Server
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "token "+token {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.URL.Path == "/api/v1/version":
				_, _ = w.Write([]byte(`{"version":"test"}`))
			case r.URL.Path == "/api/v1/user":
				_, _ = w.Write([]byte(`{"login":"ada"}`))
			case r.URL.Path == "/api/v1/repos/ada/flow":
				_, _ = w.Write([]byte(`{"id":1,"clone_url":"` + server.URL + `/ada/flow.git"}`))
			case r.URL.Path == "/api/v1/user/repos":
				catalogs.Add(1)
				if hidden.Load() {
					_, _ = w.Write([]byte("[]"))
					return
				}

				_, _ = w.Write([]byte(`[{"id":1,"name":"flow","owner":{"login":"ada"},"clone_url":"` + server.URL + `/ada/flow.git","default_branch":"main","permissions":{"admin":true}}]`))
			case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/hooks"):
				if denyHooks.Load() {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				hooks.Add(1)
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"id":9}`))
			case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/statuses/"):
				statuses.Add(1)
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		return server
	}
	gitea := provider("gitea-token")
	defer gitea.Close()
	forgejo := provider("forgejo-token")
	defer forgejo.Close()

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
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	connections := &git.Store{ManagedOnly: true, Pool: pool, Accounts: accounts, Engine: queue, Key: key, Allow: []string{"127.0.0.1"}, PublicURL: "http://127.0.0.1:8080"}
	queue.Changed = connections.Publish
	handler := server.NewHandler(server.Options{
		Config:   config.Config{Environment: config.EnvDevelopment, ReadyTimeout: time.Second},
		Logger:   log,
		Store:    health.NewPGStore(pool),
		Identity: &identity.Handler{Service: accounts, Log: log},
		Compiler: &compiler.Handler{Store: &compiler.Store{Pool: pool, Accounts: accounts}, Log: log},
		Engine:   &engine.Handler{Store: queue, Log: log},
		Git:      &git.Handler{Store: connections, Log: log},
	})
	csrf, csrfCookie := csrfToken(t, handler)
	session := bootstrapAdmin(t, handler, csrf, csrfCookie)
	cookies := []http.Cookie{session, csrfCookie}
	org := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations", map[string]string{"name": "Platform"}, cookies, csrf))
	first := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/projects", map[string]string{"name": "one"}, cookies, csrf))
	second := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/projects", map[string]string{"name": "two"}, cookies, csrf))
	source := "version: 1\nstages: [build]\ndefaults:\n  image: alpine:3.22\njobs:\n  compile:\n    stage: build\n    steps: [{run: echo hi}]\n"
	for _, project := range []string{first, second} {
		if saved := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipeline", map[string]string{"source": source}, cookies, csrf); saved.Code != http.StatusCreated {
			t.Fatalf("snapshot %d %s", saved.Code, saved.Body.String())
		}
	}
	created := call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/integrations", map[string]string{
		"provider": "gitea", "name": "origin", "base_url": gitea.URL, "token": "gitea-token",
	}, cookies, csrf)
	if created.Code != http.StatusCreated || strings.Contains(created.Body.String(), "gitea-token") {
		t.Fatalf("create %d %s", created.Code, created.Body.String())
	}
	var giteaConn struct {
		ID            string `json:"id"`
		WebhookSecret string `json:"webhook_secret"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &giteaConn); err != nil || giteaConn.WebhookSecret == "" {
		t.Fatal(created.Body.String(), err)
	}
	other := call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/integrations", map[string]string{
		"provider": "forgejo", "name": "origin", "base_url": forgejo.URL, "token": "forgejo-token",
	}, cookies, csrf)
	if other.Code != http.StatusCreated || strings.Contains(other.Body.String(), "forgejo-token") {
		t.Fatalf("second connection %d %s", other.Code, other.Body.String())
	}
	var forgeConn struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(other.Body.Bytes(), &forgeConn); err != nil {
		t.Fatal(err)
	}
	if imported := call(t, handler, http.MethodPost, "/api/v1/integrations/"+giteaConn.ID+"/import", map[string]string{"external_id": "1", "project_id": first}, cookies, csrf); imported.Code != http.StatusNoContent {
		t.Fatalf("import %d %s", imported.Code, imported.Body.String())
	}
	if imported := call(t, handler, http.MethodPost, "/api/v1/integrations/"+forgeConn.ID+"/import", map[string]string{"external_id": "1", "project_id": second}, cookies, csrf); imported.Code != http.StatusNoContent {
		t.Fatalf("second import %d %s", imported.Code, imported.Body.String())
	}
	if imported := call(t, handler, http.MethodPost, "/api/v1/integrations/"+giteaConn.ID+"/import", map[string]string{"external_id": "1", "project_id": first}, cookies, csrf); imported.Code != http.StatusNoContent {
		t.Fatalf("repeat import %d %s", imported.Code, imported.Body.String())
	}
	if hooks.Load() != 2 {
		t.Errorf("duplicate hook after repeat import")
	}
	catalogs.Store(0)
	batch := call(t, handler, http.MethodPost, "/api/v1/integrations/"+giteaConn.ID+"/import", map[string]any{"items": []map[string]string{{"external_id": "1", "project_id": second}, {"external_id": "2", "project_id": first}}}, cookies, csrf)
	if catalogs.Load() != 1 || batch.Code != 200 || !strings.Contains(batch.Body.String(), `"code":"conflict"`) || !strings.Contains(batch.Body.String(), `"code":"not_found"`) {
		t.Errorf("batch calls %d, status %d, missing safe reason", catalogs.Load(), batch.Code)
	}
	var names int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM repositories WHERE integration_id = $1`, giteaConn.ID).Scan(&names); err != nil || names != 1 {
		t.Fatalf("repeat rows %d %v", names, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM repositories WHERE name = 'flow'`).Scan(&names); err != nil || names != 2 {
		t.Fatalf("names %d %v", names, err)
	}
	body := []byte(`{"after":"0123456789abcdef0123456789abcdef01234567","ref":"refs/heads/release","sender":{"login":"maintainer"},"repository":{"id":1}}`)
	firstHook := postHook(t, handler, giteaConn.ID, giteaConn.WebhookSecret, "delivery-1", body)
	if firstHook.Code != http.StatusAccepted {
		t.Fatalf("hook %d %s", firstHook.Code, firstHook.Body.String())
	}
	again := postHook(t, handler, giteaConn.ID, giteaConn.WebhookSecret, "delivery-1", body)
	if again.Code != http.StatusOK || !strings.Contains(again.Body.String(), "duplicate") {
		t.Fatalf("replay %d %s", again.Code, again.Body.String())
	}
	var runs int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_runs WHERE project_id = $1`, first).Scan(&runs); err != nil || runs != 1 {
		t.Fatalf("runs %d %v", runs, err)
	}
	var runID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM pipeline_runs WHERE project_id = $1`, first).Scan(&runID); err != nil {
		t.Fatal(err)
	}
	details := call(t, handler, http.MethodGet, "/api/v1/pipelines/"+runID, nil, cookies)
	var run engine.Run
	if err := json.Unmarshal(details.Body.Bytes(), &run); err != nil || details.Code != http.StatusOK ||
		run.SHA != "0123456789abcdef0123456789abcdef01234567" || run.Ref != "refs/heads/release" ||
		run.Initiator != "maintainer" || run.Trigger != "webhook" {
		t.Fatalf("push metadata %d %+v %v", details.Code, run, err)
	}
	if statuses.Load() != 1 {
		t.Fatalf("statuses %d", statuses.Load())
	}
	version2 := "version: 2\non:\n  push:\n    branches: [release]\njobs:\n  build:\n    image: alpine:3.22\n    run: echo v2\n"
	if saved := call(t, handler, http.MethodPost, "/api/v1/projects/"+first+"/pipeline", map[string]string{"source": version2}, cookies, csrf); saved.Code != http.StatusCreated {
		t.Fatalf("version 2 snapshot %d %s", saved.Code, saved.Body.String())
	}
	replayBody := []byte(`{"after":"0123456789abcdef0123456789abcdef01234567","ref":"refs/heads/release","sender":{"login":"maintainer"},"repository":{"id":1}}`)
	if hooked := postHook(t, handler, giteaConn.ID, giteaConn.WebhookSecret, "delivery-v2", replayBody); hooked.Code != http.StatusAccepted {
		t.Fatalf("version 2 hook %d %s", hooked.Code, hooked.Body.String())
	}
	if hooked := postHook(t, handler, giteaConn.ID, giteaConn.WebhookSecret, "delivery-v2", replayBody); hooked.Code != http.StatusOK || !strings.Contains(hooked.Body.String(), "duplicate") {
		t.Fatalf("version 2 replay %d %s", hooked.Code, hooked.Body.String())
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_runs WHERE project_id = $1`, first).Scan(&runs); err != nil || runs != 2 {
		t.Fatalf("version 2 runs %d %v", runs, err)
	}
	req := httptest.NewRequest(http.MethodPost, "/hooks/"+giteaConn.ID, bytes.NewReader(body))
	req.Header.Set("X-Gitea-Event", "push")
	req.Header.Set("X-Gitea-Delivery", "delivery-3")
	req.Header.Set("X-Gitea-Signature", "00")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("signature %d %s", res.Code, res.Body.String())
	}
	before := statuses.Load()
	if _, err := pool.Exec(ctx, `UPDATE repositories SET external_id='other', private=true WHERE project_id=$1`, first); err != nil {
		t.Fatal(err)
	}
	connections.Publish(ctx, run.ID)
	if statuses.Load() != before {
		t.Error("late publication crossed source")
	}
	if _, secret, err := connections.CheckoutMaterial(ctx, run.ID); err == nil || secret != "" {
		t.Error("checkout crossed source")
	}
	hidden.Store(true)
	syncPath := "/api/v1/integrations/" + giteaConn.ID + "/sync"
	if got := call(t, handler, http.MethodPost, syncPath, nil, cookies, csrf); got.Code < 400 {
		t.Error("missing repo reported success")
	}
	var removed bool
	if err := pool.QueryRow(ctx, `SELECT removed_at IS NOT NULL FROM repositories WHERE project_id=$1`, first).Scan(&removed); err != nil || removed {
		t.Error("visibility loss became removal", err)
	}
	hidden.Store(false)
	if _, err := pool.Exec(ctx, `UPDATE repositories SET external_id='1',removed_at=NULL WHERE project_id=$1`, first); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `ALTER TABLE repositories ADD CONSTRAINT test_reject_update CHECK(private) NOT VALID`); err != nil {
		t.Fatal(err)
	}
	if got := call(t, handler, http.MethodPost, syncPath, nil, cookies, csrf); got.Code < 400 {
		t.Error("failed write reported success")
	}
	denyHooks.Store(true)
	if _, err := pool.Exec(ctx, `UPDATE webhook_registrations SET status='error', external_hook_id='' WHERE integration_id=$1`, giteaConn.ID); err != nil {
		t.Fatal(err)
	}
	if got := call(t, handler, http.MethodPost, "/api/v1/integrations/"+giteaConn.ID+"/webhook/repair", nil, cookies, csrf); got.Code < 400 {
		t.Error("failed repair reported success")
	}
	if disabled := call(t, handler, http.MethodPost, "/api/v1/integrations/"+giteaConn.ID+"/disable", nil, cookies, csrf); disabled.Code != http.StatusNoContent {
		t.Fatalf("disable %d %s", disabled.Code, disabled.Body.String())
	}
	if tested := call(t, handler, http.MethodPost, "/api/v1/integrations/"+giteaConn.ID+"/test", map[string]string{}, cookies, csrf); tested.Code != http.StatusUnauthorized || tested.Header().Get("X-Aflow-Git-Error") != "credential_rejected" {
		t.Fatalf("revoked %d %s", tested.Code, tested.Body.String())
	}
}

func postHook(t *testing.T, handler http.Handler, id, secret, delivery string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	return providerHook(t, handler, id, secret, delivery, body, "Gitea")
}

func providerHook(t *testing.T, handler http.Handler, id, secret, delivery string, body []byte, provider string) *httptest.ResponseRecorder {
	t.Helper()
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	req := httptest.NewRequest(http.MethodPost, "/hooks/"+id, bytes.NewReader(body))
	req.Header.Set("X-"+provider+"-Event", "push")
	req.Header.Set("X-"+provider+"-Delivery", delivery)
	if provider == "GitHub" {
		req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	} else {
		req.Header.Set("X-"+provider+"-Signature", hex.EncodeToString(mac.Sum(nil)))
	}
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	return res
}

func TestGitHubHTTPProbeUsesGitHubAPI(t *testing.T) {
	first, accounts, csrf, cookie := identityFixture(t)
	session := bootstrapAdmin(t, first, csrf, cookie)
	cookies := []http.Cookie{session, cookie}
	org := decodeID(t, call(t, first, http.MethodPost, "/api/v1/organizations", map[string]string{"name": "Probe"}, cookies, csrf))
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			w.WriteHeader(403)
			return
		}
		switch r.URL.Path {
		case "/user":
			_, _ = w.Write([]byte(`{"login":"lab"}`))
		case "/user/repos":
			calls.Add(1)
			_, _ = w.Write([]byte(`[{"id":1,"name":"ci","owner":{"login":"lab"},"clone_url":"https://github.com/lab/ci.git"}]`))
		case "/user/orgs":
			_, _ = w.Write([]byte("[]"))
		default:
			w.WriteHeader(404)
		}
	}))
	defer upstream.Close()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	connection := &git.Store{Pool: accounts.Pool, Accounts: accounts, Allow: []string{"127.0.0.1"}, Key: bytesRepeat()}
	handler := server.NewHandler(server.Options{Config: config.Config{Environment: config.EnvDevelopment}, Logger: log, Identity: &identity.Handler{Service: accounts, Log: log}, Git: &git.Handler{Store: connection, Log: log}})
	response := call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/integrations/probe", map[string]string{"provider": "github", "base_url": upstream.URL, "token": t.Name()}, cookies, csrf)
	if response.Code != 200 || calls.Load() != 1 || strings.Contains(response.Body.String(), "statuses") || strings.Contains(response.Body.String(), "webhooks") || !strings.Contains(response.Body.String(), "lab/ci") {
		t.Fatalf("probe status=%d catalog calls=%d", response.Code, calls.Load())
	}
}
