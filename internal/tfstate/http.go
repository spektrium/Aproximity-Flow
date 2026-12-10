package tfstate

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"aproximity.dev/flow/internal/blobstore"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/features"
	"aproximity.dev/flow/internal/platform/httpx"
)

type Handler struct {
	Store *Store
}

const Feature = "infrastructure.states"

func init() {
	chi.RegisterMethod("LOCK")
	chi.RegisterMethod("UNLOCK")
}

func (h *Handler) Mount(r chi.Router) {
	r.Route("/projects/{project}/terraform/state", func(r chi.Router) {
		r.Use(h.gate)
		r.Get("/", h.management("list"))
		r.Post("/", h.management("create"))
		r.Route("/{name}", func(r chi.Router) {
			for _, method := range []string{"GET", "POST", "DELETE"} {
				r.MethodFunc(method, "/", h.backend(false))
			}
			for _, method := range []string{"POST", "DELETE", "LOCK", "UNLOCK"} {
				r.MethodFunc(method, "/lock", h.backend(true))
			}
			r.Get("/versions", h.management("versions"))
			r.Post("/restore", h.management("restore"))
			r.Post("/archive", h.management("archive"))
			r.Post("/force-unlock", h.management("force-unlock"))
			r.Post("/credentials", h.management("issue"))
			r.Delete("/credentials/{credential}", h.management("revoke"))
		})
	})
}

func (h *Handler) gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !features.Enabled(Feature) {
			httpx.NotFound(w, r)
			return
		}
		if !h.Store.Enabled() {
			fail(w, r, ErrUnavailable)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) backend(lockEndpoint bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		project, err := uuid.Parse(chi.URLParam(r, "project"))
		if err != nil {
			fail(w, r, identity.ErrNotFound)
			return
		}
		ctx := r.Context()
		name := chi.URLParam(r, "name")
		user, token, ok := r.BasicAuth()
		if !ok || user != "flow-state" {
			fail(w, r, ErrUnauthorized)
			return
		}
		c, err := h.Store.Authenticate(ctx, project, name, token, r.Method != http.MethodGet)
		if err != nil {
			fail(w, r, err)
			return
		}
		request := httpx.RequestID(ctx)
		if r.Method == http.MethodGet {
			raw, err := h.Store.Read(ctx, c, request)
			if err != nil {
				fail(w, r, err)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(raw)
			return
		}
		if lockEndpoint {
			var body []byte
			body, err = read(w, r, 16<<10)
			if err != nil {
				fail(w, r, err)
				return
			}
			if r.Method == "LOCK" || r.Method == http.MethodPost {
				err = h.Store.Lock(ctx, c, body, request)
			} else {
				err = h.Store.Unlock(ctx, c, body, request)
			}
		} else {
			id := r.URL.Query().Get("ID")
			if r.Method == http.MethodDelete {
				err = h.Store.Delete(ctx, c, id, request)
			} else {
				var raw []byte
				raw, err = read(w, r, MaxBytes)
				if err == nil {
					err = h.Store.Update(ctx, c, id, raw, request)
				}
			}
		}
		if err != nil {
			fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusOK)
	}

}

