package identity

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/platform/httpx"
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

func (h *Handler) projectAudit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	project, _, err := h.Service.visibleProject(r.Context(), current(r).User.ID, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if !project.Allows(PermAuditRead) {
		h.fail(w, r, ErrForbidden)
		return
	}
	h.writeAudit(w, r, &id)
}

func (h *Handler) audit(w http.ResponseWriter, r *http.Request) {
	if !h.admin(w, r) {
		return
	}
	h.writeAudit(w, r, nil)
}

func (h *Handler) writeAudit(w http.ResponseWriter, r *http.Request, projectID *uuid.UUID) {
	q := r.URL.Query()
	export := q.Get("export") == "csv"
	limit := 50
	if export {
		limit = 1000
	}
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		max := 100
		if export {
			max = 1000
		}
		if err != nil || n < 1 || n > max {
			h.fail(w, r, &Invalid{})
			return
		}
		limit = n
	}
	var cursorTime *time.Time
	var cursorID *uuid.UUID
	if raw := q.Get("cursor"); raw != "" {
		stamp, id, ok := splitCursor(raw)
		if !ok {
			h.fail(w, r, &Invalid{})
			return
		}
		cursorTime, cursorID = &stamp, &id
	}
	rows, err := h.Service.Pool.Query(r.Context(), `SELECT id,actor_id,action,target,split_part(target,'/',1) AS scope,result,request_id,created_at
 FROM audit_events
 WHERE ($1='' OR actor_id::text=$1) AND ($2='' OR action=$2) AND ($3='' OR result=$3)
 AND ($4='' OR split_part(target,'/',1)=$4)
 AND created_at>=coalesce(nullif($5,'')::timestamptz,'-infinity')
 AND created_at<coalesce(nullif($6,'')::timestamptz,'infinity')
 AND ($7::timestamptz IS NULL OR (created_at, id) < ($7::timestamptz, $8::uuid))
 AND ($10::uuid IS NULL OR `+projectAuditMatch+`)
 ORDER BY created_at DESC, id DESC LIMIT $9`, q.Get("actor"), q.Get("action"), q.Get("result"), q.Get("scope"), q.Get("from"), q.Get("to"), cursorTime, cursorID, limit+1, projectID)
	if err != nil {
		h.fail(w, r, &Invalid{})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id uuid.UUID
		var actorID *uuid.UUID
		var action, target, scope, result, requestID string
		var created time.Time
		if err := rows.Scan(&id, &actorID, &action, &target, &scope, &result, &requestID, &created); err != nil {
			h.fail(w, r, err)
			return
		}
		item := map[string]any{"id": id, "action": action, "target": target, "scope": scope, "result": result, "request_id": requestID, "created_at": created}
		if actorID != nil {
			item["actor_id"] = *actorID
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		h.fail(w, r, err)
		return
	}
	next := ""
	if len(items) > limit {
		last := items[limit-1]
		items = items[:limit]
		next = last["created_at"].(time.Time).UTC().Format(time.RFC3339Nano) + "/" + last["id"].(uuid.UUID).String()
	}
	w.Header().Set("Cache-Control", "no-store")
	if export {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="audit.csv"`)
		writer := csv.NewWriter(w)
		_ = writer.Write([]string{"id", "created_at", "actor_id", "action", "target", "scope", "result", "request_id"})
		for _, item := range items {
			actorID := ""
			if value, ok := item["actor_id"].(uuid.UUID); ok {
				actorID = value.String()
			}
			_ = writer.Write([]string{
				item["id"].(uuid.UUID).String(),
				item["created_at"].(time.Time).UTC().Format(time.RFC3339Nano),
				actorID,
				item["action"].(string),
				item["target"].(string),
				item["scope"].(string),
				item["result"].(string),
				item["request_id"].(string),
			})
		}
		writer.Flush()
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"items": items, "next_cursor": next})
}

// projectAuditMatch keeps a project reader inside that project's events.
// Platform, organization, and foreign-project targets stay hidden.
const projectAuditMatch = `(
 target=$10::text OR target LIKE $10::text || ':%' OR target LIKE $10::text || '/%'
 OR split_part(target,'/',1)=$10::text
 OR EXISTS (SELECT 1 FROM pipeline_runs r WHERE r.project_id=$10 AND (r.id::text=audit_events.target OR audit_events.target LIKE r.id::text || '%'))
 OR EXISTS (SELECT 1 FROM job_runs j JOIN pipeline_runs r ON r.id=j.pipeline_id WHERE r.project_id=$10 AND (j.id::text=audit_events.target OR audit_events.target LIKE j.id::text || '%'))
 OR EXISTS (SELECT 1 FROM pipeline_schedules s WHERE s.project_id=$10 AND s.id::text=audit_events.target)
 OR EXISTS (SELECT 1 FROM environments e WHERE e.project_id=$10 AND (e.id::text=audit_events.target OR audit_events.target LIKE e.id::text || '%'))
 OR EXISTS (SELECT 1 FROM pipeline_definitions d WHERE d.project_id=$10 AND d.id::text=audit_events.target)
)`

func splitCursor(raw string) (time.Time, uuid.UUID, bool) {
	stamp, id, ok := cutLast(raw, '/')
	if !ok {
		return time.Time{}, uuid.Nil, false
	}
	parsed, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil {
		parsed, err = time.Parse(time.RFC3339, stamp)
	}
	if err != nil {
		return time.Time{}, uuid.Nil, false
	}
	uid, err := uuid.Parse(id)
	if err != nil {
		return time.Time{}, uuid.Nil, false
	}
	return parsed, uid, true
}

func cutLast(raw string, sep byte) (string, string, bool) {
	for i := len(raw) - 1; i >= 0; i-- {
		if raw[i] == sep {
			return raw[:i], raw[i+1:], true
		}
	}
	return "", "", false
}
