//go:build integration

package integration

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"aproximity.dev/flow/internal/artifacts"
	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/platform/health"
	"aproximity.dev/flow/internal/server"
)

func TestArtifactsStayInProjectAndIncludesStayPinned(t *testing.T) {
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
	root, err := artifacts.OpenDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	accounts, err := identity.NewService(pool, "local-bootstrap-token-1", time.Hour, 2*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	queue := &engine.Store{Pool: pool, Accounts: accounts}
	blobs := &artifacts.Store{Pool: pool, Accounts: accounts, Root: root, Keep: time.Hour}
	handler := server.NewHandler(server.Options{
		Config:    config.Config{Environment: config.EnvDevelopment, RunnerAllowHTTP: true, ReadyTimeout: time.Second},
		Logger:    log,
		Store:     health.NewPGStore(pool),
		Identity:  &identity.Handler{Service: accounts, Log: log},
		Compiler:  &compiler.Handler{Store: &compiler.Store{Pool: pool, Accounts: accounts}, Log: log},
		Engine:    &engine.Handler{Store: queue, Log: log},
		Artifacts: &artifacts.Handler{Store: blobs, Log: log},
	})
	csrf, csrfCookie := csrfToken(t, handler)
	session := bootstrapAdmin(t, handler, csrf, csrfCookie)
	actor := userFrom(t, handler, session)
	org := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations", map[string]string{"name": "Platform"}, []http.Cookie{session, csrfCookie}, csrf))
	project := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/projects", map[string]string{"name": "flow"}, []http.Cookie{session, csrfCookie}, csrf))
	other := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/projects", map[string]string{"name": "other"}, []http.Cookie{session, csrfCookie}, csrf))
	base := "version: 1\nstages: [build]\ndefaults:\n  image: alpine:3.22\njobs:\n  compile:\n    stage: build\n    steps: [{run: echo compile}]\n"
	saved := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipeline", map[string]string{"source": base}, []http.Cookie{session, csrfCookie}, csrf)
	var pinned struct {
		Snapshot struct {
			Digest string `json:"digest"`
		} `json:"snapshot"`
	}
	if err := json.Unmarshal(saved.Body.Bytes(), &pinned); err != nil || saved.Code != http.StatusCreated || len(pinned.Snapshot.Digest) != 64 {
		t.Fatalf("template %d %s", saved.Code, saved.Body.String())
	}
	parent := "version: 1\ninclude: [" + pinned.Snapshot.Digest + "]\nstages: [test]\ndefaults:\n  image: alpine:3.22\njobs:\n  check:\n    stage: test\n    artifacts:\n      paths: [out/result.txt]\n    steps: [{run: echo check}]\n"
	included := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipeline", map[string]string{"source": parent}, []http.Cookie{session, csrfCookie}, csrf)
	if included.Code != http.StatusCreated || !strings.Contains(included.Body.String(), "compile") || !strings.Contains(included.Body.String(), "check") {
		t.Fatalf("include %d %s", included.Code, included.Body.String())
	}
	if branch := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipeline", map[string]string{"source": "version: 1\ninclude: [main]\nstages: [build]\njobs: {}\n"}, []http.Cookie{session, csrfCookie}, csrf); branch.Code != http.StatusBadRequest {
		t.Fatalf("branch %d %s", branch.Code, branch.Body.String())
	}
	if foreign := call(t, handler, http.MethodPost, "/api/v1/projects/"+other+"/pipeline", map[string]string{"source": parent}, []http.Cookie{session, csrfCookie}, csrf); foreign.Code != http.StatusBadRequest {
		t.Fatalf("cross include %d %s", foreign.Code, foreign.Body.String())
	}
	packed := "version: 1\nstages: [build]\ndefaults:\n  image: alpine:3.22\njobs:\n  pack:\n    stage: build\n    artifacts:\n      paths: [out/result.txt, out/evil.zip]\n    steps: [{run: echo pack}]\n"
	if saved := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipeline", map[string]string{"source": packed}, []http.Cookie{session, csrfCookie}, csrf); saved.Code != http.StatusCreated {
		t.Fatalf("pack %d %s", saved.Code, saved.Body.String())
	}

	if _, _, err := queue.CreateRun(ctx, actor, mustParse(t, project), "", "test", engine.RunMeta{}); err != nil {
		t.Fatal(err)
	}
	_, enrollment, _, err := queue.CreateEnrollment(ctx, actor, mustParse(t, org), "slot", nil, 1, false, "test")
	if err != nil {
		t.Fatal(err)
	}
	credential, _, err := queue.Enroll(ctx, enrollment, "dev", 1)
	if err != nil {
		t.Fatal(err)
	}
	grant, err := queue.Acquire(ctx, credential)
	if err != nil || grant == nil {
		t.Fatal(err)
	}
	body := []byte("hello artifact")
	sum := sha256.Sum256(body)
	digest := hex.EncodeToString(sum[:])
	uploaded := uploadArtifact(t, handler, credential, grant.AttemptID.String(), grant.FencingEpoch, "out/result.txt", digest, body)
	if uploaded.Code != http.StatusCreated || strings.Contains(uploaded.Body.String(), "hello artifact") {
		t.Fatalf("upload %d %s", uploaded.Code, uploaded.Body.String())
	}
	var file struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(uploaded.Body.Bytes(), &file); err != nil || file.ID == "" {
		t.Fatal(uploaded.Body.String())
	}
	again := uploadArtifact(t, handler, credential, grant.AttemptID.String(), grant.FencingEpoch, "out/result.txt", digest, body)
	if again.Code != http.StatusCreated {
		t.Fatalf("replay %d %s", again.Code, again.Body.String())
	}
	escaped := uploadArtifact(t, handler, credential, grant.AttemptID.String(), grant.FencingEpoch, "../secret", digest, body)
	if escaped.Code != http.StatusBadRequest {
		t.Fatalf("traversal %d %s", escaped.Code, escaped.Body.String())
	}
	slip := zipSlip()
	slipSum := sha256.Sum256(slip)
	badZip := uploadArtifact(t, handler, credential, grant.AttemptID.String(), grant.FencingEpoch, "out/evil.zip", hex.EncodeToString(slipSum[:]), slip)
	if badZip.Code != http.StatusBadRequest {
		t.Fatalf("zip %d %s", badZip.Code, badZip.Body.String())
	}
	downloaded := call(t, handler, http.MethodGet, "/api/v1/artifacts/"+file.ID, nil, []http.Cookie{session})
	if downloaded.Code != http.StatusOK || downloaded.Body.String() != "hello artifact" {
		t.Fatalf("download %d %s", downloaded.Code, downloaded.Body.String())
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
	login := call(t, handler, http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "hopper", "password": member.TemporaryPassword}, []http.Cookie{csrfCookie}, csrf)
	reader := cookieNamed(t, login, "aflow_session")
	if outsider := call(t, handler, http.MethodGet, "/api/v1/artifacts/"+file.ID, nil, []http.Cookie{reader}); outsider.Code != http.StatusNotFound {
		t.Fatalf("cross project %d %s", outsider.Code, outsider.Body.String())
	}
	cacheBody := []byte("cache-bytes")
	cacheSum := sha256.Sum256(cacheBody)
	cacheDigest := hex.EncodeToString(cacheSum[:])
	if stored := call(t, handler, http.MethodPut, "/api/v1/projects/"+project+"/caches/modules", map[string]string{"sha256": cacheDigest, "data": base64.StdEncoding.EncodeToString(cacheBody)}, []http.Cookie{session, csrfCookie}, csrf); stored.Code != http.StatusNoContent {
		t.Fatalf("cache %d %s", stored.Code, stored.Body.String())
	}
	if isolated := call(t, handler, http.MethodGet, "/api/v1/projects/"+other+"/caches/modules", nil, []http.Cookie{session}); isolated.Code != http.StatusNotFound {
		t.Fatalf("cache isolation %d %s", isolated.Code, isolated.Body.String())
	}
	if _, err := pool.Exec(ctx, `UPDATE artifacts SET expires_at = $2 WHERE id = $1`, file.ID, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := blobs.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if listed := call(t, handler, http.MethodGet, "/api/v1/projects/"+project+"/artifacts", nil, []http.Cookie{session}); listed.Code != http.StatusOK || strings.Contains(listed.Body.String(), "result.txt") {
		t.Fatalf("retained %d %s", listed.Code, listed.Body.String())
	}
	if gone := call(t, handler, http.MethodGet, "/api/v1/artifacts/"+file.ID, nil, []http.Cookie{session}); gone.Code != http.StatusNotFound {
		t.Fatalf("expired %d", gone.Code)
	}
}

func uploadArtifact(t *testing.T, handler http.Handler, token, attempt string, epoch int64, path, sum string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"attempt_id": attempt, "fencing_epoch": epoch, "path": path, "sha256": sum,
		"data": base64.StdEncoding.EncodeToString(body),
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/runner/v1/artifacts", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	return res
}

func zipSlip() []byte {
	var raw bytes.Buffer
	writer := zip.NewWriter(&raw)
	entry, err := writer.Create("../secret")
	if err != nil {
		panic(err)
	}
	_, _ = entry.Write([]byte("nope"))
	_ = writer.Close()
	return raw.Bytes()
}
