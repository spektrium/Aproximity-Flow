package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/httpx"
)

type readyStore struct{}

func (readyStore) Ping(context.Context) error { return nil }

func (readyStore) SchemaPhase(context.Context) (string, error) { return "00", nil }

func TestRoutes(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	handler := NewHandler(Options{
		Config: config.Config{
			Environment:  config.EnvDevelopment,
			ReadyTimeout: time.Second,
		},
		Logger:  log,
		Store:   readyStore{},
		Version: "test",
		Now:     func() time.Time { return now },
		OpenAPI: []byte("openapi: 3.0.3\n"),
	})

	t.Run("health", func(t *testing.T) {
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"live":true`) {
			t.Fatalf("%d %s", res.Code, res.Body.String())
		}
		if res.Header().Get("X-Request-ID") == "" {
			t.Fatal("missing request id")
		}
		if res.Header().Get("Content-Security-Policy") == "" {
			t.Fatal("missing csp")
		}
	})

	t.Run("ready", func(t *testing.T) {
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"phase":"00"`) {
			t.Fatalf("%d %s", res.Code, res.Body.String())
		}
	})

	t.Run("features", func(t *testing.T) {
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/v1/features", nil))
		if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"id":"pipelines"`) {
			t.Fatalf("%d %s", res.Code, res.Body.String())
		}
		if !strings.Contains(res.Body.String(), `"enabled":false`) {
			t.Fatal("expected disabled capabilities")
		}
	})

	t.Run("openapi", func(t *testing.T) {
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/v1/openapi.yaml", nil))
		if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "openapi: 3.0.3") {
			t.Fatalf("%d %s", res.Code, res.Body.String())
		}
		if !strings.Contains(res.Header().Get("Content-Type"), "yaml") {
			t.Fatalf("content type %s", res.Header().Get("Content-Type"))
		}
	})

	t.Run("unknown api", func(t *testing.T) {
		res := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)
		req.Header.Set("X-Request-ID", "req-1")
		handler.ServeHTTP(res, req)
		if res.Code != http.StatusNotFound {
			t.Fatalf("status %d", res.Code)
		}
		var body httpx.ErrorBody
		if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Code != "not_found" || body.RequestID != "req-1" {
			t.Fatalf("%+v", body)
		}
	})

	t.Run("method", func(t *testing.T) {
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest(http.MethodPost, "/healthz", nil))
		if res.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status %d %s", res.Code, res.Body.String())
		}
	})

	t.Run("no web", func(t *testing.T) {
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/", nil))
		if res.Code != http.StatusNotFound {
			t.Fatalf("status %d", res.Code)
		}
	})
}

func TestStaticRoot(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("HOME"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte("JS"), 0o644); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(secret, []byte("SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "escape.txt")
	if err := os.Symlink(secret, link); err != nil {
		t.Logf("symlink skipped: %v", err)
	}

	root, err := OpenWebRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })

	handler := NewHandler(Options{
		Config:  config.Config{Environment: config.EnvDevelopment, ReadyTimeout: time.Second},
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Store:   readyStore{},
		WebRoot: root,
	})

	assertBody := func(method, target string, status int, want string) {
		t.Helper()
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest(method, target, nil))
		if res.Code != status {
			t.Fatalf("%s %s status %d body %s", method, target, res.Code, res.Body.String())
		}
		if want != "" && !strings.Contains(res.Body.String(), want) {
			t.Fatalf("%s %s body %s", method, target, res.Body.String())
		}
		if strings.Contains(res.Body.String(), "SECRET") {
			t.Fatalf("escaped via %s", target)
		}
	}

	assertBody(http.MethodGet, "/", http.StatusOK, "HOME")
	assertBody(http.MethodGet, "/projects/1", http.StatusOK, "HOME")
	assertBody(http.MethodGet, "/assets/app.js", http.StatusOK, "JS")
	for _, ext := range []string{"js", "css", "svg"} {
		assertBody(http.MethodGet, "/assets/missing."+ext, http.StatusNotFound, "not_found")
	}
	assertBody(http.MethodGet, "/../"+filepath.Base(secret), http.StatusNotFound, "not_found")
	assertBody(http.MethodGet, "/../../"+filepath.Base(secret), http.StatusNotFound, "not_found")
	assertBody(http.MethodGet, "/.env", http.StatusNotFound, "not_found")
	if _, err := os.Lstat(link); err == nil {
		assertBody(http.MethodGet, "/escape.txt", http.StatusNotFound, "")
	}
}

func TestBuiltFrontend(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller")
	}
	dir := filepath.Join(filepath.Dir(file), "..", "..", "web", "dist")
	if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
		if os.Getenv("AFLOW_REQUIRE_WEB_BUILD") == "1" {
			t.Fatal(err)
		}
		t.Skip("frontend build is absent")
	}
	root, err := OpenWebRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	handler := NewHandler(Options{
		Config:  config.Config{Environment: config.EnvDevelopment, ReadyTimeout: time.Second},
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Store:   readyStore{},
		WebRoot: root,
	})
	page := httptest.NewRecorder()
	handler.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/", nil))
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Aproximity Flow") {
		t.Fatalf("index %d %s", page.Code, page.Body.String())
	}
	icon := httptest.NewRecorder()
	handler.ServeHTTP(icon, httptest.NewRequest(http.MethodGet, "/favicon.svg", nil))
	if icon.Code != http.StatusOK || icon.Header().Get("Content-Type") != "image/svg+xml" || !strings.Contains(icon.Body.String(), "<svg") {
		t.Fatalf("icon %d %s", icon.Code, icon.Body.String())
	}
}

func TestOpenWebRootMissing(t *testing.T) {
	if _, err := OpenWebRoot(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("expected error")
	}
}
