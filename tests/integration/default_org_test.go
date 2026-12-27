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

	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/platform/health"
	"aproximity.dev/flow/internal/server"
)

func TestBootstrapCreatesDefaultOrganizationOnce(t *testing.T) {
	handler, accounts, csrf, csrfCookie := identityFixture(t)
	session := bootstrapAdmin(t, handler, csrf, csrfCookie)

	listed := call(t, handler, http.MethodGet, "/api/v1/organizations", nil, []http.Cookie{session})
	if listed.Code != http.StatusOK {
		t.Fatalf("list %d %s", listed.Code, listed.Body.String())
	}
	var body struct {
		Items []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Slug string `json:"slug"`
			Role string `json:"role"`
		} `json:"items"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) != 1 || body.Items[0].Name != "Default" || body.Items[0].Slug != "default" || body.Items[0].Role != "owner" {
		t.Fatalf("default organization %+v", body.Items)
	}
	firstID := body.Items[0].ID

	if err := accounts.EnsureDefaultOrganization(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := accounts.EnsureDefaultOrganization(context.Background()); err != nil {
		t.Fatal(err)
	}
	again := call(t, handler, http.MethodGet, "/api/v1/organizations", nil, []http.Cookie{session})
	if err := json.Unmarshal(again.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) != 1 || body.Items[0].ID != firstID {
		t.Fatalf("ensure changed organizations %+v", body.Items)
	}

	created := call(t, handler, http.MethodPost, "/api/v1/users", map[string]string{
		"username": "nora", "email": "nora@example.com", "display_name": "Nora", "platform_role": "member",
	}, []http.Cookie{session, csrfCookie}, csrf)
	if created.Code != http.StatusCreated {
		t.Fatalf("user %d %s", created.Code, created.Body.String())
	}
	var user struct {
		User struct {
			Username string `json:"username"`
		} `json:"user"`
		TemporaryPassword string `json:"temporary_password"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &user); err != nil {
		t.Fatal(err)
	}
	login := call(t, handler, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": user.User.Username, "password": user.TemporaryPassword,
	}, []http.Cookie{csrfCookie}, csrf)
	if login.Code != http.StatusOK {
		t.Fatalf("login %d %s", login.Code, login.Body.String())
	}
	member := cookieNamed(t, login, "aflow_session")
	memberOrgs := call(t, handler, http.MethodGet, "/api/v1/organizations", nil, []http.Cookie{member})
	if err := json.Unmarshal(memberOrgs.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) != 0 {
		t.Fatalf("new user received organization membership %+v", body.Items)
	}
	projects := call(t, handler, http.MethodGet, "/api/v1/projects", nil, []http.Cookie{member})
	var listedProjects struct {
		Items []any `json:"items"`
	}
	if err := json.Unmarshal(projects.Body.Bytes(), &listedProjects); err != nil || projects.Code != http.StatusOK || len(listedProjects.Items) != 0 {
		t.Fatalf("new user projects %d %s", projects.Code, projects.Body.String())
	}
}

func TestEnsureDefaultOrganizationKeepsExistingTenant(t *testing.T) {
	handler, accounts, csrf, csrfCookie := identityFixture(t)
	session := bootstrapAdmin(t, handler, csrf, csrfCookie)
	created := call(t, handler, http.MethodPost, "/api/v1/organizations", map[string]string{"name": "Lab Org"}, []http.Cookie{session, csrfCookie}, csrf)
	if created.Code != http.StatusCreated {
		t.Fatalf("org %d %s", created.Code, created.Body.String())
	}
	var org struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &org); err != nil {
		t.Fatal(err)
	}
	if err := accounts.EnsureDefaultOrganization(context.Background()); err != nil {
		t.Fatal(err)
	}
	listed := call(t, handler, http.MethodGet, "/api/v1/organizations", nil, []http.Cookie{session})
	var body struct {
		Items []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"items"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) != 2 {
		t.Fatalf("existing tenants rewritten %+v", body.Items)
	}
	found := false
	for _, item := range body.Items {
		if item.ID == org.ID && item.Name == "Lab Org" {
			found = true
		}
	}
	if !found {
		t.Fatalf("existing organization lost %+v", body.Items)
	}
}

func identityFixture(t *testing.T) (http.Handler, *identity.Service, string, http.Cookie) {
	t.Helper()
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
		Version:  "default-org-test",
		Identity: &identity.Handler{Service: accounts, Log: log},
	})
	csrf, csrfCookie := csrfToken(t, handler)
	return handler, accounts, csrf, csrfCookie
}
