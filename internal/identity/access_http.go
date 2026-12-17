package identity

import (
	"aproximity.dev/flow/internal/platform/httpx"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"net/http"
)

func (h *Handler) access(w http.ResponseWriter, r *http.Request) {
	org, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	actor := current(r).User.ID
	var result map[string]any
	var err error
	if r.Method == http.MethodGet {
		result, err = h.Service.AccessDirectory(r.Context(), actor, org)
	} else {
		var change AccessChange
		if !h.read(w, r, &change) {
			return
		}
		result, err = h.Service.ChangeAccess(r.Context(), actor, org, change, httpx.RequestID(r.Context()))
	}
	if err != nil {
		if r.Method == http.MethodPost && errors.Is(err, ErrForbidden) {
			_ = h.Service.writeAudit(r.Context(), &actor, "access.change", org.String(), "denied", httpx.RequestID(r.Context()))
		}
		h.fail(w, r, accessError(err))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, 200, result)
}

func (h *Handler) effective(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	actor := current(r).User.ID
	p, orgRole, err := h.Service.visibleProject(r.Context(), actor, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if raw := r.URL.Query().Get("user"); raw != "" {
		if !CanManageOrgMembers(orgRole) {
			h.fail(w, r, ErrForbidden)
			return
		}
		actor, err = uuid.Parse(raw)
		if err != nil {
			h.fail(w, r, &Invalid{})
			return
		}
		p, orgRole, err = h.Service.visibleProject(r.Context(), actor, id)
		if err != nil {
			h.fail(w, r, err)
			return
		}
	}
	var sources json.RawMessage
	err = h.Service.Pool.QueryRow(r.Context(), `SELECT coalesce(jsonb_agg(jsonb_build_object(
 'source',s.source,'role',coalesce(r.name,b.builtin,s.role),'permissions',s.permissions,
 'group_id',g.id,'group_name',g.name)),'[]')
 FROM project_sources s
 LEFT JOIN access_bindings b ON b.id=s.binding_id
 LEFT JOIN access_roles r ON r.id=b.role_id
 LEFT JOIN access_groups g ON g.id=coalesce(b.group_id,b.subject_group)
 WHERE s.project_id=$1 AND s.user_id=$2`, id, actor).Scan(&sources)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, 200, map[string]any{"organization_id": p.OrganizationID, "permissions": p.Permissions, "catalog": projectCatalog, "organization_role": orgRole, "sources": sources})
}

func (h *Handler) audit(w http.ResponseWriter, r *http.Request) {
	if !h.admin(w, r) {
		return
	}
	q := r.URL.Query()
	var rows json.RawMessage
	err := h.Service.Pool.QueryRow(r.Context(), `SELECT coalesce(jsonb_agg(a),'[]') FROM
 (SELECT actor_id,action,split_part(target,'/',1) AS scope,result,request_id,created_at FROM audit_events
 WHERE ($1='' OR actor_id::text=$1) AND ($2='' OR action=$2) AND ($3='' OR result=$3)
 AND ($4='' OR split_part(target,'/',1)=$4)
 AND created_at>=coalesce(nullif($5,'')::timestamptz,'-infinity')
 AND created_at<coalesce(nullif($6,'')::timestamptz,'infinity')
 ORDER BY created_at DESC,id LIMIT 100) a`, q.Get("actor"), q.Get("action"), q.Get("result"), q.Get("scope"), q.Get("from"), q.Get("to")).Scan(&rows)
	if err != nil {
		h.fail(w, r, &Invalid{})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, 200, map[string]any{"items": rows})
}
