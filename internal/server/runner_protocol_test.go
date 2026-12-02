package server

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/runnerauth"
)

func TestRunnerProtocolOnlyTrustsConfiguredProxy(t *testing.T) {
	cfg := config.Config{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/28")}}
	id := uuid.New()
	h := runnerProtocol(cfg)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if runnerauth.Session(r.Context()) != id {
			t.Fatal("validated session not propagated")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, x := range []struct {
		address, proto, session string
		want                    int
	}{
		{"192.0.2.2:3000", "https", id.String(), 204},
		{"198.51.100.30:3000", "https", id.String(), 403},
		{"192.0.2.2:3000", "https,http", id.String(), 403},
		{"192.0.2.2:3000", "https", "invalid", 400},
	} {
		r := httptest.NewRequest(http.MethodPost, "/runner/v1/heartbeat", nil)
		r.RemoteAddr = x.address
		r.Header.Set("X-Forwarded-Proto", x.proto)
		r.Header.Set(runnerauth.SessionHeader, x.session)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != x.want {
			t.Fatalf("address=%s proto=%q: got %d want %d", x.address, x.proto, w.Code, x.want)
		}
	}
}
