package variables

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

// Handler serves project variables.
type Handler struct {
	Store *Store
	Log   *slog.Logger
}

// Mount registers the variable routes.
func (h *Handler) Mount(r chi.Router) {
	r.Group(func(protected chi.Router) {
		protected.Use(h.requireSession)
		protected.Get("/projects/{id}/variables", h.list)
		protected.Group(func(write chi.Router) {
			write.Use(h.requireCSRF)
			write.Post("/projects/{id}/variables", h.create)
			write.Patch("/projects/{id}/variables/{variableID}", h.updateMetadata)
			write.Put("/projects/{id}/variables/{variableID}/value", h.replaceValue)
			write.Delete("/projects/{id}/variables/{variableID}", h.delete)
		})
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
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
	items, err := h.Store.List(r.Context(), actor, projectID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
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
		Name                string       `json:"name"`
		Description         string       `json:"description"`
		Value               string       `json:"value"`
		Protected           *bool        `json:"protected"`
		Delivery            string       `json:"delivery"`
		Kind                string       `json:"kind"`
		Policy              *PolicyPatch `json:"policy"`
		Source              string       `json:"source"`
		ProviderID          uuid.UUID    `json:"provider_id"`
		MappingID           uuid.UUID    `json:"mapping_id"`
		ExternalEnvironment string       `json:"external_environment"`
		ExternalPath        string       `json:"external_path"`
		ExternalKey         string       `json:"external_key"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	secret := body.Protected != nil && *body.Protected
	if body.Kind != "" {
		if (body.Kind != "variable" && body.Kind != "secret") || (body.Protected != nil && secret != (body.Kind == "secret")) {
			h.fail(w, r, ErrInvalid)
			return
		}
		secret = body.Kind == "secret"
	}
	var policy *Policy
	if body.Policy != nil {
		p := body.Policy.apply(defaultPolicy())
		policy = &p
	}
	if body.Delivery == "" {
		body.Delivery = "env"
	}
	if body.Source == "external" {
		if !secret || body.Value != "" || body.ProviderID == uuid.Nil || body.MappingID == uuid.Nil {
			h.fail(w, r, ErrInvalid)
			return
		}
		item, err := h.Store.CreateExternal(r.Context(), actor, projectID, body.Name, body.Description, body.Delivery, policy, ExternalBinding{
			ProviderID: body.ProviderID, MappingID: body.MappingID, Environment: body.ExternalEnvironment, Path: body.ExternalPath, Key: body.ExternalKey,
		}, httpx.RequestID(r.Context()))
		if err != nil {
			h.fail(w, r, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, item)
		return
	}
	if body.Source != "" && body.Source != "builtin" {
		h.fail(w, r, ErrInvalid)
		return
	}
	item, err := h.Store.create(r.Context(), actor, projectID, body.Name, body.Value, body.Description, secret, body.Delivery, policy, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) updateMetadata(w http.ResponseWriter, r *http.Request) {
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
	variableID, ok := pathID(w, r, "variableID")
	if !ok {
		return
	}
	var body struct {
		Name        *string      `json:"name"`
		Description *string      `json:"description"`
		Policy      *PolicyPatch `json:"policy"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	item, err := h.Store.update(r.Context(), actor, projectID, variableID, body.Name, body.Description, body.Policy, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) replaceValue(w http.ResponseWriter, r *http.Request) {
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
	variableID, ok := pathID(w, r, "variableID")
	if !ok {
		return
	}
	var body struct {
		Value string `json:"value"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	item, err := h.Store.ReplaceValue(r.Context(), actor, projectID, variableID, body.Value, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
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
	variableID, ok := pathID(w, r, "variableID")
	if !ok {
		return
	}
	if err := h.Store.Delete(r.Context(), actor, projectID, variableID, httpx.RequestID(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) gate(w http.ResponseWriter, r *http.Request) bool {
	if features.Enabled("variables") {
		return true
	}
	httpx.NotFound(w, r)
	return false
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, identity.ErrNotFound):
		httpx.NotFound(w, r)
	case errors.Is(err, ErrForbidden), errors.Is(err, identity.ErrForbidden):
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You do not have permission for this action.")
	case errors.Is(err, ErrSecretInUse):
		httpx.WriteError(w, r, http.StatusConflict, "secret_in_use", "Wait for the active jobs to finish before changing the secret.")
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, r, http.StatusConflict, "conflict", "That variable already exists.")
	case errors.Is(err, ErrInvalid):
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The variable is not valid.")
	case errors.Is(err, ErrUnavailable):
		httpx.WriteError(w, r, http.StatusServiceUnavailable, "unavailable", "Project secrets are not configured.")
	default:
		var typed ExternalFailure
		if errors.As(err, &typed) {
			httpx.WriteError(w, r, http.StatusBadRequest, typed.Code, typed.Message)
			return
		}
		if h.Log != nil {
			h.Log.Error("variables", "request_id", httpx.RequestID(r.Context()), "error", err.Error())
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
