package features

import (
	"net/http"

	"aproximity.dev/flow/internal/platform/httpx"
)

// Handler serves the capability catalog.
type Handler struct{ StateStorageEnabled bool }

// List serves GET /api/v1/features.
func (h Handler) List(w http.ResponseWriter, r *http.Request) {
	items := Catalog()
	for i := range items {
		if items[i].ID == "infrastructure.states" {
			items[i].Enabled = h.StateStorageEnabled
		}
	}
	httpx.WriteJSON(w, http.StatusOK, List{Items: items})
}
