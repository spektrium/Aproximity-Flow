package distribution

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/features"
	"aproximity.dev/flow/internal/platform/httpx"
)

// Handler serves instance distribution settings and guarded artifact downloads.
type Handler struct {
	Service      *Service
	Accounts     *identity.Service
	Authenticate func(r *http.Request) error
	Log          *slog.Logger
}

// Mount registers session routes and the grant download.
func (h *Handler) Mount(r chi.Router) {
	r.Group(func(protected chi.Router) {
		protected.Use(h.requireSession)
		protected.Get("/distribution", h.get)
		protected.Get("/distribution/instructions", h.instructions)
		protected.Get("/distribution/public-key", h.publicKey)
		protected.Group(func(write chi.Router) {
			write.Use(h.requireCSRF)
			write.Put("/distribution", h.save)
			write.Post("/distribution/grants", h.grant)
		})
	})
	r.Get("/distribution/artifacts/{os}/{arch}", h.download)
}

// MountProtocol registers the runner update catalog on the runner endpoint.
func (h *Handler) MountProtocol(r chi.Router) {
	r.Post("/runner/v1/distribution", h.runnerView)
	r.Get("/runner/v1/distribution/artifact", h.runnerDownload)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	if err := h.Service.admin(r.Context(), actor); err != nil {
		h.fail(w, r, err)
		return
	}
	view, err := h.Service.InstallCatalog(r.Context(), r.URL.Query().Get("version"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, view)
}

func (h *Handler) instructions(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	if err := h.Service.admin(r.Context(), actor); err != nil {
		h.fail(w, r, err)
		return
	}
	resolved, err := h.Service.resolved(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	view, err := h.Service.InstallCatalog(r.Context(), r.URL.Query().Get("version"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	arch := r.URL.Query().Get("arch")
	if arch != "amd64" && arch != "arm64" {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.Service.Instructions(resolved, view, arch))
}

func (h *Handler) publicKey(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	if err := h.Service.admin(r.Context(), actor); err != nil {
		h.fail(w, r, err)
		return
	}
	if len(h.Service.PublicKey) == 0 {
		h.fail(w, r, ErrUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(h.Service.PublicKey)
}

func (h *Handler) save(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	var body Update
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	dec.DisallowUnknownFields()
	if dec.Decode(&body) != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
		return
	}
	if err := h.Service.Save(r.Context(), actor, body); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) grant(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	var body struct {
		OS   string `json:"os"`
		Arch string `json:"arch"`
		Kind string `json:"kind"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14))
	dec.DisallowUnknownFields()
	if dec.Decode(&body) != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
		return
	}
	token, command, expires, err := h.Service.Grant(r.Context(), actor, body.OS, body.Arch, body.Kind)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"download_token": token, "expires_at": expires.UTC().Format(timeRFC3339), "command": command,
	})
}

func (h *Handler) download(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	token := bearer(r)
	kind := r.URL.Query().Get("kind")
	if kind == "" {
		kind = "binary"
	}
	version, err := h.Service.Consume(r.Context(), token, chi.URLParam(r, "os"), chi.URLParam(r, "arch"), kind)
	if err != nil {
		h.fail(w, r, ErrInvalid)
		return
	}
	h.stream(w, r, chi.URLParam(r, "os"), chi.URLParam(r, "arch"), r.URL.Query().Get("kind"), version)
}

func (h *Handler) runnerView(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) || !h.runner(w, r) {
		return
	}
	view, err := h.Service.Current(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, view)
}

func (h *Handler) runnerDownload(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) || !h.runner(w, r) {
		return
	}
	h.stream(w, r, r.URL.Query().Get("os"), r.URL.Query().Get("arch"), r.URL.Query().Get("kind"), "")
}

func (h *Handler) stream(w http.ResponseWriter, r *http.Request, osName, arch, kind, version string) {
	body, artifact, err := h.Service.Open(r.Context(), osName, arch, kind, version)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	defer body.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Artifact-SHA256", artifact.SHA256)
	if artifact.Size > 0 {
		w.Header().Set("Content-Length", itoa(artifact.Size))
	}
	_, _ = io.Copy(w, body)
}

func (h *Handler) runner(w http.ResponseWriter, r *http.Request) bool {
	if h.Authenticate == nil || h.Authenticate(r) != nil {
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
		return false
	}
	return true
}

func (h *Handler) gate(w http.ResponseWriter, r *http.Request) bool {
	if features.Enabled("runner.distribution") {
		return true
	}
	httpx.NotFound(w, r)
	return false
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
	if err != nil || cookie.Value == "" || h.Accounts == nil {
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
		return uuid.Nil, false
	}
	user, _, err := h.Accounts.LookupSession(r.Context(), cookie.Value)
	if err != nil {
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
		return uuid.Nil, false
	}
	return user.ID, true
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You do not have permission for this action.")
	case errors.Is(err, ErrUnavailable):
		httpx.WriteError(w, r, http.StatusConflict, "distribution_unconfigured", "Runner distribution is not available.")
	case errors.Is(err, ErrMismatch):
		httpx.WriteError(w, r, http.StatusConflict, "mismatch", "The release artifact does not match the signed manifest.")
	case errors.Is(err, ErrInvalid):
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
	default:
		if h.Log != nil {
			h.Log.Error("distribution", "request_id", httpx.RequestID(r.Context()), "error", err.Error())
		}
		httpx.WriteError(w, r, http.StatusInternalServerError, "internal_error", "The server could not complete the request.")
	}
}

func bearer(r *http.Request) string {
	value := r.Header.Get("Authorization")
	prefix := "Bearer "
	if !strings.HasPrefix(value, prefix) {
		return ""
	}
	return strings.TrimSpace(value[len(prefix):])
}

const timeRFC3339 = "2006-01-02T15:04:05Z07:00"

func itoa(value int64) string {
	if value == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for value > 0 {
		i--
		buf[i] = byte('0' + value%10)
		value /= 10
	}
	return string(buf[i:])
}
