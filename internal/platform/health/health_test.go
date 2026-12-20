package health

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeStore struct {
	pingErr  error
	phase    string
	phaseErr error
}

func (f fakeStore) Ping(context.Context) error { return f.pingErr }

func (f fakeStore) SchemaPhase(context.Context) (string, error) {
	return f.phase, f.phaseErr
}

func TestLiveAndReady(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	draining := false
	svc := Service{
		Store:    fakeStore{phase: "00"},
		Version:  "test",
		Now:      func() time.Time { return now },
		Timeout:  time.Second,
		Draining: func() bool { return draining },
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	h := Handler{Service: svc}

	live := httptest.NewRecorder()
	h.Liveness(live, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if live.Code != http.StatusOK || !strings.Contains(live.Body.String(), `"live":true`) {
		t.Fatalf("live %d %s", live.Code, live.Body.String())
	}

	ready := httptest.NewRecorder()
	h.Readiness(ready, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if ready.Code != http.StatusOK {
		t.Fatalf("ready %d %s", ready.Code, ready.Body.String())
	}
	var body Readiness
	if err := json.Unmarshal(ready.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.Ready || body.Checks.Schema.Phase != "00" || body.Checks.Database.Status != CheckUp {
		t.Fatalf("%+v", body)
	}
	assertAllowlist(t, ready.Body.Bytes())

	draining = true
	down := httptest.NewRecorder()
	h.Readiness(down, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if down.Code != http.StatusServiceUnavailable || strings.Contains(down.Body.String(), `"ready":true`) {
		t.Fatalf("draining %d %s", down.Code, down.Body.String())
	}
	stopped := httptest.NewRecorder()
	h.Liveness(stopped, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if stopped.Code != http.StatusServiceUnavailable || !strings.Contains(stopped.Body.String(), `"status":"draining"`) {
		t.Fatalf("liveness drain %d %s", stopped.Code, stopped.Body.String())
	}
}

func TestLiveReportsSourceURL(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	h := Handler{Service: Service{
		Version:   "0.3.2",
		SourceURL: "https://github.com/spektrium/Aproximity-Flow/commit/0123456789abcdef0123456789abcdef01234567",
		Now:       func() time.Time { return now },
	}}
	live := httptest.NewRecorder()
	h.Liveness(live, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if live.Code != http.StatusOK || !strings.Contains(live.Body.String(), `"source_url":"https://github.com/spektrium/Aproximity-Flow/commit/0123456789abcdef0123456789abcdef01234567"`) {
		t.Fatalf("live %d %s", live.Code, live.Body.String())
	}
}

func TestReadyHidesDatabaseErrors(t *testing.T) {
	svc := Service{
		Store:   fakeStore{pingErr: errors.New("password authentication failed for user secret-user")},
		Version: "test",
		Timeout: time.Second,
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	res := httptest.NewRecorder()
	Handler{Service: svc}.Readiness(res, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d", res.Code)
	}
	if strings.Contains(res.Body.String(), "secret-user") || strings.Contains(res.Body.String(), "password") {
		t.Fatalf("leaked: %s", res.Body.String())
	}
	var body Readiness
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Checks.Database.Status != CheckDown || body.Checks.Schema.Status != CheckDown {
		t.Fatalf("%+v", body)
	}
}

func TestSchemaMissingIsNotReady(t *testing.T) {
	svc := Service{
		Store:   fakeStore{phaseErr: errors.New(`relation "platform_meta" does not exist`)},
		Version: "test",
		Timeout: time.Second,
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	res := httptest.NewRecorder()
	Handler{Service: svc}.Readiness(res, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d", res.Code)
	}
	if strings.Contains(res.Body.String(), "platform_meta") {
		t.Fatalf("sql leaked: %s", res.Body.String())
	}
	var body Readiness
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Checks.Database.Status != CheckUp || body.Checks.Schema.Status != CheckDown {
		t.Fatalf("%+v", body)
	}
}

func assertAllowlist(t *testing.T, raw []byte) {
	t.Helper()
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	banned := map[string]struct{}{
		"install_id": {}, "password": {}, "database_url": {}, "secret": {}, "token": {}, "dsn": {},
	}
	var walk func(any)
	walk = func(v any) {
		switch typed := v.(type) {
		case map[string]any:
			for key, child := range typed {
				if _, ok := banned[key]; ok {
					t.Fatalf("banned key %s", key)
				}
				walk(child)
			}
		case []any:
			for _, child := range typed {
				walk(child)
			}
		}
	}
	walk(decoded)
}

type versionStore struct {
	fakeStore
	version int64
	err     error
}

func (v versionStore) SchemaVersion(context.Context) (int64, error) { return v.version, v.err }

func TestReadyRequiresExactReadableSchema(t *testing.T) {
	for _, tc := range []struct {
		version   int64
		err       error
		migration string
	}{
		{32, nil, "behind"}, {33, nil, "current"}, {34, nil, "ahead"}, {0, errors.New("unavailable"), ""},
	} {
		svc := Service{Store: versionStore{fakeStore{phase: "00"}, tc.version, tc.err}, RequiredSchema: 33}
		r := svc.Ready(t.Context())
		if r.Ready != (tc.migration == "current") || r.Checks.Schema.Migration != tc.migration {
			t.Fatalf("%v: %+v", tc, r)
		}
	}
}
