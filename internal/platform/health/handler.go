package health

import (
	"net/http"

	"aproximity.dev/flow/internal/platform/httpx"
)

// Handler serves the probe endpoints.
type Handler struct {
	Service Service
}

// Liveness serves GET /healthz.
func (h Handler) Liveness(w http.ResponseWriter, r *http.Request) {
	body := h.Service.Live()
	status := http.StatusOK
	if !body.Live {
		status = http.StatusServiceUnavailable
	}
	httpx.WriteJSON(w, status, body)
}

// Readiness serves GET /readyz.
func (h Handler) Readiness(w http.ResponseWriter, r *http.Request) {
	body := h.Service.Ready(r.Context())
	status := http.StatusOK
	if !body.Ready {
		status = http.StatusServiceUnavailable
	}
	httpx.WriteJSON(w, status, body)
}
