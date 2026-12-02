package engine

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/httpx"
)

// Handler serves pipeline runs and the queue protocol.
type Handler struct {
	Store     *Store
	Log       *slog.Logger
	PublicURL string
}

// Mount registers user and runner routes.
func (h *Handler) Mount(r chi.Router) {
	r.Group(func(protected chi.Router) {
		protected.Use(h.requireSession)
		protected.Get("/projects/{id}/pipelines", h.list)
		protected.Get("/pipelines/{id}", h.get)
		protected.Get("/organizations/{id}/runners", h.listRunners)
		protected.Group(func(write chi.Router) {
			write.Use(h.requireCSRF)
			write.Post("/projects/{id}/pipelines", h.create)
			write.Post("/pipelines/{id}/cancel", h.cancel)
			write.Post("/pipelines/{id}/rerun", h.rerun)
			write.Post("/jobs/{id}/retry", h.retry)
			write.Post("/jobs/{id}/play", h.play)
			write.Post("/organizations/{id}/runners", h.createRunner)
			write.Post("/runners/{id}/pause", h.pause)
			write.Post("/runners/{id}/resume", h.resume)
			write.Post("/runners/{id}/drain", h.drain)
			write.Post("/runners/{id}/revoke", h.revoke)
			write.Post("/runners/{id}/enrollments", h.reenroll)
		})
	})
}

// MountProtocol registers the outbound runner protocol on the server root.
func (h *Handler) MountProtocol(r chi.Router) {
	r.Post("/runner/v1/enroll", h.enroll)
	r.Post("/runner/v1/heartbeat", h.heartbeat)
	r.Post("/runner/v1/acquire", h.acquire)
	r.Post("/runner/v1/start", h.start)
	r.Post("/runner/v1/renew", h.renew)
	r.Post("/runner/v1/finish", h.finish)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	projectID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	meta := RunMeta{Trigger: "manual"}
	if r.ContentLength != 0 {
		var body struct {
			SHA        string `json:"sha"`
			Repository string `json:"repository"`
			Protected  bool   `json:"protected"`
		}
		if !readJSON(w, r, &body) {
			return
		}
		meta = RunMeta{SHA: body.SHA, Repository: body.Repository, Protected: body.Protected, Trigger: "manual"}
	}
	run, created, err := h.Store.CreateRun(r.Context(), actor, projectID, r.Header.Get("Idempotency-Key"), httpx.RequestID(r.Context()), meta)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpx.WriteJSON(w, status, run)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	projectID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	query := r.URL.Query()
	var since *time.Time
	if raw := query.Get("since"); raw != "" {
		value, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			httpx.WriteError(w, r, http.StatusBadRequest, "invalid_field", "Invalid since timestamp")
			return
		}
		since = &value
	}
	runs, err := h.Store.ListRuns(r.Context(), actor, projectID, query.Get("summary") == "1", since)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": runs})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	run, err := h.Store.GetRun(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, run)
}

func (h *Handler) rerun(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	run, created, err := h.Store.Rerun(r.Context(), actor, id, r.Header.Get("Idempotency-Key"), httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpx.WriteJSON(w, status, run)
}

func (h *Handler) cancel(w http.ResponseWriter, r *http.Request) {
	h.mutate(w, r, func(actor, id uuid.UUID) error {
		return h.Store.Cancel(r.Context(), actor, id, httpx.RequestID(r.Context()))
	})
}

func (h *Handler) retry(w http.ResponseWriter, r *http.Request) {
	h.mutate(w, r, func(actor, id uuid.UUID) error {
		return h.Store.Retry(r.Context(), actor, id, httpx.RequestID(r.Context()))
	})
}

func (h *Handler) play(w http.ResponseWriter, r *http.Request) {
	h.mutate(w, r, func(actor, id uuid.UUID) error {
		return h.Store.Play(r.Context(), actor, id, httpx.RequestID(r.Context()))
	})
}

func (h *Handler) mutate(w http.ResponseWriter, r *http.Request, fn func(uuid.UUID, uuid.UUID) error) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := fn(actor, id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) createRunner(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Name        string   `json:"name"`
		Tags        []string `json:"tags"`
		Concurrency int      `json:"concurrency"`
		Protected   bool     `json:"protected"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Concurrency == 0 {
		body.Concurrency = 1
	}
	runner, token, expires, err := h.Store.CreateEnrollment(r.Context(), actor, orgID, body.Name, body.Tags, body.Concurrency, body.Protected, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"runner": runner, "enrollment_token": token, "expires_at": expires.UTC().Format(time.RFC3339),
		"install": installText(h.runnerURL(r), token),
	})
}

func (h *Handler) listRunners(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	orgID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	items, err := h.Store.ListRunners(r.Context(), actor, orgID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) reenroll(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	token, expires, err := h.Store.Reenroll(r.Context(), actor, id, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"enrollment_token": token, "expires_at": expires.UTC().Format(time.RFC3339),
		"install": installText(h.runnerURL(r), token),
	})
}

func (h *Handler) pause(w http.ResponseWriter, r *http.Request)  { h.runnerAdmin(w, r, h.Store.Pause) }
func (h *Handler) resume(w http.ResponseWriter, r *http.Request) { h.runnerAdmin(w, r, h.Store.Resume) }
func (h *Handler) drain(w http.ResponseWriter, r *http.Request)  { h.runnerAdmin(w, r, h.Store.Drain) }
func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) { h.runnerAdmin(w, r, h.Store.Revoke) }

func (h *Handler) runnerAdmin(w http.ResponseWriter, r *http.Request, fn func(context.Context, uuid.UUID, uuid.UUID, string) error) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := fn(r.Context(), actor, id, httpx.RequestID(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) enroll(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token    string `json:"token"`
		Version  string `json:"version"`
		Protocol int    `json:"protocol"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	credential, runner, err := h.Store.Enroll(r.Context(), body.Token, body.Version, body.Protocol)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"token": credential, "runner": runner, "protocol": ProtocolVersion})
}

