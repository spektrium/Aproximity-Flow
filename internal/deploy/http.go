package deploy

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/httpx"
)

// Handler serves environment, approval, lock, and trust routes.
type Handler struct {
	Store  *Service
	Log    *slog.Logger
	Launch func(ctx context.Context, actor, environmentID, deploymentID uuid.UUID, requestID string) (uuid.UUID, error)
}

// Mount registers the deployment routes.
func (h *Handler) Mount(r chi.Router) {
	r.Group(func(protected chi.Router) {
		protected.Use(h.requireSession)
		protected.Get("/projects/{id}/environments", h.list)
		protected.Get("/projects/{id}/approvals", h.approvals)
		protected.Get("/projects/{id}/locks", h.locks)
		protected.Get("/environments/{id}", h.get)
		protected.Get("/environments/{id}/access", h.access)
		protected.Get("/environments/{id}/variables", h.variables)
		protected.Get("/environments/{id}/deployments", h.deployments)
		protected.Get("/jobs/{id}/context", h.context)
		protected.Get("/organizations/{id}/network-profiles", h.profiles)
		protected.Get("/instance/trust", h.trust)
		protected.Group(func(write chi.Router) {
			write.Use(h.requireCSRF)
			write.Post("/projects/{id}/environments", h.create)
			write.Patch("/environments/{id}", h.update)
			write.Post("/environments/{id}/archive", h.archive)
			write.Put("/environments/{id}/access", h.setAccess)
			write.Put("/environments/{id}/variables", h.putVariable)
			write.Post("/environments/{id}/rollback", h.rollback)
			write.Post("/approvals/{id}", h.decide)
			write.Post("/locks/{id}/release", h.release)
			write.Put("/organizations/{id}/network-profiles/{name}", h.setProfile)
			write.Put("/instance/trust", h.putTrust)
		})
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	actor, projectID, ok := h.actorProject(w, r)
	if !ok {
		return
	}
	items, err := h.Store.ListEnvironments(r.Context(), actor, projectID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	actor, projectID, ok := h.actorProject(w, r)
	if !ok {
		return
	}
	var body Environment
	if !readJSON(w, r, &body) {
		return
	}
	item, err := h.Store.CreateEnvironment(r.Context(), actor, projectID, body, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"environment": item})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.actorID(w, r, "id")
	if !ok {
		return
	}
	item, err := h.Store.visibleEnvironment(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"environment": item.Environment})
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.actorID(w, r, "id")
	if !ok {
		return
	}
	var body Environment
	if !readJSON(w, r, &body) {
		return
	}
	item, err := h.Store.UpdateEnvironment(r.Context(), actor, id, body, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"environment": item})
}

func (h *Handler) archive(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.actorID(w, r, "id")
	if !ok {
		return
	}
	if err := h.Store.ArchiveEnvironment(r.Context(), actor, id, httpx.RequestID(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) access(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.actorID(w, r, "id")
	if !ok {
		return
	}
	items, err := h.Store.ListAccess(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) setAccess(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.actorID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Items []Access `json:"items"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := h.Store.SetAccess(r.Context(), actor, id, body.Items, httpx.RequestID(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) variables(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.actorID(w, r, "id")
	if !ok {
		return
	}
	items, err := h.Store.ListVariables(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) putVariable(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.actorID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Name      string `json:"name"`
		Value     string `json:"value"`
		Protected bool   `json:"protected"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := h.Store.PutVariable(r.Context(), actor, id, body.Name, body.Value, body.Protected, httpx.RequestID(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) deployments(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.actorID(w, r, "id")
	if !ok {
		return
	}
	items, err := h.Store.ListDeployments(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) rollback(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.actorID(w, r, "id")
	if !ok {
		return
	}
	if h.Launch == nil {
		httpx.WriteError(w, r, http.StatusServiceUnavailable, "unavailable", "Rollback is not available.")
		return
	}
	var body struct {
		DeploymentID uuid.UUID `json:"deployment_id"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	runID, err := h.Launch(r.Context(), actor, id, body.DeploymentID, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"pipeline_id": runID})
}

func (h *Handler) approvals(w http.ResponseWriter, r *http.Request) {
	actor, projectID, ok := h.actorProject(w, r)
	if !ok {
		return
	}
	items, err := h.Store.ListApprovals(r.Context(), actor, projectID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) decide(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.actorID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Decision string `json:"decision"`
		Comment  string `json:"comment"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := h.Store.DecideApproval(r.Context(), actor, id, body.Decision, body.Comment, httpx.RequestID(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) locks(w http.ResponseWriter, r *http.Request) {
	actor, projectID, ok := h.actorProject(w, r)
	if !ok {
		return
	}
	items, err := h.Store.ListLocks(r.Context(), actor, projectID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) release(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.actorID(w, r, "id")
	if !ok {
		return
	}
	if err := h.Store.ForceRelease(r.Context(), actor, id, httpx.RequestID(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) context(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.actorID(w, r, "id")
	if !ok {
		return
	}
	item, err := h.Store.JobContext(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) profiles(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.actorID(w, r, "id")
	if !ok {
		return
	}
	items, err := h.Store.ListProfiles(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) setProfile(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.actorID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := h.Store.SetProfile(r.Context(), actor, id, chi.URLParam(r, "name"), body.Enabled, httpx.RequestID(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) trust(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	item, err := h.Store.GetTrust(r.Context(), actor)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) putTrust(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	var body Trust
	if !readJSON(w, r, &body) {
		return
	}
	if err := h.Store.PutTrust(r.Context(), actor, body, httpx.RequestID(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, identity.ErrNotFound):
		httpx.WriteError(w, r, http.StatusNotFound, "not_found", "The resource was not found.")
	case errors.Is(err, ErrForbidden), errors.Is(err, identity.ErrForbidden):
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You do not have permission for this action.")
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, r, http.StatusConflict, "conflict", "The resource changed or already exists.")
	case errors.Is(err, ErrRevoked):
		httpx.WriteError(w, r, http.StatusConflict, "revoked", "The deployment policy no longer allows this action.")
	case errors.Is(err, ErrInvalid):
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
	default:
		if h.Log != nil {
			h.Log.Error("deployment request failed", "error", err.Error(), "request_id", httpx.RequestID(r.Context()))
		}
		httpx.WriteError(w, r, http.StatusInternalServerError, "internal", "The request could not be completed.")
	}
}

func (h *Handler) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := h.actor(w, r); ok {
			next.ServeHTTP(w, r)
		}
	})
}

func (h *Handler) requireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(identity.CSRFCookie)
		if err != nil || cookie.Value == "" || cookie.Value != r.Header.Get("X-CSRF-Token") {
			httpx.WriteError(w, r, http.StatusForbidden, "csrf", "The request could not be verified.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) actor(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	cookie, err := r.Cookie(identity.SessionCookie)
	if err != nil || cookie.Value == "" {
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
		return uuid.Nil, false
	}
	user, _, err := h.Store.Accounts.LookupSession(r.Context(), cookie.Value)
	if err != nil {
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
		return uuid.Nil, false
	}
	return user.ID, true
}

func (h *Handler) actorProject(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	actor, ok := h.actor(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
		return uuid.Nil, uuid.Nil, false
	}
	return actor, id, true
}

func (h *Handler) actorID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, uuid.UUID, bool) {
	actor, ok := h.actor(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
		return uuid.Nil, uuid.Nil, false
	}
	return actor, id, true
}

func readJSON(w http.ResponseWriter, r *http.Request, dest any) bool {
	defer r.Body.Close()
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dest); err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
		return false
	}
	return true
}
