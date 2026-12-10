package features

import (
	"net/http"

	"aproximity.dev/flow/internal/platform/httpx"
)

// Handler serves the capability catalog.
type Handler struct {
	StateStorageEnabled   bool
	PrivateJobDataEnabled bool
}

// List serves GET /api/v1/features.
func (h Handler) List(w http.ResponseWriter, r *http.Request) {
	items := Catalog()
	for i := range items {
		switch items[i].ID {
		case "infrastructure.states":
			items[i].Enabled = h.StateStorageEnabled
		case "storage.private_job_data":
			items[i].Enabled = h.PrivateJobDataEnabled
		}
	}
	httpx.WriteJSON(w, http.StatusOK, List{Items: items})
}
