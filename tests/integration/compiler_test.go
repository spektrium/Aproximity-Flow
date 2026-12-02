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

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/platform/health"
	"aproximity.dev/flow/internal/server"
)

func TestCompilerSnapshotIsScoped(t *testing.T) {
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
	handler := server.NewHandler(server.Options{
		Config:   config.Config{Environment: config.EnvDevelopment, ReadyTimeout: time.Second},
		Logger:   log,
		Store:    health.NewPGStore(pool),
		Version:  "compiler-test",
		Identity: &identity.Handler{Service: accounts, Log: log},
		Compiler: &compiler.Handler{Store: &compiler.Store{Pool: pool, Accounts: accounts}, Log: log},
	})
	csrf, csrfCookie := csrfToken(t, handler)
	created := call(t, handler, http.MethodPost, "/api/v1/auth/bootstrap", map[string]string{
		"token": "local-bootstrap-token-1", "username": "ada", "email": "ada@example.com", "display_name": "Ada", "password": "correct horse battery",
	}, []http.Cookie{csrfCookie}, csrf)
	if created.Code != http.StatusCreated {
		t.Fatalf("bootstrap %d %s", created.Code, created.Body.String())
	}
	session := cookieNamed(t, created, "aflow_session")
	org := call(t, handler, http.MethodPost, "/api/v1/organizations", map[string]string{"name": "Platform"}, []http.Cookie{session, csrfCookie}, csrf)
	if org.Code != http.StatusCreated {
		t.Fatalf("org %d %s", org.Code, org.Body.String())
	}
	var organization struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(org.Body.Bytes(), &organization); err != nil {
		t.Fatal(err)
	}
	project := call(t, handler, http.MethodPost, "/api/v1/organizations/"+organization.ID+"/projects", map[string]string{"name": "flow"}, []http.Cookie{session, csrfCookie}, csrf)
	if project.Code != http.StatusCreated {
		t.Fatalf("project %d %s", project.Code, project.Body.String())
	}
	var createdProject struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(project.Body.Bytes(), &createdProject); err != nil {
		t.Fatal(err)
	}
	source := "version: 1\nstages: [build, test]\ndefaults:\n  image: alpine:3.22\njobs:\n  build:\n    stage: build\n    steps: [{run: echo build}]\n  test:\n    stage: test\n    needs: []\n    steps: [{run: echo test}]\n"
	lint := call(t, handler, http.MethodPost, "/api/v1/projects/"+createdProject.ID+"/pipeline/lint", map[string]string{"source": source}, []http.Cookie{session, csrfCookie}, csrf)
	if lint.Code != http.StatusOK || !strings.Contains(lint.Body.String(), `"needs":[]`) {
		t.Fatalf("lint %d %s", lint.Code, lint.Body.String())
	}
	saved := call(t, handler, http.MethodPost, "/api/v1/projects/"+createdProject.ID+"/pipeline", map[string]string{"source": source}, []http.Cookie{session, csrfCookie}, csrf)
	if saved.Code != http.StatusCreated || !strings.Contains(saved.Body.String(), `"compiler_version":"1"`) {
		t.Fatalf("save %d %s", saved.Code, saved.Body.String())
	}
	again := call(t, handler, http.MethodPost, "/api/v1/projects/"+createdProject.ID+"/pipeline", map[string]string{"source": source}, []http.Cookie{session, csrfCookie}, csrf)
	if again.Code != http.StatusCreated || !strings.Contains(again.Body.String(), digestOf(t, saved)) {
		t.Fatalf("second save %d %s", again.Code, again.Body.String())
	}
	other := call(t, handler, http.MethodPost, "/api/v1/users", map[string]string{
		"username": "hopper", "email": "hopper@example.com", "display_name": "Hopper", "platform_role": "member",
	}, []http.Cookie{session, csrfCookie}, csrf)
	var member struct {
		TemporaryPassword string `json:"temporary_password"`
	}
	if err := json.Unmarshal(other.Body.Bytes(), &member); err != nil || other.Code != http.StatusCreated {
		t.Fatalf("user %d %s", other.Code, other.Body.String())
	}
	login := call(t, handler, http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "hopper", "password": member.TemporaryPassword}, []http.Cookie{csrfCookie}, csrf)
	hopper := cookieNamed(t, login, "aflow_session")
	denied := call(t, handler, http.MethodGet, "/api/v1/projects/"+createdProject.ID+"/pipeline", nil, []http.Cookie{hopper})
	if denied.Code != http.StatusNotFound {
		t.Fatalf("idor %d %s", denied.Code, denied.Body.String())
	}
}

func digestOf(t *testing.T, res *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Snapshot struct {
			Digest string `json:"digest"`
		} `json:"snapshot"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil || body.Snapshot.Digest == "" {
		t.Fatalf("digest %s", res.Body.String())
	}
	return body.Snapshot.Digest
}
