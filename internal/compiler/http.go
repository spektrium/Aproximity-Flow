package compiler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/modules"
	"aproximity.dev/flow/internal/platform/httpx"
)

// Handler serves pipeline document validation and snapshots.
type Handler struct {
	Store *Store
	Log   *slog.Logger
	Git   FileSource
}

// Mount registers compiler routes.
func (h *Handler) Mount(r chi.Router) {
	r.Group(func(protected chi.Router) {
		protected.Use(h.requireSession)
		protected.Get("/modules", h.moduleCatalog)
		protected.Get("/projects/{id}/pipeline", h.latest)
		protected.Get("/projects/{id}/definitions", h.definitions)
		protected.Group(func(write chi.Router) {
			write.Use(h.requireCSRF)
			write.Post("/projects/{id}/pipeline/lint", h.lint)
			write.Post("/projects/{id}/pipeline", h.save)
			write.Post("/projects/{id}/definitions/discover", h.discover)
			write.Post("/projects/{id}/definitions/{definitionID}", h.enableDefinition)
		})
	})
}

func (h *Handler) moduleCatalog(w http.ResponseWriter, r *http.Request) {
	if _, ok := actorFrom(r); !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": modules.Builtin()})
}

func (h *Handler) lint(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFrom(r)
	if !ok {
		return
	}
	projectID, ok := pathID(w, r)
	if !ok {
		return
	}
	source, ok := readSource(w, r)
	if !ok {
		return
	}
	snapshot, err := h.Store.Lint(r.Context(), actor, projectID, source)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"snapshot": snapshot})
}

func (h *Handler) save(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFrom(r)
	if !ok {
		return
	}
	projectID, ok := pathID(w, r)
	if !ok {
		return
	}
	source, ok := readSource(w, r)
	if !ok {
		return
	}
	record, err := h.Store.Save(r.Context(), actor, projectID, source, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, record)
}

func (h *Handler) latest(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFrom(r)
	if !ok {
		return
	}
	projectID, ok := pathID(w, r)
	if !ok {
		return
	}
	record, err := h.Store.Latest(r.Context(), actor, projectID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, record)
}

func (h *Handler) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(identity.SessionCookie)
		if err != nil || cookie.Value == "" {
			httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
			return
		}
		user, sessionID, err := h.Store.Accounts.LookupSession(r.Context(), cookie.Value)
		if err != nil {
			httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
			return
		}
		next.ServeHTTP(w, r.WithContext(withActor(r, user.ID, sessionID)))
	})
}

func (h *Handler) requireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(identity.CSRFCookie)
		header := r.Header.Get("X-CSRF-Token")
		if err != nil || cookie.Value == "" || header == "" || !identity.SameSecret(header, cookie.Value) {
			httpx.WriteError(w, r, http.StatusForbidden, "csrf", "The request could not be verified.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var invalid *Invalid
	switch {
	case errors.As(err, &invalid):
		fields := make([]httpx.FieldError, len(invalid.Failures))
		for i, failure := range invalid.Failures {
			message := failure.Message
			if failure.Line > 0 {
				message = message + " Line " + itoa(failure.Line)
				if failure.Column > 0 {
					message += ", column " + itoa(failure.Column)
				}
				message += "."
			}
			if failure.Suggestion != "" {
				message += " " + failure.Suggestion
			}
			fields[i] = httpx.FieldError{Field: failure.Field, Code: failure.Code, Message: message}
		}
		httpx.WriteJSON(w, http.StatusBadRequest, httpx.ErrorBody{
			Code: "invalid", Message: "The pipeline document is not valid.", RequestID: httpx.RequestID(r.Context()), FieldErrors: fields,
		})
	case errors.Is(err, identity.ErrNotFound):
		httpx.NotFound(w, r)
	case errors.Is(err, identity.ErrForbidden):
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You do not have permission for this action.")
	case errors.Is(err, ErrInvalidPath):
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "That pipeline path is not one Flow discovers.")
	default:
		if h.Log != nil {
			h.Log.Error("compiler", "request_id", httpx.RequestID(r.Context()), "error", err.Error())
		}
		httpx.WriteError(w, r, http.StatusInternalServerError, "internal_error", "The server could not complete the request.")
	}
}

func readSource(w http.ResponseWriter, r *http.Request) (string, bool) {
	var body struct {
		Source string `json:"source"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxSource+4096))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
		return "", false
	}
	return body.Source, true
}

func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.NotFound(w, r)
		return uuid.Nil, false
	}
	return id, true
}

type actorKey struct{}

type actor struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
}

func withActor(r *http.Request, userID, sessionID uuid.UUID) context.Context {
	return context.WithValue(r.Context(), actorKey{}, actor{UserID: userID, SessionID: sessionID})
}

func actorFrom(r *http.Request) (uuid.UUID, bool) {
	value, ok := r.Context().Value(actorKey{}).(actor)
	if !ok {
		return uuid.Nil, false
	}
	return value.UserID, true
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	var digits []byte
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}
