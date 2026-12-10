package artifacts

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/planreport"
	"aproximity.dev/flow/internal/platform/features"
	"aproximity.dev/flow/internal/platform/httpx"
)

// Handler serves artifact downloads and runner uploads.
type Handler struct {
	Store *Store
	Log   *slog.Logger
	// StreamTimeout is the read and write budget for artifact bytes.
	// It replaces the server's short API deadlines for these routes only.
	StreamTimeout time.Duration
}

// Mount registers the session routes.
func (h *Handler) Mount(r chi.Router) {
	r.Group(func(protected chi.Router) {
		protected.Use(h.requireSession)
		protected.Get("/projects/{id}/artifacts", h.list)
		protected.Get("/instance/storage", h.storage)
		h.mountProjectStorage(protected)
		protected.Get("/artifacts/{id}", h.download)
		protected.Get("/jobs/{id}/private-data", h.privateMetadata)
		protected.Get("/projects/{id}/caches/{name}", h.cache)
		protected.Group(func(write chi.Router) {
			write.Use(h.requireCSRF)
			write.Delete("/artifacts/{id}", h.delete)
			write.Post("/instance/storage/migrate", h.migrate)
			write.Put("/projects/{id}/caches/{name}", h.putCache)
		})
	})
}

// MountProtocol registers the runner upload on the server root.
func (h *Handler) MountProtocol(r chi.Router) {
	r.Post("/runner/v1/artifacts", h.upload)
	r.Get("/runner/v1/artifacts/{id}", h.runnerDownload(false))
	r.Post("/runner/v1/private-data", h.privateUpload)
	r.Get("/runner/v1/private-data/{id}", h.runnerDownload(true))
	r.Post("/runner/v1/project-storage", h.runnerProjectStorage(true))
	r.Get("/runner/v1/project-storage/{id}", h.runnerProjectStorage(false))
}

func (h *Handler) storage(w http.ResponseWriter, r *http.Request) {
	backend := "local"
	if h.Store != nil {
		backend = h.Store.backend()
	}
	user, ok := h.user(w, r)
	if !ok {
		return
	}
	if user.PlatformRole == "admin" && h.Store != nil {
		out, err := h.Store.StorageStatus(r.Context())
		if err != nil {
			h.fail(w, r, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, out)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"backend": backend})
}

