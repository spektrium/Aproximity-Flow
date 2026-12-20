//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/logs"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/platform/health"
	"aproximity.dev/flow/internal/server"
	"aproximity.dev/flow/internal/variables"
)

func TestProtectedVariablesStayOffUnprotectedJobs(t *testing.T) {
	dsn := disposableDatabase(t)
	ctx := context.Background()
	files, err := db.MigrationFS("")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Up(ctx, dsn, migrationsThrough(t, files, "00032")); err != nil {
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
	queue := &engine.Store{Pool: pool, Accounts: accounts, Environment: projectVariables.ForJob}
	spool := &logs.Store{Pool: pool, Accounts: accounts, Redact: func(ctx context.Context, attemptID uuid.UUID, payload []byte) ([]byte, error) {
		out, err := projectVariables.Redact(ctx, attemptID, payload)
		if err != nil {
			return nil, logs.ErrUnavailable
		}
		return out, nil
	}}
	handler := server.NewHandler(server.Options{
		Config:    config.Config{Environment: config.EnvDevelopment, ReadyTimeout: time.Second},
		Logger:    log,
		Store:     health.NewPGStore(pool),
		Identity:  &identity.Handler{Service: accounts, Log: log},
		Compiler:  &compiler.Handler{Store: &compiler.Store{Pool: pool, Accounts: accounts}, Log: log},
		Engine:    &engine.Handler{Store: queue, Log: log},
		Logs:      &logs.Handler{Store: spool, Log: log},
		Variables: &variables.Handler{Store: projectVariables, Log: log},
	})
	csrf, csrfCookie := csrfToken(t, handler)
	session := bootstrapAdmin(t, handler, csrf, csrfCookie)
	actor := userFrom(t, handler, session)
	org := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations", map[string]string{"name": "Platform"}, []http.Cookie{session, csrfCookie}, csrf))
	project := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/projects", map[string]string{"name": "flow"}, []http.Cookie{session, csrfCookie}, csrf))
	source := "version: 1\nstages: [build]\ndefaults:\n  image: alpine:3.22\njobs:\n  compile:\n    stage: build\n    steps: [{run: echo hi}]\n"
	if saved := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipeline", map[string]string{"source": source}, []http.Cookie{session, csrfCookie}, csrf); saved.Code != http.StatusCreated {
		t.Fatalf("snapshot %d %s", saved.Code, saved.Body.String())
	}
	plain := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/variables", map[string]any{"name": "COLOR", "value": "blue", "protected": false}, []http.Cookie{session, csrfCookie}, csrf)
	if plain.Code != http.StatusCreated || strings.Contains(plain.Body.String(), "supersecretvalue") {
		t.Fatalf("plain %d %s", plain.Code, plain.Body.String())
	}
	secret := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/variables", map[string]any{"name": "TOKEN", "value": "supersecretvalue", "protected": true}, []http.Cookie{session, csrfCookie}, csrf)
	if secret.Code != http.StatusCreated || strings.Contains(secret.Body.String(), "supersecretvalue") {
		t.Fatalf("secret %d %s", secret.Code, secret.Body.String())
	}
	if again := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/variables", map[string]any{"name": "TOKEN", "value": "supersecretvalue", "protected": true}, []http.Cookie{session, csrfCookie}, csrf); again.Code != http.StatusConflict {
		t.Fatalf("duplicate %d", again.Code)
	}
	if short := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/variables", map[string]any{"name": "SHORT", "value": "tiny", "protected": true}, []http.Cookie{session, csrfCookie}, csrf); short.Code != http.StatusBadRequest {
		t.Fatalf("short secret %d", short.Code)
	}
	listed := call(t, handler, http.MethodGet, "/api/v1/projects/"+project+"/variables", nil, []http.Cookie{session})
	if listed.Code != http.StatusOK || strings.Contains(listed.Body.String(), "supersecretvalue") || !strings.Contains(listed.Body.String(), "blue") {
		t.Fatalf("list %d %s", listed.Code, listed.Body.String())
	}
	// Verify a 32 → 30 → current upgrade preserves encrypted bytes and existing identities.
	plainID := decodeID(t, plain)
	secretID := decodeID(t, secret)
	var secretBefore, secretAfterMigration []byte
	if err := pool.QueryRow(ctx, "SELECT ciphertext FROM variables WHERE id = $1", secretID).Scan(&secretBefore); err != nil {
		t.Fatal(err)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	if err := db.Down(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	if err := db.Up(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "SELECT ciphertext FROM variables WHERE id = $1", secretID).Scan(&secretAfterMigration); err != nil || !bytes.Equal(secretAfterMigration, secretBefore) {
		t.Fatal("migration changed existing ciphertext")
	}
	base := "/api/v1/projects/" + project + "/variables/"
	adminCookies := []http.Cookie{session, csrfCookie}
	updated := call(t, handler, http.MethodPatch, base+secretID, map[string]string{"description": "Deployment credentials"}, adminCookies, csrf)
	var metadata variables.Variable
	if updated.Code != http.StatusOK || json.Unmarshal(updated.Body.Bytes(), &metadata) != nil ||
		metadata.Description != "Deployment credentials" || !metadata.HasValue || !metadata.Protected ||
		strings.Contains(updated.Body.String(), `"value"`) || strings.Contains(updated.Body.String(), "supersecretvalue") {
		t.Fatalf("metadata %d %s", updated.Code, updated.Body.String())
	}
	var secretAfter []byte
	if err := pool.QueryRow(ctx, "SELECT ciphertext FROM variables WHERE id = $1", secretID).Scan(&secretAfter); err != nil || string(secretBefore) != string(secretAfter) {
		t.Fatal("metadata update changed ciphertext")
	}
	multiline := "first\r\nsecond\n  last \n"
	replacedPlain := call(t, handler, http.MethodPut, base+plainID+"/value", map[string]string{"value": multiline}, adminCookies, csrf)
	var plainValue variables.Variable
	if replacedPlain.Code != http.StatusOK || json.Unmarshal(replacedPlain.Body.Bytes(), &plainValue) != nil || plainValue.Value != multiline {
		t.Fatalf("plain replacement %d %s", replacedPlain.Code, replacedPlain.Body.String())
	}
	if collision := call(t, handler, http.MethodPatch, base+secretID, map[string]string{"name": "COLOR"}, adminCookies, csrf); collision.Code != http.StatusConflict {
		t.Fatalf("rename collision %d", collision.Code)
	}
	if invalid := call(t, handler, http.MethodPatch, base+secretID, map[string]string{"value": "different"}, adminCookies, csrf); invalid.Code != http.StatusBadRequest {
		t.Fatalf("accepted value in metadata endpoint: %d", invalid.Code)
	}
	if _, err := (&variables.Store{Pool: pool, Accounts: accounts}).Create(ctx, actor, mustParse(t, project), "OTHER", "supersecretvalue", true, "test"); err != variables.ErrUnavailable {
		t.Fatalf("missing key %v", err)
	}

	projectID := mustParse(t, project)
	orgID := mustParse(t, org)
	_, enrollment, _, err := queue.CreateEnrollment(ctx, actor, orgID, "slot", nil, 1, false, "test")
	if err != nil {
		t.Fatal(err)
	}
	credential, _, err := queue.Enroll(ctx, enrollment, "dev", 1)
	if err != nil {
		t.Fatal(err)
	}
	_, vaultEnrollment, _, err := queue.CreateEnrollment(ctx, actor, orgID, "vault", nil, 1, true, "test")
	if err != nil {
		t.Fatal(err)
	}
	vault, _, err := queue.Enroll(ctx, vaultEnrollment, "dev", 1)
	if err != nil {
		t.Fatal(err)
	}
	openRun, _, err := queue.CreateRun(ctx, actor, projectID, "", "open", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	if grant, err := queue.Acquire(ctx, vault); err != nil || grant != nil {
		t.Fatalf("protected runner took an open job: %+v %v", grant, err)
	}
	grant, err := queue.Acquire(ctx, credential)
	if err != nil || grant == nil || grant.PipelineID != openRun.ID || grant.Env["COLOR"] != multiline || grant.Env["TOKEN"] != "" {
		t.Fatalf("open grant %+v %v", grant, err)
	}
	if err := queue.Start(ctx, credential, grant.AttemptID, grant.FencingEpoch); err != nil {
		t.Fatal(err)
	}
	protectedRun, _, err := queue.CreateRun(ctx, actor, projectID, "", "closed", engine.RunMeta{Protected: true})
	if err != nil {
		t.Fatal(err)
	}
	if taken, err := queue.Acquire(ctx, credential); err != nil || taken != nil {
		t.Fatalf("open runner took a protected job: %+v %v", taken, err)
	}
	closed, err := queue.Acquire(ctx, vault)
	if err != nil || closed == nil || closed.PipelineID != protectedRun.ID || closed.Env["COLOR"] != multiline || closed.Env["TOKEN"] != "supersecretvalue" {
		t.Fatalf("protected grant %+v %v", closed, err)
	}
	restarted := &variables.Store{Pool: pool, Accounts: accounts, Key: key}
	again, err := restarted.ForJob(ctx, closed.JobID)
	if err != nil || again["TOKEN"] != "supersecretvalue" {
		t.Fatalf("restart %+v %v", again, err)
	}
	if err := queue.Start(ctx, vault, closed.AttemptID, closed.FencingEpoch); err != nil {
		t.Fatal(err)
	}
	if _, err := spool.Append(ctx, vault, closed.AttemptID, closed.FencingEpoch, 1, []byte("token supersecretvalue\n")); err != nil {
		t.Fatal(err)
	}
	page, err := spool.Read(ctx, actor, closed.AttemptID, 0, 0)
	if err != nil || len(page.Chunks) != 1 || strings.Contains(page.Chunks[0].Text, "supersecretvalue") || !strings.Contains(page.Chunks[0].Text, "***") {
		t.Fatalf("log %+v %v", page, err)
	}

	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		path := base + secretID
		if method == http.MethodPut {
			path += "/value"
		}
		result := call(t, handler, method, path, map[string]string{"value": "newdeploymenttoken"}, adminCookies, csrf)
		if result.Code != http.StatusConflict || !strings.Contains(result.Body.String(), "secret_in_use") {
			t.Fatalf("active attempt: %s %d %s", method, result.Code, result.Body.String())
		}
	}
	if err := queue.Finish(ctx, vault, closed.AttemptID, closed.FencingEpoch, "succeeded"); err != nil {
		t.Fatal(err)
	}

	replaced := call(t, handler, http.MethodPut, base+secretID+"/value", map[string]string{"value": "newdeploymenttoken"}, adminCookies, csrf)
	if replaced.Code != http.StatusOK || strings.Contains(replaced.Body.String(), `"value"`) ||
		strings.Contains(replaced.Body.String(), "newdeploymenttoken") || !strings.Contains(replaced.Body.String(), "Deployment credentials") {
		t.Fatalf("secret replacement %d %s", replaced.Code, replaced.Body.String())
	}
	after, err := restarted.ForJob(ctx, closed.JobID)
	if err != nil || after["TOKEN"] != "newdeploymenttoken" {
		t.Fatal("replacement unavailable to protected job")
	}
	var auditCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE target = $1 AND action IN
		('variables.create', 'variables.update', 'variables.replace_value')`, project+"/"+secretID).Scan(&auditCount); err != nil || auditCount != 3 {
		t.Fatalf("audit count %d, error %v", auditCount, err)
	}

	createdUser := call(t, handler, http.MethodPost, "/api/v1/users", map[string]string{
		"username": "hopper", "email": "hopper@example.com", "display_name": "Hopper", "platform_role": "member",
	}, []http.Cookie{session, csrfCookie}, csrf)
	var member struct {
		TemporaryPassword string `json:"temporary_password"`
	}
	if err := json.Unmarshal(createdUser.Body.Bytes(), &member); err != nil || createdUser.Code != http.StatusCreated {
		t.Fatalf("user %d %s", createdUser.Code, createdUser.Body.String())
	}
	if added := call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/members", map[string]string{"username": "hopper", "role": "member"}, []http.Cookie{session, csrfCookie}, csrf); added.Code != http.StatusNoContent {
		t.Fatalf("member %d %s", added.Code, added.Body.String())
	}
	if granted := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/members", map[string]string{"username": "hopper", "role": "read"}, []http.Cookie{session, csrfCookie}, csrf); granted.Code != http.StatusNoContent {
		t.Fatalf("grant %d %s", granted.Code, granted.Body.String())
	}
	login := call(t, handler, http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "hopper", "password": member.TemporaryPassword}, []http.Cookie{csrfCookie}, csrf)
	reader := cookieNamed(t, login, "aflow_session")
	denied := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/variables", map[string]any{"name": "OTHER", "value": "nope", "protected": false}, []http.Cookie{reader, csrfCookie}, csrf)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("reader %d %s", denied.Code, denied.Body.String())
	}
	for method, path := range map[string]string{http.MethodPatch: base + secretID, http.MethodPut: base + secretID + "/value"} {
		body := map[string]string{"description": "denied"}
		if method == http.MethodPut {
			body = map[string]string{"value": "deniedvalue"}
		}
		if result := call(t, handler, method, path, body, []http.Cookie{reader, csrfCookie}, csrf); result.Code != http.StatusForbidden {
			t.Fatalf("reader %s: %d", method, result.Code)
		}
	}
	foreign := call(t, handler, http.MethodGet, "/api/v1/projects/"+uuid.NewString()+"/variables", nil, []http.Cookie{reader})
	if foreign.Code != http.StatusNotFound || strings.Contains(foreign.Body.String(), "supersecretvalue") {
		t.Fatalf("foreign %d %s", foreign.Code, foreign.Body.String())
	}
}
