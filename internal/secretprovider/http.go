package secretprovider

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/features"
	"aproximity.dev/flow/internal/platform/httpx"
)

// Handler serves provider management APIs.
type Handler struct {
	Store *Store
	Log   *slog.Logger
}

// Mount registers provider routes.
func (h *Handler) Mount(r chi.Router) {
	r.Group(func(protected chi.Router) {
		protected.Use(h.requireSession)
		protected.Get("/secret-provider-types", h.types)
		protected.Get("/admin/secret-provider-network-policy", h.getPolicy)
		protected.Get("/organizations/{id}/secret-providers", h.list)
		protected.Get("/secret-providers/{id}", h.get)
		protected.Get("/secret-providers/{id}/mappings", h.listMappings)
		protected.Get("/secret-providers/{id}/external-projects", h.externalProjects)
		protected.Get("/admin/secret-provider-metrics", h.metrics)
		protected.Get("/projects/{id}/secret-provider-mappings", h.projectMappings)
		protected.Get("/projects/{id}/secret-provider-mappings/{mappingID}/browse", h.browse)
		protected.Group(func(write chi.Router) {
			write.Use(h.requireCSRF)
			write.Put("/admin/secret-provider-network-policy", h.setPolicy)
			write.Post("/organizations/{id}/secret-providers", h.create)
			write.Patch("/secret-providers/{id}", h.update)
			write.Post("/secret-providers/{id}/test", h.test)
			write.Post("/secret-providers/{id}/rotate", h.rotate)
			write.Post("/secret-providers/{id}/rotate/activate", h.activate)
			write.Post("/secret-providers/{id}/disable", h.disable)
			write.Post("/secret-providers/{id}/enable", h.enable)
			write.Post("/secret-providers/{id}/delete", h.remove)
			write.Put("/secret-providers/{id}/mappings", h.putMapping)
			write.Post("/secret-provider-mappings/{id}/delete", h.deleteMapping)
			write.Post("/projects/{id}/secret-bindings/validate", h.validate)
		})
	})
}

func (h *Handler) types(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": h.Store.registry().Types()})
}

func (h *Handler) getPolicy(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	if err := h.Store.requirePlatformAdmin(r.Context(), actor); err != nil {
		h.fail(w, r, err)
		return
	}
	policy, err := h.Store.Policy(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, policy)
}