func (h *Handler) management(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		project, err := uuid.Parse(chi.URLParam(r, "project"))
		if err != nil {
			fail(w, r, identity.ErrNotFound)
			return
		}
		session, err := r.Cookie(identity.SessionCookie)
		if err != nil {
			fail(w, r, ErrUnauthorized)
			return
		}
		ctx := r.Context()
		user, _, err := h.Store.Accounts.LookupSession(ctx, session.Value)
		if err != nil {
			fail(w, r, ErrUnauthorized)
			return
		}
		if r.Method != http.MethodGet {
			csrf, err := r.Cookie(identity.CSRFCookie)
			if err != nil || csrf.Value == "" || !identity.SameSecret(csrf.Value, r.Header.Get("X-CSRF-Token")) {
				httpx.WriteError(w, r, http.StatusForbidden, "csrf", "The request could not be verified.")
				return
			}
		}
		name := chi.URLParam(r, "name")
		request := httpx.RequestID(ctx)
		var out any
		status := http.StatusOK
		switch action {
		case "list":
			out, err = h.Store.List(ctx, user.ID, project)
		case "create":
			var input struct {
				Name string `json:"name"`
			}
			if err = decode(w, r, &input); err == nil {
				out, err = h.Store.Create(ctx, user.ID, project, input.Name, request)
				status = http.StatusCreated
			}
		case "versions":
			out, err = h.Store.History(ctx, user.ID, project, name)
		case "revoke":
			var id uuid.UUID
			id, err = uuid.Parse(chi.URLParam(r, "credential"))
			if err == nil {
				err = h.Store.Revoke(ctx, user.ID, project, name, id, request)
			} else {
				err = ErrInvalid
			}
			status = http.StatusNoContent
		case "issue":
			var input struct {
				Writable bool `json:"writable"`
				Minutes  int  `json:"minutes"`
			}
			if err = decode(w, r, &input); err == nil {
				if input.Minutes < 1 || input.Minutes > 1440 {
					err = ErrInvalid
				} else {
					out, err = h.Store.Issue(ctx, user.ID, project, name, input.Writable, time.Duration(input.Minutes)*time.Minute, request)
					status = http.StatusCreated
				}
			}
		case "restore":
			var input struct {
				ID uuid.UUID `json:"version_id"`
			}
			if err = decode(w, r, &input); err == nil {
				err = h.Store.Restore(ctx, user.ID, project, name, input.ID, request)
			}
			status = http.StatusNoContent
		case "archive":
			var input struct {
				Archived *bool `json:"archived"`
			}
			if err = decode(w, r, &input); err == nil {
				if input.Archived == nil {
					err = ErrInvalid
				} else {
					err = h.Store.Archive(ctx, user.ID, project, name, *input.Archived, request)
				}
			}
			status = http.StatusNoContent

		case "force-unlock":
			var input struct {
				ID uuid.UUID `json:"lock_id"`
			}
			if err = decode(w, r, &input); err == nil {
				err = h.Store.ForceUnlock(ctx, user.ID, project, name, input.ID, request)
			}
			status = http.StatusNoContent
		}
		if err != nil {
			fail(w, r, err)
			return
		}
		if status == http.StatusNoContent {
			w.WriteHeader(status)
			return
		}
		httpx.WriteJSON(w, status, out)
	}

}

func read(w http.ResponseWriter, r *http.Request, max int64) ([]byte, error) {
	return io.ReadAll(http.MaxBytesReader(w, r.Body, max))
}

func decode(w http.ResponseWriter, r *http.Request, dest any) error {
	raw, err := read(w, r, 4096)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, dest); err != nil {
		return ErrInvalid
	}
	return nil
}

func fail(w http.ResponseWriter, r *http.Request, err error) {
	var lock *Locked
	var limit *http.MaxBytesError
	switch {
	case errors.As(err, &lock):
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusLocked)
		_, _ = w.Write(lock.Payload)
	case errors.Is(err, ErrUnauthorized):
		w.Header().Set("WWW-Authenticate", `Basic realm="Flow state"`)
		httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Authentication is required.")
	case errors.Is(err, identity.ErrNotFound):
		httpx.NotFound(w, r)
	case errors.Is(err, identity.ErrForbidden):
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "The requested state operation is forbidden.")
	case errors.As(err, &limit), errors.Is(err, blobstore.ErrTooLarge):
		httpx.WriteError(w, r, http.StatusRequestEntityTooLarge, "too_large", "State exceeds the request size limit.")
	case errors.Is(err, ErrInvalid):
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_state", "The state request is invalid.")
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, r, http.StatusConflict, "state_conflict", "State identity, serial, or lock has changed.")
	case errors.Is(err, ErrQuota):
		httpx.WriteError(w, r, http.StatusInsufficientStorage, "state_quota", "State storage quota exceeded.")
	case errors.Is(err, ErrUnavailable):
		httpx.WriteError(w, r, http.StatusServiceUnavailable, "unavailable", "State storage is unavailable.")
	default:
		httpx.WriteError(w, r, http.StatusInternalServerError, "internal_error", "The state operation failed.")
	}
}
