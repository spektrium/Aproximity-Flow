package features

import (
	"net/http"

	"aproximity.dev/flow/internal/platform/httpx"
)

// Handler serves the capability catalog.
type Handler struct{}

// List serves GET /api/v1/features.
func (Handler) List(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, List{Items: Catalog()})
}
