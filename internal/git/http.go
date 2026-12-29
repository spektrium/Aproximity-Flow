package git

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

// Handler serves Git connections and the provider webhook.
type Handler struct {
	Store *Store
	Log   *slog.Logger
}

// Mount registers the session routes.
func (h *Handler) Mount(r chi.Router) {
	r.Group(func(protected chi.Router) {
		protected.Use(h.requireSession)
		protected.Get("/organizations/{id}/integrations", h.list)
		protected.Get("/integrations/{id}", h.get)
		protected.Get("/integrations/{id}/deliveries", h.deliveries)
		protected.Get("/integrations/{id}/repos", h.repos)
		protected.Get("/integrations/{id}/orgs", h.orgs)
		protected.Get("/integrations/{id}/bindings", h.bindings)
		protected.Get("/projects/{id}/protected-refs", h.protectedRefs)
		protected.Group(func(write chi.Router) {
			write.Use(h.requireCSRF)
			write.Post("/organizations/{id}/integrations", h.create)
			write.Post("/organizations/{id}/integrations/probe", h.probe)
			write.Post("/organizations/{id}/repositories", h.manual)
			write.Post("/integrations/{id}/test", h.test)
			write.Post("/integrations/{id}/rotate", h.rotate)
			write.Post("/integrations/{id}/disable", h.disable)
			write.Post("/integrations/{id}/delete", h.remove)
			write.Post("/integrations/{id}/sync", h.sync)
			write.Post("/integrations/{id}/import", h.importRepo)
			write.Post("/integrations/{id}/webhook/rotate", h.rotateWebhook)
			write.Post("/integrations/{id}/webhook/repair", h.repairWebhook)
			write.Put("/projects/{id}/protected-refs", h.setProtectedRefs)
			write.Post("/projects/{id}/source-switch/preview", h.sourceSwitch(true))
			write.Post("/projects/{id}/source-switch", h.sourceSwitch(false))
		})
	})
}

// MountProtocol registers the unsigned webhook on the server root.
func (h *Handler) MountProtocol(r chi.Router) {
	r.Post("/hooks/{id}", h.hook)
	r.Post("/hooks/{id}/{epoch}", h.hook)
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
	for i := range items {
		items[i].WebhookURL = h.hookURL(r, items[i].ID)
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
	orgID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Provider string `json:"provider"`
		AuthType string `json:"auth_type"`
		Name     string `json:"name"`
		BaseURL  string `json:"base_url"`
		Token    string `json:"token"`
		CAPEM    string `json:"ca_pem"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	item, err := h.Store.Create(r.Context(), actor, orgID, Connect{Provider: body.Provider, AuthType: body.AuthType, Name: body.Name, BaseURL: body.BaseURL, Token: body.Token, CAPEM: body.CAPEM}, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	item.WebhookURL = h.hookURL(r, item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) probe(w http.ResponseWriter, r *http.Request) {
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
		Provider string `json:"provider"`
		BaseURL  string `json:"base_url"`
		Token    string `json:"token"`
		CAPEM    string `json:"ca_pem"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := h.Store.requireAdmin(r.Context(), actor, orgID); err != nil {
		h.fail(w, r, err)
		return
	}
	base, err := authorizeURL(r.Context(), body.BaseURL, h.Store.Allow)
	if err != nil || !providerOK(body.Provider) || body.Token == "" {
		h.fail(w, r, ErrInvalid)
		return
	}
	client, err := newClient(h.Store.Allow, body.CAPEM)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	info, err := probeProvider(r.Context(), client, body.Provider, base, body.Token)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if info.CatalogError != nil {
		h.fail(w, r, info.CatalogError)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"capabilities": info.Capabilities, "repos": info.Repos})
}

func (h *Handler) test(w http.ResponseWriter, r *http.Request) {
	h.action(w, r, func(actor, id uuid.UUID) (any, int, error) {
		item, err := h.Store.Test(r.Context(), actor, id)
		if err == nil {
			item.WebhookURL = h.hookURL(r, item.ID)
		}
		return item, http.StatusOK, err
	})
}

func (h *Handler) rotate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	h.action(w, r, func(actor, id uuid.UUID) (any, int, error) {
		err := h.Store.Rotate(r.Context(), actor, id, body.Token, httpx.RequestID(r.Context()))
		return nil, http.StatusNoContent, err
	})
}

func (h *Handler) disable(w http.ResponseWriter, r *http.Request) {
	h.action(w, r, func(actor, id uuid.UUID) (any, int, error) {
		err := h.Store.Disable(r.Context(), actor, id, httpx.RequestID(r.Context()))
		return nil, http.StatusNoContent, err
	})
}

