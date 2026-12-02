package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestIDAcceptedOrReplaced(t *testing.T) {
	handler := RequestIDMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]string{"request_id": RequestID(r.Context())})
	}))

	t.Run("accepted", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Request-ID", "req_123.ok")
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Header().Get("X-Request-ID") != "req_123.ok" {
			t.Fatalf("header %s", res.Header().Get("X-Request-ID"))
		}
	})

	t.Run("rejected", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Request-ID", "bad id with spaces")
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		got := res.Header().Get("X-Request-ID")
		if got == "" || got == "bad id with spaces" || strings.Contains(got, " ") {
			t.Fatalf("header %q", got)
		}
	})
}

func TestErrorEnvelope(t *testing.T) {
	handler := RequestIDMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, r, http.StatusNotFound, "not_found", "The requested resource does not exist.")
	}))
	req := httptest.NewRequest(http.MethodGet, "/missing", nil)
	req.Header.Set("X-Request-ID", "abc-123")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)

	var body ErrorBody
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != "not_found" || body.RequestID != "abc-123" || body.Message == "" {
		t.Fatalf("%+v", body)
	}
	if strings.Contains(res.Body.String(), "field_errors") {
		t.Fatalf("empty field errors should be omitted: %s", res.Body.String())
	}
}

func TestRecoverHidesPanic(t *testing.T) {
	handler := Recover(nil)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("secret-db-password")
	}))
	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusInternalServerError {
		t.Fatalf("status %d", res.Code)
	}
	if strings.Contains(res.Body.String(), "secret-db-password") {
		t.Fatalf("panic leaked: %s", res.Body.String())
	}
	var body ErrorBody
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != "internal_error" {
		t.Fatalf("%+v", body)
	}
}

func TestSecurityHeaders(t *testing.T) {
	handler := SecurityHeaders(true)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/", nil))
	for _, key := range []string{
		"X-Content-Type-Options",
		"X-Frame-Options",
		"Content-Security-Policy",
		"Strict-Transport-Security",
	} {
		if res.Header().Get(key) == "" {
			t.Fatalf("missing %s", key)
		}
	}
	if strings.Contains(res.Header().Get("Content-Security-Policy"), "unsafe-inline") {
		t.Fatal("csp allows inline")
	}

	dev := httptest.NewRecorder()
	SecurityHeaders(false)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(dev, httptest.NewRequest(http.MethodGet, "/", nil))
	if dev.Header().Get("Strict-Transport-Security") != "" {
		t.Fatal("development sent HSTS")
	}
}
