package identity

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"aproximity.dev/flow/internal/platform/httpx"
)

// Handler serves the identity API.
type Handler struct {
	Service *Service
	Log     *slog.Logger
	Secure  bool
}

type actor struct {
	User      User
	SessionID uuid.UUID
}

type actorKey struct{}

// Mount registers identity routes on the API router.
func (h *Handler) Mount(r chi.Router) {
	r.Get("/auth/csrf", h.issueCSRF)
	r.Get("/auth/bootstrap", h.bootstrapStatus)
	r.With(h.requireCSRF).Post("/auth/bootstrap", h.bootstrap)
	r.With(h.requireCSRF).Post("/auth/login", h.login)
	r.Group(func(protected chi.Router) {
		protected.Use(h.requireSession)
		protected.Get("/auth/me", h.me)
		protected.Get("/auth/sessions", h.sessions)
		protected.Group(func(write chi.Router) {
			write.Use(h.requireCSRF)
			write.Post("/auth/logout", h.logout)
			write.Patch("/auth/me", h.patchMe)
			write.Post("/auth/password", h.password)
			write.Post("/auth/sessions/{id}/revoke", h.revokeOwnSession)
			write.Post("/users", h.createUser)
			write.Post("/users/{id}/disable", h.disableUser)
			write.Post("/users/{id}/enable", h.enableUser)
			write.Post("/users/{id}/sessions/revoke", h.revokeUserSessions)
			write.Post("/organizations", h.createOrganization)
			write.Post("/organizations/{id}/access", h.access)
			write.Post("/organizations/{id}/members", h.addMember)
			write.Patch("/organizations/{id}/members/{userID}", h.setMemberRole)
			write.Delete("/organizations/{id}/members/{userID}", h.removeMember)
			write.Post("/organizations/{id}/projects", h.createProject)
			write.Post("/projects/{id}/members", h.grantProject)
			write.Delete("/projects/{id}/members/{userID}", h.revokeProject)
		})
		protected.Get("/users", h.listUsers)
		protected.Get("/organizations/{id}/access", h.access)
		protected.Get("/projects/{id}/access", h.effective)
		protected.Get("/projects/{id}/audit", h.projectAudit)
		protected.Get("/admin/audit", h.audit)
		protected.Get("/organizations", h.listOrganizations)
		protected.Get("/organizations/{id}", h.getOrganization)
		protected.Get("/projects", h.listProjects)
		protected.Get("/projects/{id}", h.getProject)
	})
}

func (h *Handler) issueCSRF(w http.ResponseWriter, r *http.Request) {
	token, err := RandomToken(32)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.setCookie(w, CSRFCookie, token, time.Now().Add(12*time.Hour), false)
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"token": token})
}

func (h *Handler) bootstrapStatus(w http.ResponseWriter, r *http.Request) {
	required, err := h.Service.BootstrapRequired(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{
		"required":   required,
		"configured": h.Service.BootstrapToken != "",
	})
}