func (h *Handler) sync(w http.ResponseWriter, r *http.Request) {
	h.action(w, r, func(actor, id uuid.UUID) (any, int, error) {
		repos, err := h.Store.Sync(r.Context(), actor, id)
		return map[string]any{"items": repos}, http.StatusOK, err
	})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	h.action(w, r, func(actor, id uuid.UUID) (any, int, error) {
		item, err := h.Store.Get(r.Context(), actor, id)
		if err == nil {
			item.WebhookURL = h.hookURL(r, item.ID)
		}
		return item, http.StatusOK, err
	})
}

func (h *Handler) orgs(w http.ResponseWriter, r *http.Request) {
	h.action(w, r, func(actor, id uuid.UUID) (any, int, error) {
		items, err := h.Store.Orgs(r.Context(), actor, id)
		if items == nil {
			items = []string{}
		}
		return map[string]any{"items": items}, http.StatusOK, err
	})
}

func (h *Handler) bindings(w http.ResponseWriter, r *http.Request) {
	h.action(w, r, func(actor, id uuid.UUID) (any, int, error) {
		items, err := h.Store.Bindings(r.Context(), actor, id)
		if items == nil {
			items = []Binding{}
		}
		return map[string]any{"items": items}, http.StatusOK, err
	})
}

func (h *Handler) repos(w http.ResponseWriter, r *http.Request) {
	h.action(w, r, func(actor, id uuid.UUID) (any, int, error) {
		query := r.URL.Query()
		page, perPage := 0, 0
		if raw := query.Get("page"); raw != "" {
			page = atoi(raw)
		}
		if raw := query.Get("per_page"); raw != "" {
			perPage = atoi(raw)
		}
		pageResult, err := h.Store.Search(r.Context(), actor, id, RepoQuery{
			Q: query.Get("q"), Page: page, PerPage: perPage, Org: query.Get("org"),
			Visibility: query.Get("visibility"), Archived: query.Get("archived"),
		})
		return pageResult, http.StatusOK, err
	})
}

func (h *Handler) protectedRefs(w http.ResponseWriter, r *http.Request) {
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
	refs, err := h.Store.ProtectedRefs(r.Context(), actor, projectID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"refs": refs})
}

