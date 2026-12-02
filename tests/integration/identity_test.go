//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/platform/health"
	"aproximity.dev/flow/internal/server"
)

func TestIdentityBootstrapSessionAndScope(t *testing.T) {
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
	handler := server.NewHandler(server.Options{
		Config:  config.Config{Environment: config.EnvDevelopment, ReadyTimeout: time.Second},
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Store:   health.NewPGStore(pool),
		Version: "identity-test",
		Identity: &identity.Handler{
			Service: accounts,
			Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		},
	})

	status := call(t, handler, http.MethodGet, "/api/v1/auth/bootstrap", nil, nil)
	if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), `"required":true`) {
		t.Fatalf("bootstrap status %d %s", status.Code, status.Body.String())
	}
	csrf, csrfCookie := csrfToken(t, handler)
	noCSRF := call(t, handler, http.MethodPost, "/api/v1/auth/bootstrap", map[string]string{
		"token": "local-bootstrap-token-1", "username": "ada", "email": "ada@example.com", "display_name": "Ada Lovelace", "password": "correct horse battery",
	}, nil)
	if noCSRF.Code != http.StatusForbidden {
		t.Fatalf("csrf %d", noCSRF.Code)
	}

	var wg sync.WaitGroup
	codes := make([]int, 2)
	bodies := make([]string, 2)
	wg.Add(2)
	for i, name := range []string{"ada", "grace"} {
		go func(i int, name string) {
			defer wg.Done()
			res := call(t, handler, http.MethodPost, "/api/v1/auth/bootstrap", map[string]string{
				"token": "local-bootstrap-token-1", "username": name, "email": name + "@example.com", "display_name": name, "password": "correct horse battery",
			}, []http.Cookie{csrfCookie}, csrf)
			codes[i] = res.Code
			bodies[i] = res.Body.String()
		}(i, name)
	}
	wg.Wait()
	sort.Ints(codes)
	if codes[0] != http.StatusCreated || codes[1] != http.StatusConflict || !strings.Contains(bodies[0]+bodies[1], "bootstrap_closed") {
		t.Fatalf("concurrent bootstrap codes %v bodies %v", codes, bodies)
	}
	var users int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&users); err != nil || users != 1 {
		t.Fatalf("users %d err %v", users, err)
	}
	if strings.Contains(bodies[0]+bodies[1], "$argon2") || strings.Contains(bodies[0]+bodies[1], "git") {
		t.Fatal("bootstrap response leaked a hash or git setup")
	}
	var adminName string
	if err := pool.QueryRow(ctx, `SELECT username FROM users`).Scan(&adminName); err != nil {
		t.Fatal(err)
	}

	bad := call(t, handler, http.MethodPost, "/api/v1/auth/login", map[string]string{"username": adminName, "password": "wrong-password-1"}, []http.Cookie{csrfCookie}, csrf)
	missing := call(t, handler, http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "nobody", "password": "wrong-password-1"}, []http.Cookie{csrfCookie}, csrf)
	if bad.Code != http.StatusUnauthorized || missing.Code != http.StatusUnauthorized || errorCode(t, bad) != "invalid_credentials" || errorCode(t, bad) != errorCode(t, missing) {
		t.Fatalf("login errors differ %d %s / %d %s", bad.Code, bad.Body.String(), missing.Code, missing.Body.String())
	}
	login := call(t, handler, http.MethodPost, "/api/v1/auth/login", map[string]string{"username": adminName, "password": "correct horse battery"}, []http.Cookie{csrfCookie}, csrf)
	if login.Code != http.StatusOK {
		t.Fatalf("login %d %s", login.Code, login.Body.String())
	}
	session := cookieNamed(t, login, "aflow_session")
	if !session.HttpOnly {
		t.Fatal("session cookie is readable by script")
	}
	me := call(t, handler, http.MethodGet, "/api/v1/auth/me", nil, []http.Cookie{session})
	if me.Code != http.StatusOK || !strings.Contains(me.Body.String(), `"platform_role":"admin"`) {
		t.Fatalf("me %d %s", me.Code, me.Body.String())
	}

	org := call(t, handler, http.MethodPost, "/api/v1/organizations", map[string]string{"name": "Platform"}, []http.Cookie{session, csrfCookie}, csrf)
	if org.Code != http.StatusCreated {
		t.Fatalf("org %d %s", org.Code, org.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(org.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	without := call(t, handler, http.MethodPost, "/api/v1/organizations", map[string]string{"name": "Other"}, []http.Cookie{session}, "")
	if without.Code != http.StatusForbidden {
		t.Fatalf("missing csrf %d", without.Code)
	}

	createdUser := call(t, handler, http.MethodPost, "/api/v1/users", map[string]string{
		"username": "hopper", "email": "hopper@example.com", "display_name": "Hopper", "platform_role": "member",
	}, []http.Cookie{session, csrfCookie}, csrf)
	if createdUser.Code != http.StatusCreated || !strings.Contains(createdUser.Body.String(), "temporary_password") {
		t.Fatalf("create user %d %s", createdUser.Code, createdUser.Body.String())
	}
	var member struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
		TemporaryPassword string `json:"temporary_password"`
	}
	if err := json.Unmarshal(createdUser.Body.Bytes(), &member); err != nil {
		t.Fatal(err)
	}
	graceLogin := call(t, handler, http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "hopper", "password": member.TemporaryPassword}, []http.Cookie{csrfCookie}, csrf)
	graceSession := cookieNamed(t, graceLogin, "aflow_session")
	idor := call(t, handler, http.MethodGet, "/api/v1/organizations/"+created.ID, nil, []http.Cookie{graceSession})
	if idor.Code != http.StatusNotFound {
		t.Fatalf("idor %d %s", idor.Code, idor.Body.String())
	}

	adminB := call(t, handler, http.MethodPost, "/api/v1/users", map[string]string{
		"username": "lynn", "email": "lynn@example.com", "display_name": "Lynn", "platform_role": "admin",
	}, []http.Cookie{session, csrfCookie}, csrf)
	var second struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(adminB.Body.Bytes(), &second); err != nil || adminB.Code != http.StatusCreated {
		t.Fatalf("second admin %d %s", adminB.Code, adminB.Body.String())
	}
	self := call(t, handler, http.MethodPost, "/api/v1/users/"+userID(t, me)+"/disable", map[string]string{}, []http.Cookie{session, csrfCookie}, csrf)
	if self.Code != http.StatusConflict || !strings.Contains(self.Body.String(), "cannot_disable_self") {
		t.Fatalf("self disable %d %s", self.Code, self.Body.String())
	}
	disabled := call(t, handler, http.MethodPost, "/api/v1/users/"+second.User.ID+"/disable", map[string]string{}, []http.Cookie{session, csrfCookie}, csrf)
	if disabled.Code != http.StatusNoContent {
		t.Fatalf("disable other %d %s", disabled.Code, disabled.Body.String())
	}
	last := call(t, handler, http.MethodPost, "/api/v1/users/"+userID(t, me)+"/disable", map[string]string{}, []http.Cookie{session, csrfCookie}, csrf)
	if last.Code != http.StatusConflict || !strings.Contains(last.Body.String(), "last_admin") {
		t.Fatalf("last admin %d %s", last.Code, last.Body.String())
	}

	if _, err := pool.Exec(ctx, `UPDATE sessions SET expires_at = $1 WHERE token_hash <> ''`, time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	expired := call(t, handler, http.MethodGet, "/api/v1/auth/me", nil, []http.Cookie{session})
	if expired.Code != http.StatusUnauthorized {
		t.Fatalf("expired %d", expired.Code)
	}

	fresh := call(t, handler, http.MethodPost, "/api/v1/auth/login", map[string]string{"username": adminName, "password": "correct horse battery"}, []http.Cookie{csrfCookie}, csrf)
	if fresh.Code != http.StatusOK {
		t.Fatalf("login %d %s", fresh.Code, fresh.Body.String())
	}
	freshSession := cookieNamed(t, fresh, "aflow_session")
	sessions := call(t, handler, http.MethodGet, "/api/v1/auth/sessions", nil, []http.Cookie{freshSession})
	var listed struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(sessions.Body.Bytes(), &listed); err != nil || len(listed.Items) == 0 {
		t.Fatalf("sessions %d %s", sessions.Code, sessions.Body.String())
	}
	revoked := call(t, handler, http.MethodPost, "/api/v1/auth/sessions/"+listed.Items[0].ID+"/revoke", map[string]string{}, []http.Cookie{freshSession, csrfCookie}, csrf)
	if revoked.Code != http.StatusNoContent {
		t.Fatalf("revoke %d %s", revoked.Code, revoked.Body.String())
	}
	after := call(t, handler, http.MethodGet, "/api/v1/auth/me", nil, []http.Cookie{freshSession})
	if after.Code != http.StatusUnauthorized {
		t.Fatalf("revoked session %d", after.Code)
	}

	password, err := accounts.RecoverPassword(ctx, adminName)
	if err != nil {
		t.Fatal(err)
	}
	old := call(t, handler, http.MethodPost, "/api/v1/auth/login", map[string]string{"username": adminName, "password": "correct horse battery"}, []http.Cookie{csrfCookie}, csrf)
	recovered := call(t, handler, http.MethodPost, "/api/v1/auth/login", map[string]string{"username": adminName, "password": password}, []http.Cookie{csrfCookie}, csrf)
	if old.Code != http.StatusUnauthorized || recovered.Code != http.StatusOK {
		t.Fatalf("recovery login old %d new %d", old.Code, recovered.Code)
	}
	var audits int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE action = 'identity.recover'`).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("audit %d err %v", audits, err)
	}
}

func errorCode(t *testing.T, res *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.Code
}

func csrfToken(t *testing.T, handler http.Handler) (string, http.Cookie) {
	t.Helper()
	res := call(t, handler, http.MethodGet, "/api/v1/auth/csrf", nil, nil)
	var body struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil || body.Token == "" {
		t.Fatalf("csrf body %s", res.Body.String())
	}
	return body.Token, cookieNamed(t, res, "aflow_csrf")
}

func cookieNamed(t *testing.T, res *httptest.ResponseRecorder, name string) http.Cookie {
	t.Helper()
	for _, cookie := range res.Result().Cookies() {
		if cookie.Name == name {
			return *cookie
		}
	}
	t.Fatalf("missing cookie %s", name)
	return http.Cookie{}
}

func userID(t *testing.T, res *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil || body.User.ID == "" {
		t.Fatalf("user id %s", res.Body.String())
	}
	return body.User.ID
}

func call(t *testing.T, handler http.Handler, method, path string, body any, cookies []http.Cookie, csrf ...string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if len(csrf) > 0 && csrf[0] != "" {
		req.Header.Set("X-CSRF-Token", csrf[0])
	}
	for _, cookie := range cookies {
		req.AddCookie(&cookie)
	}
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	return res
}
