package identity

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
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

type auditEvent struct {
	ID      uuid.UUID  `json:"id"`
	Created time.Time  `json:"created_at"`
	Actor   *uuid.UUID `json:"actor_id,omitempty"`
	Action  string     `json:"action"`
	Target  string     `json:"target"`
	Scope   string     `json:"scope"`
	Result  string     `json:"result"`
	Request string     `json:"request_id"`
}

func spreadsheetText(value string) string {
	trimmed := strings.TrimSpace(value)
	if strings.HasPrefix(value, "\t") || strings.HasPrefix(value, "\r") || strings.HasPrefix(value, "\n") || (trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0]))) {
		return "'" + value
	}
	return value
}

func (h *Handler) writeAudit(w http.ResponseWriter, r *http.Request, projectID *uuid.UUID) {
	q := r.URL.Query()
	export := q.Get("export") == "csv"
	if q.Get("export") != "" && !export {
		h.fail(w, r, &Invalid{})
		return
	}
	for _, key := range []string{"from", "to"} {
		if raw := q.Get(key); raw != "" {
			if _, err := time.Parse(time.RFC3339Nano, raw); err != nil {
				h.fail(w, r, &Invalid{})
				return
			}
		}
	}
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
 AND ($10::uuid IS NULL OR project_id=$10)
 ORDER BY created_at DESC, id DESC LIMIT $9`, q.Get("actor"), q.Get("action"), q.Get("result"), q.Get("scope"), q.Get("from"), q.Get("to"), cursorTime, cursorID, limit+1, projectID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	defer rows.Close()
	items := []auditEvent{}
	for rows.Next() {
		var e auditEvent
		if err := rows.Scan(&e.ID, &e.Actor, &e.Action, &e.Target, &e.Scope, &e.Result, &e.Request, &e.Created); err != nil {
			h.fail(w, r, err)
			return
		}
		items = append(items, e)
	}
	if err := rows.Err(); err != nil {
		h.fail(w, r, err)
		return
	}
	next := ""
	if len(items) > limit {
		items = items[:limit]
		last := items[limit-1]
		next = last.Created.UTC().Format(time.RFC3339Nano) + "/" + last.ID.String()
	}
	w.Header().Set("Cache-Control", "no-store")
	if export {
		if next != "" {
			w.Header().Set("X-Next-Cursor", next)
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="audit.csv"`)
		writer := csv.NewWriter(w)
		records := [][]string{{"id", "created_at", "actor_id", "action", "target", "scope", "result", "request_id"}}
		for _, e := range items {
			actor := ""
			if e.Actor != nil {
				actor = e.Actor.String()
			}
			records = append(records, []string{e.ID.String(), e.Created.UTC().Format(time.RFC3339Nano), actor, spreadsheetText(e.Action), spreadsheetText(e.Target), spreadsheetText(e.Scope), spreadsheetText(e.Result), spreadsheetText(e.Request)})
		}
		if err := writer.WriteAll(records); err != nil {
			h.Log.Error("audit export write failed", "request_id", httpx.RequestID(r.Context()))
		}
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"items": items, "next_cursor": next})
}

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
