package server

import (
	"net"
	"net/http"
	"net/netip"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/httpx"
	"aproximity.dev/flow/internal/runnerauth"
)

func runnerProtocol(cfg config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !cfg.RunnerAllowHTTP && !runnerTLS(r, cfg.TrustedProxies) {
				httpx.WriteError(w, r, http.StatusForbidden, "tls_required", "The runner endpoint requires HTTPS.")
				return
			}
			if raw := r.Header.Get(runnerauth.SessionHeader); raw != "" {
				session, err := uuid.Parse(raw)
				if err != nil || session == uuid.Nil {
					httpx.WriteError(w, r, http.StatusBadRequest, "invalid_session", "The runner session is not valid.")
					return
				}
				r = r.WithContext(runnerauth.WithSession(r.Context(), session))
			}
			next.ServeHTTP(w, r)
		})
	}
}

func runnerTLS(r *http.Request, proxies []netip.Prefix) bool {
	if r.TLS != nil {
		return true
	}
	if len(r.Header.Values("X-Forwarded-Proto")) != 1 || r.Header.Get("X-Forwarded-Proto") != "https" {
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	for _, proxy := range proxies {
		if proxy.Contains(addr.Unmap()) {
			return true
		}
	}
	return false
}
