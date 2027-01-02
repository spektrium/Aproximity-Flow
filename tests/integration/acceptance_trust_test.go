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
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/git"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/platform/health"
	"aproximity.dev/flow/internal/server"
	"aproximity.dev/flow/internal/variables"
)

func TestClientCannotGrantProtectedStatus(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	var gitServer *httptest.Server
	gitServer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token gitea-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/version":
			_, _ = w.Write([]byte(`{"version":"test"}`))
		case "/api/v1/user":
			_, _ = w.Write([]byte(`{"login":"ada"}`))
		case "/api/v1/repos/ada/flow":
			_, _ = w.Write([]byte(`{"id":1,"clone_url":"` + gitServer.URL + `/ada/flow.git"}`))
		case "/api/v1/user/repos":
			_, _ = w.Write([]byte(`[{"id":1,"name":"flow","owner":{"login":"ada"},"clone_url":"` + gitServer.URL + `/ada/flow.git","default_branch":"main"}]`))
		case "/api/v1/repos/ada/flow/branches/main", "/api/v1/repos/ada/flow/branches/other":
			_, _ = w.Write([]byte(`{"commit":{"id":"` + sha + `"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer gitServer.Close()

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
	key := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32}
	projectVariables := &variables.Store{Pool: pool, Accounts: accounts, Key: key}
	queue := &engine.Store{Pool: pool, Accounts: accounts, AttemptEnvironment: projectVariables.ForAttempt}
	connections := &git.Store{ManagedOnly: true, Pool: pool, Accounts: accounts, Engine: queue, Key: key, Allow: []string{"127.0.0.1"}}
	queue.Resolve = connections.ResolveRef
	queue.Contains = connections.ContainsCommit
	handler := server.NewHandler(server.Options{
		Config:    config.Config{Environment: config.EnvDevelopment, ReadyTimeout: time.Second, RunnerAllowHTTP: true},
		Logger:    log,
		Store:     health.NewPGStore(pool),
		Identity:  &identity.Handler{Service: accounts, Log: log},
		Compiler:  &compiler.Handler{Store: &compiler.Store{Pool: pool, Accounts: accounts}, Log: log},
		Engine:    &engine.Handler{Store: queue, Log: log},
		Git:       &git.Handler{Store: connections, Log: log},
		Variables: &variables.Handler{Store: projectVariables, Log: log},
	})
	csrf, csrfCookie := csrfToken(t, handler)
	session := bootstrapAdmin(t, handler, csrf, csrfCookie)
	cookies := []http.Cookie{session, csrfCookie}
	actor := userFrom(t, handler, session)
	org := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations", map[string]string{"name": "Platform"}, cookies, csrf))
	project := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/projects", map[string]string{"name": "flow"}, cookies, csrf))
	source := `version: 2
on:
  push:
    branches: [main, other]
jobs:
  image:
    image: alpine:3.22
    runner:
      tags: [linux]
    run: echo image
`
	if saved := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipeline", map[string]string{"source": source}, cookies, csrf); saved.Code != http.StatusCreated {
		t.Fatalf("snapshot %d %s", saved.Code, saved.Body.String())
	}
	if secret := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/variables", map[string]any{"name": "TOKEN", "value": "supersecretvalue", "protected": true}, cookies, csrf); secret.Code != http.StatusCreated {
		t.Fatalf("secret %d %s", secret.Code, secret.Body.String())
	}
	if plain := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/variables", map[string]any{"name": "COLOR", "value": "blue", "protected": false}, cookies, csrf); plain.Code != http.StatusCreated {
		t.Fatalf("plain %d %s", plain.Code, plain.Body.String())
	}
	created := call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/integrations", map[string]string{
		"provider": "gitea", "name": "origin", "base_url": gitServer.URL, "token": "gitea-token",
	}, cookies, csrf)
	if created.Code != http.StatusCreated {
		t.Fatalf("integration %d %s", created.Code, created.Body.String())
	}
	var conn struct {
		ID            string `json:"id"`
		WebhookSecret string `json:"webhook_secret"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &conn); err != nil || conn.WebhookSecret == "" {
		t.Fatal(created.Body.String(), err)
	}
	if imported := call(t, handler, http.MethodPost, "/api/v1/integrations/"+conn.ID+"/import", map[string]string{"external_id": "1", "project_id": project}, cookies, csrf); imported.Code != http.StatusNoContent {
		t.Fatalf("import %d %s", imported.Code, imported.Body.String())
	}

	for _, body := range []any{
		map[string]any{"protected": true},
		map[string]any{"sha": sha},
		map[string]any{"repository": gitServer.URL + "/ada/flow.git"},
		map[string]any{"ref": "refs/heads/main", "sha": sha},
		map[string]any{"ref": "refs/pull/1/head"},
	} {
		res := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipelines", body, cookies, csrf)
		if res.Code != http.StatusBadRequest {
			t.Fatalf("spoof %v -> %d %s", body, res.Code, res.Body.String())
		}
	}
	if missing := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipelines", map[string]any{"ref": "refs/heads/missing"}, cookies, csrf); missing.Code != http.StatusConflict {
		t.Fatalf("missing ref %d %s", missing.Code, missing.Body.String())
	}
	var runs int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_runs WHERE project_id = $1`, project).Scan(&runs); err != nil || runs != 0 {
		t.Fatalf("spoof created %d runs %v", runs, err)
	}
	manual := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipelines", map[string]any{}, cookies, csrf)
	if manual.Code != http.StatusCreated {
		t.Fatalf("manual %d %s", manual.Code, manual.Body.String())
	}
	var manualRun engine.Run
	if err := json.Unmarshal(manual.Body.Bytes(), &manualRun); err != nil {
		t.Fatal(err)
	}
	if protected := jobProtected(t, ctx, pool, manualRun.ID); protected {
		t.Fatal("manual run was protected")
	}
	var manualSHA, manualRepo string
	if err := pool.QueryRow(ctx, `SELECT sha, repository FROM pipeline_runs WHERE id = $1`, manualRun.ID).Scan(&manualSHA, &manualRepo); err != nil || manualSHA != "" || manualRepo != "" {
		t.Fatalf("manual identity %q %q %v", manualSHA, manualRepo, err)
	}
	orgID := mustParse(t, org)
	_, plainToken := mustRunner(t, queue, actor, orgID.String(), []string{"linux"}, false)
	plainCredential, _, err := queue.Enroll(ctx, plainToken, "dev", engine.ProtocolVersion)
	if err != nil {
		t.Fatal(err)
	}
	plainGrant, err := queue.Acquire(ctx, plainCredential)
	if err != nil || plainGrant == nil || plainGrant.PipelineID != manualRun.ID || plainGrant.UseDocker || plainGrant.Env["TOKEN"] != "" || plainGrant.Env["COLOR"] != "blue" {
		t.Fatalf("untrusted grant %+v %v", plainGrant, err)
	}
	if err := queue.Finish(ctx, plainCredential, plainGrant.AttemptID, plainGrant.FencingEpoch, "canceled"); err != nil {
		t.Fatal(err)
	}
	const fileValue = "first lab line\r\nsecond lab line\n"
	createLabSecret := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/variables", map[string]any{
		"name": "TF_VAR_lab_key", "kind": "secret", "delivery": "file", "value": fileValue,
		"policy": map[string]bool{"protected_refs_only": false, "protected_runners_only": false},
	}, cookies, csrf)
	if createLabSecret.Code != http.StatusCreated || strings.Contains(createLabSecret.Body.String(), "first lab line") {
		t.Fatalf("lab secret create %d: %s", createLabSecret.Code, createLabSecret.Body.String())
	}
	acquireTyped := func(token string) engine.Grant {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/runner/v1/acquire", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set(engine.SecretCapabilityHeader, "1")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		var grant engine.Grant
		if err := json.Unmarshal(rec.Body.Bytes(), &grant); rec.Code != http.StatusOK || err != nil {
			t.Fatalf("typed grant: status %d, decode %v", rec.Code, err)
		}
		return grant
	}
	labRun := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipelines", map[string]string{"ref": "refs/heads/other"}, cookies, csrf)
	if labRun.Code != http.StatusCreated {
		t.Fatalf("lab run %d: %s", labRun.Code, labRun.Body.String())
	}
	var lab engine.Run
	if err := json.Unmarshal(labRun.Body.Bytes(), &lab); err != nil || lab.Protected || lab.TrustReason != "ref_not_protected" {
		t.Fatalf("ordinary verified run: %+v %v", lab, err)
	}
	legacyGrant, err := queue.Acquire(ctx, plainCredential)
	if err != nil || legacyGrant != nil {
		t.Fatal("legacy runner was assigned a job requiring typed credentials")
	}
	labGrant := acquireTyped(plainCredential)
	if !labGrant.TypedSecrets || labGrant.PipelineID != lab.ID || labGrant.SecretFiles["TF_VAR_lab_key"] != fileValue ||
		labGrant.Env["TF_VAR_lab_key"] != "" || labGrant.Secrets["TOKEN"] != "" {
		t.Fatal("ordinary verified grant failed policy or changed file bytes")
	}
	if err := queue.Finish(ctx, plainCredential, labGrant.AttemptID, labGrant.FencingEpoch, "canceled"); err != nil {
		t.Fatal(err)
	}
	untrusted := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipelines", map[string]string{}, cookies, csrf)
	if untrusted.Code != http.StatusCreated {
		t.Fatalf("untrusted run: %d", untrusted.Code)
	}
	untrustedGrant := acquireTyped(plainCredential)
	if len(untrustedGrant.SecretFiles) != 0 || len(untrustedGrant.Secrets) != 0 {
		t.Fatal("unverified launch received project secrets")
	}
	if err := queue.Finish(ctx, plainCredential, untrustedGrant.AttemptID, untrustedGrant.FencingEpoch, "canceled"); err != nil {
		t.Fatal(err)
	}
	socketSource := `version: 2
on:
  push:
    branches: [main, other]
jobs:
  image:
    image: alpine:3.22
    runner:
      tags: [linux, docker-socket]
    run: echo image
`
	if saved := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipeline", map[string]string{"source": socketSource}, cookies, csrf); saved.Code != http.StatusCreated {
		t.Fatalf("socket snapshot %d %s", saved.Code, saved.Body.String())
	}

	createdUser := call(t, handler, http.MethodPost, "/api/v1/users", map[string]string{
		"username": "hopper", "email": "hopper@example.com", "display_name": "Hopper", "platform_role": "member",
	}, cookies, csrf)
	var member struct {
		TemporaryPassword string `json:"temporary_password"`
	}
	if err := json.Unmarshal(createdUser.Body.Bytes(), &member); err != nil || createdUser.Code != http.StatusCreated {
		t.Fatalf("user %d %s", createdUser.Code, createdUser.Body.String())
	}
	if added := call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/members", map[string]string{"username": "hopper", "role": "member"}, cookies, csrf); added.Code != http.StatusNoContent {
		t.Fatalf("member %d %s", added.Code, added.Body.String())
	}
	if granted := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/members", map[string]string{"username": "hopper", "role": "write"}, cookies, csrf); granted.Code != http.StatusNoContent {
		t.Fatalf("grant %d %s", granted.Code, granted.Body.String())
	}
	login := call(t, handler, http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "hopper", "password": member.TemporaryPassword}, []http.Cookie{csrfCookie}, csrf)
	writer := cookieNamed(t, login, "aflow_session")
	writerCookies := []http.Cookie{writer, csrfCookie}
	if denied := call(t, handler, http.MethodPut, "/api/v1/projects/"+project+"/protected-refs", map[string]any{"refs": []string{"refs/heads/main"}}, writerCookies, csrf); denied.Code != http.StatusForbidden {
		t.Fatalf("writer policy %d %s", denied.Code, denied.Body.String())
	}
	if bad := call(t, handler, http.MethodPut, "/api/v1/projects/"+project+"/protected-refs", map[string]any{"refs": []string{"refs/pull/1/head"}}, cookies, csrf); bad.Code != http.StatusBadRequest {
		t.Fatalf("pull ref %d %s", bad.Code, bad.Body.String())
	}
	if set := call(t, handler, http.MethodPut, "/api/v1/projects/"+project+"/protected-refs", map[string]any{"refs": []string{"refs/heads/main", "refs/tags/v1"}}, cookies, csrf); set.Code != http.StatusOK {
		t.Fatalf("policy %d %s", set.Code, set.Body.String())
	}

	other := []byte(`{"after":"` + sha + `","ref":"refs/heads/other","sender":{"login":"ada"},"repository":{"id":1,"clone_url":"https://evil.example/flow.git"}}`)
	if hooked := postHook(t, handler, conn.ID, conn.WebhookSecret, "other", other); hooked.Code != http.StatusAccepted {
		t.Fatalf("other %d %s", hooked.Code, hooked.Body.String())
	}
	var otherID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM pipeline_runs WHERE project_id = $1 AND git_ref = 'refs/heads/other'`, project).Scan(&otherID); err != nil {
		t.Fatal(err)
	}
	if jobProtected(t, ctx, pool, otherID) {
		t.Fatal("unlisted branch was protected")
	}
	var storedRepo string
	if err := pool.QueryRow(ctx, `SELECT repository FROM pipeline_runs WHERE id = $1`, otherID).Scan(&storedRepo); err != nil || storedRepo != gitServer.URL+"/ada/flow.git" {
		t.Fatalf("repository identity %s %v", storedRepo, err)
	}

	mainHook := []byte(`{"after":"` + sha + `","ref":"refs/heads/main","sender":{"login":"ada"},"repository":{"id":1}}`)
	if hooked := postHook(t, handler, conn.ID, conn.WebhookSecret, "main", mainHook); hooked.Code != http.StatusAccepted {
		t.Fatalf("main %d %s", hooked.Code, hooked.Body.String())
	}
	var mainID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM pipeline_runs WHERE project_id = $1 AND git_ref = 'refs/heads/main'`, project).Scan(&mainID); err != nil {
		t.Fatal(err)
	}
	if !jobProtected(t, ctx, pool, mainID) {
		t.Fatal("protected branch was not protected")
	}
	launched := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipelines", map[string]any{"ref": "refs/heads/main"}, cookies, csrf)
	if launched.Code != http.StatusCreated {
		t.Fatalf("trusted manual %d %s", launched.Code, launched.Body.String())
	}
	var trustedManual engine.Run
	if err := json.Unmarshal(launched.Body.Bytes(), &trustedManual); err != nil {
		t.Fatal(err)
	}
	if !trustedManual.Protected || trustedManual.SHA != sha || trustedManual.Ref != "refs/heads/main" || trustedManual.TrustReason != "manual_protected_ref" {
		t.Fatalf("trusted manual %+v", trustedManual)
	}
	if err := queue.Cancel(ctx, actor, trustedManual.ID, "test"); err != nil {
		t.Fatal(err)
	}
	writerLaunch := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipelines", map[string]any{"ref": "refs/heads/main"}, writerCookies, csrf)
	if writerLaunch.Code != http.StatusCreated {
		t.Fatalf("writer manual %d %s", writerLaunch.Code, writerLaunch.Body.String())
	}
	var writerRun engine.Run
	if err := json.Unmarshal(writerLaunch.Body.Bytes(), &writerRun); err != nil || writerRun.Protected || writerRun.SHA != sha || writerRun.TrustReason != "actor_not_authorized" {
		t.Fatalf("writer run %+v %v", writerRun, err)
	}

	if grant, err := queue.Acquire(ctx, plainCredential); err != nil || grant != nil {
		t.Fatalf("ordinary runner received a docker-socket job %+v %v", grant, err)
	}
	_, trustedToken := mustRunner(t, queue, actor, orgID.String(), []string{"linux", "trusted-docker"}, true)
	trustedCredential, _, err := queue.Enroll(ctx, trustedToken, "dev", engine.ProtocolVersion)
	if err != nil {
		t.Fatal(err)
	}
	grant := acquireTyped(trustedCredential)
	if grant.PipelineID != mainID || !grant.UseDocker || grant.Secrets["TOKEN"] != "supersecretvalue" {
		t.Fatal("typed protected grant did not receive its authorized secret and Docker capability")
	}
	if err := queue.Finish(ctx, trustedCredential, grant.AttemptID, grant.FencingEpoch, "canceled"); err != nil {
		t.Fatal(err)
	}
	repeated, _, err := queue.Rerun(ctx, actor, mainID, "again", "test")
	if err != nil || !jobProtected(t, ctx, pool, repeated.ID) || repeated.SHA != sha || repeated.Ref != "refs/heads/main" {
		t.Fatalf("rerun %+v protected %v %v", repeated, jobProtected(t, ctx, pool, repeated.ID), err)
	}
	if cleared := call(t, handler, http.MethodPut, "/api/v1/projects/"+project+"/protected-refs", map[string]any{"refs": []string{}}, cookies, csrf); cleared.Code != http.StatusOK {
		t.Fatalf("clear %d %s", cleared.Code, cleared.Body.String())
	}
	if err := queue.Cancel(ctx, actor, repeated.ID, "test"); err != nil {
		t.Fatal(err)
	}
	after, _, err := queue.Rerun(ctx, actor, repeated.ID, "cleared", "test")
	if err != nil || jobProtected(t, ctx, pool, after.ID) {
		t.Fatalf("policy removal %+v %v", after, err)
	}

	retry := call(t, handler, http.MethodPost, "/api/v1/jobs/"+grant.JobID.String()+"/retry", map[string]any{"protected": true}, cookies, csrf)
	if retry.Code != http.StatusBadRequest {
		t.Fatalf("retry field %d %s", retry.Code, retry.Body.String())
	}
}

func jobProtected(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id uuid.UUID) bool {
	t.Helper()
	var protected bool
	if err := pool.QueryRow(ctx, `SELECT protected FROM job_runs WHERE pipeline_id = $1`, id).Scan(&protected); err != nil {
		t.Fatal(err)
	}
	return protected
}