func (h *Handler) setPolicy(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	var body NetworkPolicy
	if !readJSON(w, r, &body) {
		return
	}
	policy, err := h.Store.SetPolicy(r.Context(), actor, body, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, policy)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	items, err := h.Store.List(r.Context(), actor, orgID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	item, err := h.Store.Get(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Name         string       `json:"name"`
		Description  string       `json:"description"`
		ProviderType string       `json:"provider_type"`
		PublicConfig PublicConfig `json:"public_config"`
		ClientSecret string       `json:"client_secret"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.ProviderType == "" {
		body.ProviderType = TypeInfisical
	}
	item, err := h.Store.Create(r.Context(), actor, orgID, body.Name, body.Description, body.ProviderType, body.PublicConfig, Credentials{ClientSecret: body.ClientSecret}, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Name         *string       `json:"name"`
		Description  *string       `json:"description"`
		PublicConfig *PublicConfig `json:"public_config"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	item, err := h.Store.Update(r.Context(), actor, id, body.Name, body.Description, body.PublicConfig, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) test(w http.ResponseWriter, r *http.Request) {
	h.action(w, r, func(actor, id uuid.UUID) (any, error) {
		var body struct {
			Pending bool `json:"pending"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
		return h.Store.TestConnection(r.Context(), actor, id, body.Pending, httpx.RequestID(r.Context()))
	})
}

func (h *Handler) rotate(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		PublicConfig *PublicConfig `json:"public_config"`
		ClientSecret string        `json:"client_secret"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	item, err := h.Store.StageRotation(r.Context(), actor, id, body.PublicConfig, Credentials{ClientSecret: body.ClientSecret}, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) activate(w http.ResponseWriter, r *http.Request) {
	h.action(w, r, func(actor, id uuid.UUID) (any, error) {
		return h.Store.ActivateRotation(r.Context(), actor, id, httpx.RequestID(r.Context()))
	})
}

func (h *Handler) disable(w http.ResponseWriter, r *http.Request) {
	h.action(w, r, func(actor, id uuid.UUID) (any, error) {
		return h.Store.SetEnabled(r.Context(), actor, id, false, httpx.RequestID(r.Context()))
	})
}

func (h *Handler) enable(w http.ResponseWriter, r *http.Request) {
	h.action(w, r, func(actor, id uuid.UUID) (any, error) {
		return h.Store.SetEnabled(r.Context(), actor, id, true, httpx.RequestID(r.Context()))
	})
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := h.Store.Delete(r.Context(), actor, id, httpx.RequestID(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) metrics(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	if err := h.Store.requirePlatformAdmin(r.Context(), actor); err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.Store.Metrics.Snapshot())
}

func (h *Handler) externalProjects(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	items, err := h.Store.ListExternalProjects(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) listMappings(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	items, err := h.Store.ListMappings(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) putMapping(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		ProjectID           uuid.UUID `json:"project_id"`
		ExternalProjectID   string    `json:"external_project_id"`
		AllowedEnvironments []string  `json:"allowed_environments"`
		AllowedPathPrefixes []string  `json:"allowed_path_prefixes"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	item, err := h.Store.PutMapping(r.Context(), actor, id, body.ProjectID, body.ExternalProjectID, body.AllowedEnvironments, body.AllowedPathPrefixes, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteMapping(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := h.Store.DeleteMapping(r.Context(), actor, id, httpx.RequestID(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) projectMappings(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	items, err := h.Store.ListProjectMappings(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) browse(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	projectID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	mappingID, ok := pathID(w, r, "mappingID")
	if !ok {
		return
	}
	out, err := h.Store.Browse(r.Context(), actor, projectID, mappingID, r.URL.Query().Get("environment"), r.URL.Query().Get("path"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) validate(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	projectID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		ProviderID  uuid.UUID `json:"provider_id"`
		MappingID   uuid.UUID `json:"mapping_id"`
		Environment string    `json:"environment"`
		Path        string    `json:"path"`
		Key         string    `json:"key"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	err := h.Store.ValidateReference(r.Context(), actor, projectID, Binding{ProviderID: body.ProviderID, MappingID: body.MappingID, Environment: body.Environment, Path: body.Path, Key: body.Key})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"valid": true})
}

func (h *Handler) action(w http.ResponseWriter, r *http.Request, fn func(uuid.UUID, uuid.UUID) (any, error)) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	item, err := fn(actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) gate(w http.ResponseWriter, r *http.Request) bool {
	if features.Enabled("secret.providers") {
		return true
	}
	httpx.NotFound(w, r)
	return false
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var typed *Error
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, identity.ErrNotFound):
		httpx.NotFound(w, r)
	case errors.Is(err, ErrForbidden), errors.Is(err, identity.ErrForbidden):
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You do not have permission for this action.")
	case errors.Is(err, ErrInUse):
		httpx.WriteError(w, r, http.StatusConflict, "provider_in_use", PublicMessage(err))
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, r, http.StatusConflict, "conflict", "That provider already exists.")
	case errors.Is(err, ErrInvalid):
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
	case errors.Is(err, ErrUnavailable):
		httpx.WriteError(w, r, http.StatusServiceUnavailable, "unavailable", "Secret provider credentials are not configured.")
	case errors.As(err, &typed):
		status := http.StatusBadGateway
		switch typed.Category {
		case CategoryInvalidConfig, CategoryMapping, CategoryNetwork:
			status = http.StatusBadRequest
		case CategoryAuthFailed, CategoryPermissionDenied:
			status = http.StatusForbidden
		case CategoryNotFound:
			status = http.StatusNotFound
		case CategoryRateLimited:
			status = http.StatusTooManyRequests
		case CategoryTimeout, CategoryUnavailable:
			status = http.StatusServiceUnavailable
		case CategoryDisabled:
			status = http.StatusConflict
		}
		httpx.WriteError(w, r, status, string(typed.Category), PublicMessage(err))
	default:
		if h.Log != nil {
			h.Log.Error("secretprovider", "request_id", httpx.RequestID(r.Context()), "error", err.Error())
		}
		httpx.WriteError(w, r, http.StatusInternalServerError, "internal_error", "The server could not complete the request.")
	}
}

func (h *Handler) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := h.actor(w, r); !ok {
			return
		}
		next.ServeHTTP(w, r)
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

func pathID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
		return uuid.Nil, false
	}
	return id, true
}

func readJSON(w http.ResponseWriter, r *http.Request, dest any) bool {
	defer r.Body.Close()
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10))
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
