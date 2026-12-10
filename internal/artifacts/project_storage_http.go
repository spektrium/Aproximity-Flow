package artifacts

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"aproximity.dev/flow/internal/platform/httpx"
)

func (h *Handler) mountProjectStorage(r chi.Router) {
	r.Route("/projects/{project}/storage", func(r chi.Router) {
		r.Get("/", h.projectStorageAPI("list"))
		r.Get("/{id}/versions", h.projectStorageAPI("history"))
		r.Get("/{id}/data", h.projectStorageAPI("download"))
		r.Group(func(r chi.Router) {
			r.Use(h.requireCSRF)
			r.Post("/", h.projectStorageAPI("create"))
			r.Put("/{id}/data", h.projectStorageAPI("upload"))
			r.Post("/{id}/restore", h.projectStorageAPI("restore"))
			r.Delete("/{id}", h.projectStorageAPI("delete"))
		})
	})
}

func (h *Handler) projectStorageAPI(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.PrivateEnabled() {
			httpx.NotFound(w, r)
			return
		}
		actor, ok := h.actor(w, r)
		if !ok {
			return
		}
		project, ok := pathID(w, r, "project")
		if !ok {
			return
		}
		ctx := r.Context()
		var out any
		var err error
		status := http.StatusOK
		request := httpx.RequestID(ctx)
		if action == "list" || action == "create" {
			if action == "list" {
				var items []ProjectObject
				items, err = h.Store.ListProjectObjects(ctx, actor, project)
				out = map[string]any{"items": items}
			} else {
				var body struct {
					Name      string `json:"name"`
					Protected bool   `json:"protected"`
				}
				if !readJSON(w, r, &body, 8192) {
					return
				}
				out, err = h.Store.CreateProjectObject(ctx, actor, project, body.Name, body.Protected, request)
				status = http.StatusCreated
			}
		} else {
			id, ok := pathID(w, r, "id")
			if !ok {
				return
			}
			switch action {
			case "history":
				items, e := h.Store.ProjectVersions(ctx, actor, project, id)
				out, err = map[string]any{"items": items}, e
			case "download":
				var version uuid.UUID
				if value := r.URL.Query().Get("version"); value != "" {
					version, err = uuid.Parse(value)
					if err != nil {
						h.fail(w, r, ErrInvalid)
						return
					}
				}
				h.extendStream(w)
				item, body, e := h.Store.OpenProjectVersion(ctx, actor, project, id, version, request)
				if e != nil {
					h.fail(w, r, e)
					return
				}
				sendProjectBytes(w, item, body, true)
				return
			default:
				revision, e := strconv.ParseInt(strings.Trim(r.Header.Get("If-Match"), "\""), 10, 64)
				if e != nil || revision < 0 {
					h.fail(w, r, ErrInvalid)
					return
				}
				switch action {
				case "upload":
					h.extendStream(w)
					out, err = h.Store.PutProjectVersion(ctx, actor, project, id, revision, http.MaxBytesReader(w, r.Body, MaxPrivateBytes+1), request)
					var limit *http.MaxBytesError
					if errors.As(err, &limit) {
						err = ErrTooLarge
					}
					status = http.StatusCreated
				case "restore", "delete":
					var version uuid.UUID
					if action == "restore" {
						var body struct {
							Version uuid.UUID `json:"version_id"`
						}
						if !readJSON(w, r, &body, 8192) {
							return
						}
						version = body.Version
						if version == uuid.Nil {
							h.fail(w, r, ErrInvalid)
							return
						}
					}
					out, err = h.Store.ChangeProjectPointer(ctx, actor, project, id, version, revision, request)
				}
			}
		}
		if err != nil {
			h.fail(w, r, err)
			return
		}
		if item, ok := out.(ProjectObject); ok {
			w.Header().Set("ETag", fmt.Sprintf("\"%d\"", item.Revision))
		}
		httpx.WriteJSON(w, status, out)
	}
}

func sendProjectBytes(w http.ResponseWriter, v ProjectVersion, body io.ReadCloser, attachment bool) {
	defer body.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.FormatInt(v.Bytes, 10))
	w.Header().Set("X-Checksum-SHA256", v.SHA256)
	if attachment {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.bin"`, v.ID))
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, body)
}

func (h *Handler) runnerProjectStorage(write bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.PrivateEnabled() {
			httpx.NotFound(w, r)
			return
		}
		token, ok := bearer(w, r)
		if !ok {
			return
		}
		var attemptText, epochText, path string
		if write {
			attemptText, epochText, path = r.Header.Get("X-Attempt-Id"), r.Header.Get("X-Fencing-Epoch"), r.Header.Get("X-Artifact-Path")
		} else {
			attemptText, epochText, path = r.URL.Query().Get("attempt_id"), r.URL.Query().Get("fencing_epoch"), r.URL.Query().Get("path")
		}
		attempt, err := uuid.Parse(attemptText)
		epoch, e := strconv.ParseInt(epochText, 10, 64)
		if err != nil || e != nil || epoch < 1 || !declaredPath(path) {
			h.fail(w, r, ErrInvalid)
			return
		}
		h.extendStream(w)
		if write {
			sum := r.Header.Get("X-Checksum-SHA256")
			if len(sum) != 64 || r.Header.Get("Content-Type") != "application/octet-stream" {
				h.fail(w, r, ErrInvalid)
				return
			}
			out, err := h.Store.RunnerProjectUpload(r.Context(), token, attempt, epoch, path, sum, http.MaxBytesReader(w, r.Body, MaxPrivateBytes+1))
			var limit *http.MaxBytesError
			if errors.As(err, &limit) {
				err = ErrTooLarge
			}
			if err != nil {
				h.fail(w, r, err)
				return
			}
			httpx.WriteJSON(w, http.StatusCreated, out)
			return
		}
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		v, body, err := h.Store.RunnerProjectDownload(r.Context(), token, attempt, epoch, id, path)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		sendProjectBytes(w, v, body, false)
	}
}