func (h *Handler) bootstrap(w http.ResponseWriter, r *http.Request) {
	if h.Service.BootstrapToken == "" {
		httpx.NotFound(w, r)
		return
	}
	var body struct {
		Token       string `json:"token"`
		Username    string `json:"username"`
		Email       string `json:"email"`
		DisplayName string `json:"display_name"`
		Password    string `json:"password"`
	}
	if !h.read(w, r, &body) {
		return
	}
	if !SameSecret(body.Token, h.Service.BootstrapToken) {
		httpx.WriteError(w, r, http.StatusUnauthorized, "invalid_bootstrap", "The bootstrap token was not accepted.")
		return
	}
	issued, err := h.Service.Bootstrap(r.Context(), body.Username, body.Email, body.DisplayName, body.Password, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.setSession(w, issued)
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"user": h.sessionUser(issued.User)})
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Remember bool   `json:"remember"`
	}
	if !h.read(w, r, &body) {
		return
	}
	issued, err := h.Service.Login(r.Context(), body.Username, body.Password, body.Remember, clientIP(r), httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.setSession(w, issued)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": h.sessionUser(issued.User)})
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": h.sessionUser(current(r).User)})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	actor := current(r)
	if err := h.Service.Logout(r.Context(), actor.SessionID, actor.User.ID, httpx.RequestID(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	h.clearSession(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) patchMe(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DisplayName string `json:"display_name"`
	}
	if !h.read(w, r, &body) {
		return
	}
	user, err := h.Service.UpdateProfile(r.Context(), current(r).User.ID, body.DisplayName, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": h.sessionUser(user)})
}

func (h *Handler) password(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if !h.read(w, r, &body) {
		return
	}
	issued, err := h.Service.ChangePassword(r.Context(), current(r).User.ID, body.CurrentPassword, body.NewPassword, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.setSession(w, issued)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": h.sessionUser(issued.User)})
}

func (h *Handler) sessions(w http.ResponseWriter, r *http.Request) {
	actor := current(r)
	items, err := h.Service.Sessions(r.Context(), actor.User.ID, actor.SessionID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) revokeOwnSession(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	actor := current(r)
	if err := h.Service.RevokeSession(r.Context(), actor.User.ID, id, httpx.RequestID(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	if id == actor.SessionID {
		h.clearSession(w)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listUsers(w http.ResponseWriter, r *http.Request) {
	if !h.admin(w, r) {
		return
	}
	items, err := h.Service.ListUsers(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createUser(w http.ResponseWriter, r *http.Request) {
	if !h.admin(w, r) {
		return
	}
	var body struct {
		Username     string `json:"username"`
		Email        string `json:"email"`
		DisplayName  string `json:"display_name"`
		PlatformRole string `json:"platform_role"`
	}
	if !h.read(w, r, &body) {
		return
	}
	user, password, err := h.Service.CreateUser(r.Context(), current(r).User.ID, body.Username, body.Email, body.DisplayName, body.PlatformRole, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"user": user, "temporary_password": password})
}

func (h *Handler) disableUser(w http.ResponseWriter, r *http.Request) {
	h.userStatus(w, r, true)
}

func (h *Handler) enableUser(w http.ResponseWriter, r *http.Request) {
	h.userStatus(w, r, false)
}

func (h *Handler) userStatus(w http.ResponseWriter, r *http.Request, disable bool) {
	if !h.admin(w, r) {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var err error
	if disable {
		err = h.Service.DisableUser(r.Context(), current(r).User.ID, id, httpx.RequestID(r.Context()))
	} else {
		err = h.Service.EnableUser(r.Context(), current(r).User.ID, id, httpx.RequestID(r.Context()))
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) revokeUserSessions(w http.ResponseWriter, r *http.Request) {
	if !h.admin(w, r) {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := h.Service.RevokeUserSessions(r.Context(), current(r).User.ID, id, httpx.RequestID(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listOrganizations(w http.ResponseWriter, r *http.Request) {
	items, err := h.Service.ListOrganizations(r.Context(), current(r).User.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createOrganization(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if !h.read(w, r, &body) {
		return
	}
	org, err := h.Service.CreateOrganization(r.Context(), current(r).User.ID, body.Name, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, org)
}

func (h *Handler) getOrganization(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	org, members, err := h.Service.Members(r.Context(), current(r).User.ID, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"organization": org, "members": members})
}

func (h *Handler) addMember(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Username string `json:"username"`
		Role     string `json:"role"`
	}
	if !h.read(w, r, &body) {
		return
	}
	if err := h.Service.AddMember(r.Context(), current(r).User.ID, id, body.Username, body.Role, httpx.RequestID(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) setMemberRole(w http.ResponseWriter, r *http.Request) {
	orgID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	userID, ok := pathID(w, r, "userID")
	if !ok {
		return
	}
	var body struct {
		Role string `json:"role"`
	}
	if !h.read(w, r, &body) {
		return
	}
	if err := h.Service.SetMemberRole(r.Context(), current(r).User.ID, orgID, userID, body.Role, httpx.RequestID(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) removeMember(w http.ResponseWriter, r *http.Request) {
	orgID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	userID, ok := pathID(w, r, "userID")
	if !ok {
		return
	}
	if err := h.Service.RemoveMember(r.Context(), current(r).User.ID, orgID, userID, httpx.RequestID(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listProjects(w http.ResponseWriter, r *http.Request) {
	items, err := h.Service.ListProjects(r.Context(), current(r).User.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createProject(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if !h.read(w, r, &body) {
		return
	}
	project, err := h.Service.CreateProject(r.Context(), current(r).User.ID, id, body.Name, httpx.RequestID(r.Context()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, project)
}

func (h *Handler) getProject(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	project, members, err := h.Service.ProjectMembers(r.Context(), current(r).User.ID, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"project": project, "members": members})
}

func (h *Handler) grantProject(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Username string `json:"username"`
		Role     string `json:"role"`
	}
	if !h.read(w, r, &body) {
		return
	}
	if err := h.Service.GrantProject(r.Context(), current(r).User.ID, id, body.Username, body.Role, httpx.RequestID(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) revokeProject(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	userID, ok := pathID(w, r, "userID")
	if !ok {
		return
	}
	if err := h.Service.RevokeProject(r.Context(), current(r).User.ID, projectID, userID, httpx.RequestID(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(SessionCookie)
		if err != nil || cookie.Value == "" {
			httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
			return
		}
		user, sessionID, err := h.Service.LookupSession(r.Context(), cookie.Value)
		if err != nil {
			h.clearSession(w)
			httpx.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
			return
		}
		ctx := contextWithActor(r, actor{User: user, SessionID: sessionID})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (h *Handler) requireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(CSRFCookie)
		header := r.Header.Get("X-CSRF-Token")
		if err != nil || cookie.Value == "" || header == "" || !SameSecret(header, cookie.Value) {
			httpx.WriteError(w, r, http.StatusForbidden, "csrf", "The request could not be verified.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) admin(w http.ResponseWriter, r *http.Request) bool {
	if current(r).User.PlatformRole != "admin" {
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You do not have permission for this action.")
		return false
	}
	return true
}

func (h *Handler) read(w http.ResponseWriter, r *http.Request, dest any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dest); err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid", "The request is not valid.")
		return false
	}
	return true
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var invalid *Invalid
	switch {
	case errors.As(err, &invalid):
		fields := make([]httpx.FieldError, len(invalid.Fields))
		for i, field := range invalid.Fields {
			fields[i] = httpx.FieldError{Field: field.Field, Code: field.Code, Message: field.Message}
		}
		httpx.WriteJSON(w, http.StatusBadRequest, httpx.ErrorBody{
			Code: "invalid", Message: "The request is not valid.", RequestID: httpx.RequestID(r.Context()), FieldErrors: fields,
		})
	case errors.Is(err, ErrNotFound):
		httpx.NotFound(w, r)
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, r, http.StatusConflict, "conflict", "That value is already in use.")
	case errors.Is(err, ErrInvalidCredentials):
		httpx.WriteError(w, r, http.StatusUnauthorized, "invalid_credentials", "The username or password was not accepted.")
	case errors.Is(err, ErrBootstrapClosed):
		httpx.WriteError(w, r, http.StatusConflict, "bootstrap_closed", "Setup has already been completed.")
	case errors.Is(err, ErrLastAdmin):
		httpx.WriteError(w, r, http.StatusConflict, "last_admin", "The last active administrator cannot be disabled.")
	case errors.Is(err, ErrLastOwner):
		httpx.WriteError(w, r, http.StatusConflict, "last_owner", "The last organization owner cannot be removed.")
	case errors.Is(err, ErrSelf):
		httpx.WriteError(w, r, http.StatusConflict, "cannot_disable_self", "Disable another administrator instead of your own account.")
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "You do not have permission for this action.")
	case errors.Is(err, ErrRateLimited):
		httpx.WriteError(w, r, http.StatusTooManyRequests, "rate_limited", "Too many attempts. Wait and try again.")
	default:
		if h.Log != nil {
			h.Log.Error("identity", "request_id", httpx.RequestID(r.Context()), "error", err.Error())
		}
		httpx.WriteError(w, r, http.StatusInternalServerError, "internal_error", "The server could not complete the request.")
	}
}

func (h *Handler) setSession(w http.ResponseWriter, issued IssuedSession) {
	h.setCookie(w, SessionCookie, issued.Token, issued.Expires, true)
}

func (h *Handler) clearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: h.Secure, SameSite: http.SameSiteLaxMode})
}

func (h *Handler) setCookie(w http.ResponseWriter, name, value string, expires time.Time, httpOnly bool) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", Expires: expires, HttpOnly: httpOnly, Secure: h.Secure, SameSite: http.SameSiteLaxMode,
	})
}

func current(r *http.Request) actor {
	value, _ := r.Context().Value(actorKey{}).(actor)
	return value
}

func contextWithActor(r *http.Request, value actor) context.Context {
	return context.WithValue(r.Context(), actorKey{}, value)
}

func pathID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		httpx.NotFound(w, r)
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) sessionUser(u User) User {
	u.Capabilities = []string{"organization.create"}
	if u.PlatformRole == "admin" {
		u.Capabilities = append(u.Capabilities, "platform.admin.access", "platform.audit.read")
	}
	if h.Service.hierarchy() {
		u.Capabilities = append(u.Capabilities, "hierarchy.enabled")
	}
	return u
}