func (h *Handler) migrate(w http.ResponseWriter, r *http.Request) {
	user, ok := h.user(w, r)
	if !ok {
		return
	}
	if user.PlatformRole != "admin" {
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You do not have permission for this action.")
		return
	}
	var body struct {
		DryRun bool `json:"dry_run"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
		return
	}
	report, err := h.Store.Migrate(r.Context(), body.DryRun)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, report)
}

func (h *Handler) user(w http.ResponseWriter, r *http.Request) (identity.User, bool) {
	cookie, err := r.Cookie(identity.SessionCookie)
	if err != nil || cookie.Value == "" {
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
		return identity.User{}, false
	}
	user, _, err := h.Store.Accounts.LookupSession(r.Context(), cookie.Value)
	if err != nil {
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
		return identity.User{}, false
	}
	return user, true
}

func (h *Handler) runnerDownload(private bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.gate(w, r) {
			return
		}
		token, ok := bearer(w, r)
		if !ok {
			return
		}
		attemptID, err := uuid.Parse(r.URL.Query().Get("attempt_id"))
		epoch, epochErr := strconv.ParseInt(r.URL.Query().Get("fencing_epoch"), 10, 64)
		id, idErr := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil || epochErr != nil || idErr != nil || epoch < 1 {
			httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
			return
		}
		open := h.Store.OpenForRunner
		if private {
			if !h.PrivateEnabled() {
				httpx.NotFound(w, r)
				return
			}
			open = h.Store.OpenPrivate
			h.extendStream(w)
		}
		item, file, err := open(r.Context(), token, attemptID, epoch, id)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		defer file.Close()
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.FormatInt(item.Bytes, 10))
		w.Header().Set("X-Checksum-SHA256", item.SHA256)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		h.extendStream(w)
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, file)
	}

}

func (h *Handler) PrivateEnabled() bool {
	return h != nil && h.Store != nil && len(h.Store.PrivateKey) == 32 && features.Enabled("storage.private_job_data")
}

func (h *Handler) privateMetadata(w http.ResponseWriter, r *http.Request) {
	if !h.PrivateEnabled() {
		httpx.NotFound(w, r)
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
	items, err := h.Store.ListPrivate(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) privateUpload(w http.ResponseWriter, r *http.Request) {
	if !h.PrivateEnabled() {
		httpx.NotFound(w, r)
		return
	}
	token, ok := bearer(w, r)
	if !ok {
		return
	}
	attempt, err := uuid.Parse(r.Header.Get("X-Attempt-Id"))
	epoch, epochErr := strconv.ParseInt(r.Header.Get("X-Fencing-Epoch"), 10, 64)
	name, path, sum := r.Header.Get("X-Private-Name"), r.Header.Get("X-Artifact-Path"), r.Header.Get("X-Checksum-SHA256")
	if err != nil || epochErr != nil || epoch < 1 || name == "" || path == "" || r.Header.Get("Content-Type") != "application/octet-stream" {
		h.fail(w, r, ErrInvalid)
		return
	}
	h.extendStream(w)
	var report *planreport.Report
	if encoded := r.Header.Get("X-Flow-Plan-Report"); encoded != "" {
		if len(encoded) > 1024 || json.Unmarshal([]byte(encoded), &report) != nil || report == nil {
			h.fail(w, r, ErrInvalid)
			return
		}
	}
	item, err := h.Store.PutPrivate(r.Context(), token, attempt, epoch, path, name, sum, http.MaxBytesReader(w, r.Body, MaxPrivateBytes+1), report)
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		err = ErrTooLarge
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	token, ok := bearer(w, r)
	if !ok {
		return
	}
	if r.Header.Get("Content-Type") == "application/octet-stream" {
		h.uploadStream(w, r, token)
		return
	}
	var body struct {
		AttemptID    uuid.UUID `json:"attempt_id"`
		FencingEpoch int64     `json:"fencing_epoch"`
		Path         string    `json:"path"`
		SHA256       string    `json:"sha256"`
		Data         string    `json:"data"`
	}
	if !readJSON(w, r, &body, 12<<20) {
		return
	}
	payload, err := base64.StdEncoding.DecodeString(body.Data)
	if err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
		return
	}
	item, err := h.Store.Put(r.Context(), token, body.AttemptID, body.FencingEpoch, body.Path, body.SHA256, payload)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) uploadStream(w http.ResponseWriter, r *http.Request, token string) {
	h.extendStream(w)
	attemptID, err := uuid.Parse(r.Header.Get("X-Attempt-Id"))
	epoch, epochErr := strconv.ParseInt(r.Header.Get("X-Fencing-Epoch"), 10, 64)
	path := r.Header.Get("X-Artifact-Path")
	sum := r.Header.Get("X-Checksum-SHA256")
	if err != nil || epochErr != nil || epoch < 1 || path == "" || sum == "" {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
		return
	}
	limit := h.Store.maxStream() + 1
	item, err := h.Store.PutStream(r.Context(), token, attemptID, epoch, path, sum, http.MaxBytesReader(w, r.Body, limit))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		err = ErrTooLarge
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, item)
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

func (h *Handler) download(w http.ResponseWriter, r *http.Request) {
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
	item, file, err := h.Store.Open(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename="+path.Base(item.Path))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	h.extendStream(w)
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, file)
}

func (h *Handler) extendStream(w http.ResponseWriter) {
	budget := h.StreamTimeout
	if budget <= 0 {
		budget = 15 * time.Minute
	}
	deadline := time.Now().Add(budget)
	controller := http.NewResponseController(w)
	_ = controller.SetReadDeadline(deadline)
	_ = controller.SetWriteDeadline(deadline)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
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

func (h *Handler) cache(w http.ResponseWriter, r *http.Request) {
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
	item, file, err := h.Store.OpenCache(r.Context(), actor, projectID, chi.URLParam(r, "name"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Checksum-SHA256", item.SHA256)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, file)
}

func (h *Handler) putCache(w http.ResponseWriter, r *http.Request) {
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
		SHA256 string `json:"sha256"`
		Data   string `json:"data"`
	}
	if !readJSON(w, r, &body, 12<<20) {
		return
	}
	payload, err := base64.StdEncoding.DecodeString(body.Data)
	if err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
		return
	}
	if err := h.Store.PutCache(r.Context(), actor, projectID, chi.URLParam(r, "name"), body.SHA256, payload); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) gate(w http.ResponseWriter, r *http.Request) bool {
	if features.Enabled("artifacts") {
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
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, r, http.StatusConflict, "conflict", "The artifact does not match the stored bytes.")
	case errors.Is(err, ErrTooLarge):
		httpx.WriteError(w, r, http.StatusRequestEntityTooLarge, "too_large", "The artifact is larger than the configured limit.")
	case errors.Is(err, ErrInvalid):
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The artifact is not valid.")
	case errors.Is(err, ErrUnavailable):
		httpx.WriteError(w, r, http.StatusServiceUnavailable, "unavailable", "Artifact storage is not configured.")
	default:
		if h.Log != nil {
			h.Log.Error("artifacts", "request_id", httpx.RequestID(r.Context()), "error", err.Error())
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

func bearer(w http.ResponseWriter, r *http.Request) (string, bool) {
	header := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if len(header) <= len(prefix) || header[:len(prefix)] != prefix {
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
		return "", false
	}
	return header[len(prefix):], true
}

func pathID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
		return uuid.Nil, false
	}
	return id, true
}

func readJSON(w http.ResponseWriter, r *http.Request, dest any, limit int64) bool {
	defer r.Body.Close()
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dest); err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
		return false
	}
	return true
}
