package logs

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/httpx"
)

// Handler serves log reads and the runner upload.
type Handler struct {
	Store *Store
	Log   *slog.Logger
}

// Mount registers the log routes.
func (h *Handler) Mount(r chi.Router) {
	r.Group(func(protected chi.Router) {
		protected.Use(h.requireSession)
		protected.Get("/jobs/{id}", h.job)
		protected.Get("/attempts/{id}/logs", h.read)
		protected.Get("/attempts/{id}/logs/stream", h.stream)
	})
}

// MountProtocol registers the runner log upload on the server root.
func (h *Handler) MountProtocol(r chi.Router) {
	r.Post("/runner/v1/logs", h.append)
}

func (h *Handler) append(w http.ResponseWriter, r *http.Request) {
	token, ok := bearer(w, r)
	if !ok {
		return
	}
	var body struct {
		AttemptID    uuid.UUID `json:"attempt_id"`
		FencingEpoch int64     `json:"fencing_epoch"`
		Sequence     int64     `json:"sequence"`
		Data         string    `json:"data"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	payload, err := base64.StdEncoding.DecodeString(body.Data)
	if err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
		return
	}
	acked, err := h.Store.Append(r.Context(), token, body.AttemptID, body.FencingEpoch, body.Sequence, payload)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"acked_through": acked})
}

func (h *Handler) read(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	attemptID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	page, err := h.Store.Read(r.Context(), actor, attemptID, after, 0)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=attempt.log")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		cursor := after
		for {
			part, err := h.Store.Read(r.Context(), actor, attemptID, cursor, PageSize)
			if err != nil {
				return
			}
			if len(part.Chunks) == 0 {
				return
			}
			for _, chunk := range part.Chunks {
				_, _ = w.Write([]byte(chunk.Text))
			}
			cursor = part.Next
			if len(part.Chunks) < PageSize {
				return
			}
		}
	}
	httpx.WriteJSON(w, http.StatusOK, page)
}

func (h *Handler) stream(w http.ResponseWriter, r *http.Request) {
	stream := http.NewResponseController(w)
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	attemptID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	if header := r.Header.Get("Last-Event-ID"); header != "" {
		if parsed, err := strconv.ParseInt(header, 10, 64); err == nil {
			after = parsed
		}
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	deadline := time.Now().Add(25 * time.Second)
	for {
		page, err := h.Store.Read(r.Context(), actor, attemptID, after, 0)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		for _, gap := range page.Gaps {
			fmt.Fprintf(w, "event: gap\ndata: {\"after\":%d,\"before\":%d}\n\n", gap.After, gap.Before)
		}
		for _, chunk := range page.Chunks {
			encoded, _ := json.Marshal(chunk)
			fmt.Fprintf(w, "id: %d\ndata: %s\n\n", chunk.Sequence, encoded)
			after = chunk.Sequence
		}
		if err := stream.Flush(); err != nil {
			return
		}
		if time.Now().After(deadline) || r.Context().Err() != nil {
			return
		}
		// Drain persisted history immediately for a client resuming far behind.
		if len(page.Chunks) == PageSize {
			continue
		}
		timer := time.NewTimer(400 * time.Millisecond)
		select {
		case <-r.Context().Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (h *Handler) job(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	job, err := h.Store.Job(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, job)
}

func (h *Handler) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(identity.SessionCookie)
		if err != nil || cookie.Value == "" {
			httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
			return
		}
		if _, _, err = h.Store.Accounts.LookupSession(r.Context(), cookie.Value); err != nil {
			httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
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

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, identity.ErrNotFound):
		httpx.NotFound(w, r)
	case errors.Is(err, ErrForbidden), errors.Is(err, identity.ErrForbidden):
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You do not have permission for this action.")
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, r, http.StatusConflict, "conflict", "The log chunk does not match the stored bytes.")
	case errors.Is(err, ErrStale):
		httpx.WriteError(w, r, http.StatusConflict, "stale", "The lease is no longer current.")
	case errors.Is(err, ErrInvalid):
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
	case errors.Is(err, ErrUnauthenticated):
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
	case errors.Is(err, ErrUnavailable):
		httpx.WriteError(w, r, http.StatusServiceUnavailable, "unavailable", "Protected values could not be read.")
	default:
		if h.Log != nil {
			h.Log.Error("logs", "request_id", httpx.RequestID(r.Context()), "error", err.Error())
		}
		httpx.WriteError(w, r, http.StatusInternalServerError, "internal_error", "The server could not complete the request.")
	}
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

func readJSON(w http.ResponseWriter, r *http.Request, dest any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxChunk*2))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dest); err != nil {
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