func (h *Handler) heartbeat(w http.ResponseWriter, r *http.Request) {
	token, ok := bearer(w, r)
	if !ok {
		return
	}
	var body struct {
		Version  string `json:"version"`
		Protocol int    `json:"protocol"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := h.Store.Heartbeat(r.Context(), token, body.Version, body.Protocol); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) acquire(w http.ResponseWriter, r *http.Request) {
	token, ok := bearer(w, r)
	if !ok {
		return
	}
	wait := 0
	if raw := r.URL.Query().Get("wait"); raw != "" {
		seconds, err := strconv.Atoi(raw)
		if err != nil || seconds < 0 {
			httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
			return
		}
		if seconds > 25 {
			seconds = 25
		}
		wait = seconds
	}
	deadline := time.Now().Add(time.Duration(wait) * time.Second)
	for {
		grant, err := h.Store.Acquire(r.Context(), token)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		if grant != nil {
			httpx.WriteJSON(w, http.StatusOK, grant)
			return
		}
		if wait == 0 || time.Now().After(deadline) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		timer := time.NewTimer(300 * time.Millisecond)
		select {
		case <-r.Context().Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (h *Handler) start(w http.ResponseWriter, r *http.Request) {
	h.runnerCall(w, r, func(token string, body runnerBody) error {
		return h.Store.Start(r.Context(), token, body.AttemptID, body.FencingEpoch)
	})
}

func (h *Handler) renew(w http.ResponseWriter, r *http.Request) {
	token, ok := bearer(w, r)
	if !ok {
		return
	}
	var body runnerBody
	if !readJSON(w, r, &body) {
		return
	}
	renewal, err := h.Store.Renew(r.Context(), token, body.LeaseID, body.FencingEpoch)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, renewal)
}

func (h *Handler) finish(w http.ResponseWriter, r *http.Request) {
	h.runnerCall(w, r, func(token string, body runnerBody) error {
		return h.Store.Finish(r.Context(), token, body.AttemptID, body.FencingEpoch, body.Result)
	})
}

type runnerBody struct {
	AttemptID    uuid.UUID `json:"attempt_id"`
	LeaseID      uuid.UUID `json:"lease_id"`
	FencingEpoch int64     `json:"fencing_epoch"`
	Result       string    `json:"result"`
}

func (h *Handler) runnerCall(w http.ResponseWriter, r *http.Request, fn func(string, runnerBody) error) {
	token, ok := bearer(w, r)
	if !ok {
		return
	}
	var body runnerBody
	if !readJSON(w, r, &body) {
		return
	}
	if err := fn(token, body); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(identity.SessionCookie)
		if err != nil || cookie.Value == "" {
			httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
			return
		}
		_, _, err = h.Store.Accounts.LookupSession(r.Context(), cookie.Value)
		if err != nil {
			httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
			return
		}
		next.ServeHTTP(w, r)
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

func bearer(w http.ResponseWriter, r *http.Request) (string, bool) {
	header := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if len(header) <= len(prefix) || header[:len(prefix)] != prefix {
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
		return "", false
	}
	return header[len(prefix):], true
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, identity.ErrNotFound):
		httpx.NotFound(w, r)
	case errors.Is(err, ErrForbidden), errors.Is(err, identity.ErrForbidden):
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You do not have permission for this action.")
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, r, http.StatusConflict, "conflict", "The pipeline changed. Refresh and try again.")
	case errors.Is(err, ErrStale):
		httpx.WriteError(w, r, http.StatusConflict, "stale", "The lease is no longer current.")
	case errors.Is(err, ErrInvalid):
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
	case errors.Is(err, ErrUnauthenticated):
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
	case errors.Is(err, ErrUnsupported):
		httpx.WriteError(w, r, http.StatusConflict, "unsupported", "The runner protocol is not supported.")
	default:
		if h.Log != nil {
			h.Log.Error("engine", "request_id", httpx.RequestID(r.Context()), "error", err.Error())
		}
		httpx.WriteError(w, r, http.StatusInternalServerError, "internal_error", "The server could not complete the request.")
	}
}

func (h *Handler) runnerURL(r *http.Request) string {
	if h.PublicURL != "" {
		return h.PublicURL
	}
	if r.TLS != nil {
		return "https://" + r.Host
	}
	return "http://" + r.Host
}

func readJSON(w http.ResponseWriter, r *http.Request, dest any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dest); err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		httpx.NotFound(w, r)
		return uuid.Nil, false
	}
	return id, true
}