func (h *Handler) setProtectedRefs(w http.ResponseWriter, r *http.Request) {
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
		Refs []string `json:"refs"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := h.Store.SetProtectedRefs(r.Context(), actor, projectID, body.Refs, httpx.RequestID(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	refs, err := h.Store.ProtectedRefs(r.Context(), actor, projectID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"refs": refs})
}

func (h *Handler) importRepo(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ExternalID    string    `json:"external_id"`
		ProjectID     uuid.UUID `json:"project_id"`
		CreateProject bool      `json:"create_project"`
		Items         []struct {
			ExternalID    string    `json:"external_id"`
			ProjectID     uuid.UUID `json:"project_id"`
			CreateProject bool      `json:"create_project"`
		} `json:"items"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	h.action(w, r, func(actor, id uuid.UUID) (any, int, error) {
		if len(body.Items) == 0 {
			if body.ExternalID == "" || (body.ProjectID == uuid.Nil && !body.CreateProject) {
				return nil, 0, ErrInvalid
			}
			err := h.Store.Import(r.Context(), actor, id, body.ProjectID, body.ExternalID, httpx.RequestID(r.Context()), body.CreateProject)
			return nil, http.StatusNoContent, err
		}
		type result struct {
			ExternalID string `json:"external_id"`
			Status     string `json:"status"`
			Code       string `json:"code,omitempty"`
			Hook       string `json:"hook_status,omitempty"`
		}
		ctx := r.Context()
		catalog, err := h.Store.catalog(ctx, actor, id)
		if err != nil {
			return nil, 0, err
		}
		results := make([]result, 0, len(body.Items))
		for _, item := range body.Items {
			row := result{ExternalID: item.ExternalID, Status: "error"}
			err := h.Store.importRepo(ctx, actor, catalog, item.ProjectID, item.ExternalID, httpx.RequestID(ctx), item.CreateProject)
			switch {
			case err == nil:
				row.Status = "imported"
				var active bool
				err = h.Store.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM webhook_registrations w JOIN repositories r ON r.id=w.repository_id WHERE r.integration_id=$1 AND r.external_id=$2 AND w.status='active')`, id, item.ExternalID).Scan(&active)
				if err == nil && active {
					row.Hook = "active"
				} else {
					row.Hook = "setup_required"
				}
			default:
				row.Code = importCode(err)
			}
			results = append(results, row)
		}
		return map[string]any{"items": results}, http.StatusOK, nil
	})
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Webhooks *bool `json:"webhooks"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	drop := true
	if body.Webhooks != nil {
		drop = *body.Webhooks
	}
	h.action(w, r, func(actor, id uuid.UUID) (any, int, error) {
		err := h.Store.Delete(r.Context(), actor, id, drop, httpx.RequestID(r.Context()))
		return nil, http.StatusNoContent, err
	})
}

func (h *Handler) rotateWebhook(w http.ResponseWriter, r *http.Request) {
	h.action(w, r, func(actor, id uuid.UUID) (any, int, error) {
		secret, err := h.Store.RotateWebhook(r.Context(), actor, id, httpx.RequestID(r.Context()))
		// Once committed, the new signing secret must be returned even on partial repair.
		if secret == "" {
			return nil, 0, err
		}
		return map[string]any{"webhook_secret": secret, "repair_required": err != nil}, http.StatusOK, nil
	})
}

func (h *Handler) repairWebhook(w http.ResponseWriter, r *http.Request) {
	h.action(w, r, func(actor, id uuid.UUID) (any, int, error) {
		err := h.Store.RepairHooks(r.Context(), actor, id)
		return nil, http.StatusNoContent, err
	})
}

func (h *Handler) manual(w http.ResponseWriter, r *http.Request) {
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
		ProjectID uuid.UUID `json:"project_id"`
		CloneURL  string    `json:"clone_url"`
		Name      string    `json:"name"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	item, err := h.Store.ConnectManual(r.Context(), actor, orgID, body.ProjectID, body.CloneURL, body.Name, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) deliveries(w http.ResponseWriter, r *http.Request) {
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
	items, err := h.Store.Deliveries(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) hook(w http.ResponseWriter, r *http.Request) {
	if !h.gate(w, r) {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		h.fail(w, r, ErrInvalid)
		return
	}
	signature := r.Header.Get("X-Forgejo-Signature")
	if signature == "" {
		signature = r.Header.Get("X-Gitea-Signature")
	}
	if signature == "" {
		signature = trimSignaturePrefix(r.Header.Get("X-Hub-Signature-256"))
	}
	event := r.Header.Get("X-Forgejo-Event")
	if event == "" {
		event = r.Header.Get("X-Gitea-Event")
	}
	if event == "" {
		event = r.Header.Get("X-GitHub-Event")
	}
	delivery := r.Header.Get("X-Forgejo-Delivery")
	if delivery == "" {
		delivery = r.Header.Get("X-Gitea-Delivery")
	}
	if delivery == "" {
		delivery = r.Header.Get("X-GitHub-Delivery")
	}
	var epoch *uuid.UUID
	if chi.URLParam(r, "epoch") != "" {
		value, ok := pathID(w, r, "epoch")
		if !ok {
			return
		}
		epoch = &value
	}
	err = h.Store.receive(r.Context(), id, epoch, event, delivery, signature, body)
	if errors.Is(err, ErrDuplicate) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"detail": "duplicate"})
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"detail": "accepted"})
}

func (h *Handler) action(w http.ResponseWriter, r *http.Request, fn func(uuid.UUID, uuid.UUID) (any, int, error)) {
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
	body, status, err := fn(actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if status == http.StatusNoContent {
		w.WriteHeader(status)
		return
	}
	httpx.WriteJSON(w, status, body)
}

func (h *Handler) gate(w http.ResponseWriter, r *http.Request) bool {
	if features.Enabled("integrations") {
		return true
	}
	httpx.NotFound(w, r)
	return false
}

func (h *Handler) hookURL(_ *http.Request, id uuid.UUID) string {
	if strings.TrimSpace(h.Store.PublicURL) == "" {
		return ""
	}
	return strings.TrimRight(h.Store.PublicURL, "/") + "/hooks/" + id.String()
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

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, identity.ErrNotFound):
		httpx.NotFound(w, r)
	case errors.Is(err, ErrForbidden), errors.Is(err, identity.ErrForbidden):
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You do not have permission for this action.")
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, r, http.StatusConflict, "conflict", "The connection changed. Refresh and try again.")
	case errors.Is(err, ErrInvalid):
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
	case errors.Is(err, ErrUnauthenticated):
		w.Header().Set("X-Aflow-Git-Error", "credential_rejected")
		httpx.WriteError(w, r, http.StatusUnauthorized, "git_credential_rejected", "The Git token was rejected.")
	case errors.Is(err, ErrUnavailable):
		httpx.WriteError(w, r, http.StatusServiceUnavailable, "unavailable", "Git operation unavailable. Check connection and permissions.")
	default:
		if h.Log != nil {
			h.Log.Error("git", "request_id", httpx.RequestID(r.Context()), "reason", "internal_error")
		}
		httpx.WriteError(w, r, http.StatusInternalServerError, "internal_error", "The server could not complete the request.")
	}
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

func atoi(raw string) int {
	n := 0
	for _, r := range raw {
		if r < '0' || r > '9' || n > 100000 {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func importCode(err error) string {
	switch {
	case errors.Is(err, ErrConflict):
		return "conflict"
	case errors.Is(err, ErrNotFound), errors.Is(err, identity.ErrNotFound):
		return "not_found"
	case errors.Is(err, ErrForbidden), errors.Is(err, identity.ErrForbidden):
		return "forbidden"
	case errors.Is(err, ErrInvalid):
		return "invalid"
	default:
		return "unavailable"
	}
}
