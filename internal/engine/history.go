package engine

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/platform/httpx"
)

type HistoryFilter struct {
	Project, Definition, Status, Search, Ref string
	Page                                     int
	Since                                    *time.Time
}

type HistoryRow struct {
	Run
	ProjectName string `json:"project_name"`
	JobCount    int    `json:"job_count"`
}

func (h *Handler) history(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	org, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	q := r.URL.Query()
	page := 1
	if q.Has("page") {
		page, _ = strconv.Atoi(q.Get("page"))
	}
	status := q.Get("status")
	if page < 1 || page > 1000000 || (status != "" && status != "running" && status != "failed" && status != "manual") {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_field", "Invalid page or status")
		return
	}
	var since *time.Time
	var activity []DailyRuns
	if q.Has("days") {
		days, _ := strconv.Atoi(q.Get("days"))
		if (days != 7 && days != 30) || len(q) != 1 {
			httpx.WriteError(w, r, http.StatusBadRequest, "invalid_field", "Use days=7 or days=30 without other filters")
			return
		}
		first := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 1-days)
		since = &first
		var err error
		activity, err = h.Store.Activity(r.Context(), actor, org, first)
		if err != nil {
			h.fail(w, r, err)
			return
		}
	}
	items, more, err := h.Store.History(r.Context(), actor, org, HistoryFilter{
		Project: q.Get("project"), Definition: q.Get("definition"), Status: status, Search: strings.TrimPrefix(strings.TrimSpace(q.Get("q")), "#"), Ref: q.Get("ref"), Page: page, Since: since})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, struct {
		Items    []HistoryRow `json:"items"`
		More     bool         `json:"has_more"`
		Activity []DailyRuns  `json:"activity,omitempty"`
	}{items, more, activity})
}

func (h *Handler) accessibleHistory(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	filter, since, activityDays, ok := parseHistoryQuery(w, r)
	if !ok {
		return
	}
	var activity []DailyRuns
	var active *int
	if activityDays {
		var err error
		activity, err = h.Store.ActivityAccessible(r.Context(), actor, *since)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		count, err := h.Store.ActiveAccessible(r.Context(), actor)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		active = &count
	}
	items, more, err := h.Store.HistoryAccessible(r.Context(), actor, filter)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, struct {
		Items      []HistoryRow `json:"items"`
		More       bool         `json:"has_more"`
		Activity   []DailyRuns  `json:"activity,omitempty"`
		Active     *int         `json:"active,omitempty"`
		RangeStart *time.Time   `json:"range_start,omitempty"`
	}{items, more, activity, active, since})
}

func (h *Handler) attention(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	page := 1
	if r.URL.Query().Has("page") {
		page, _ = strconv.Atoi(r.URL.Query().Get("page"))
	}
	project := r.URL.Query().Get("project")
	reason := r.URL.Query().Get("reason")
	mine := r.URL.Query().Get("mine") == "1" || r.URL.Query().Get("mine") == "true"
	if page < 1 || page > 1000000 || (project != "" && !validProjectFilter(project)) || (reason != "" && reason != "approval" && reason != "manual" && reason != "failed" && reason != "unknown") {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_field", "Invalid page or project")
		return
	}
	items, more, total, err := h.Store.Attention(r.Context(), actor, AttentionFilter{Page: page, Project: project, Reason: reason, Mine: mine})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, struct {
		Items []AttentionItem `json:"items"`
		More  bool            `json:"has_more"`
		Total int             `json:"total"`
	}{items, more, total})
}

type SearchHit struct {
	Kind      string    `json:"kind"`
	ID        uuid.UUID `json:"id"`
	ProjectID uuid.UUID `json:"project_id"`
	Label     string    `json:"label"`
	Path      string    `json:"path,omitempty"`
}

func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	q := strings.TrimSpace(strings.TrimPrefix(r.URL.Query().Get("q"), "#"))
	if q == "" || len(q) > 120 {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": []SearchHit{}})
		return
	}
	items, err := h.Store.Search(r.Context(), actor, q)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Store) Search(ctx context.Context, actor uuid.UUID, q string) ([]SearchHit, error) {
	rows, err := s.Pool.Query(ctx, `
 SELECT 'run', r.id, r.project_id, concat('#', r.number, ' ', coalesce(s.compiled->>'name', p.name)), ''
 FROM pipeline_runs r
 JOIN pipeline_snapshots s ON s.id=r.snapshot_id
 JOIN projects p ON p.id=r.project_id
 LEFT JOIN memberships m ON m.organization_id=p.organization_id AND m.user_id=$1
 LEFT JOIN effective_project_memberships pm ON pm.project_id=p.id AND pm.user_id=$1
 WHERE (m.role IN ('owner','admin') OR pm.role IN ('read','write','admin')) AND EXISTS (SELECT FROM users WHERE id=$1 AND status='active')
   AND strpos(lower(concat_ws(' ', p.name, r.number, r.sha, s.compiled->>'name', r.git_ref)), lower($2))>0
 ORDER BY r.created_at DESC, r.id DESC
 LIMIT 8`, actor, q)
	if err != nil {
		return nil, err
	}
	items := []SearchHit{}
	for rows.Next() {
		var item SearchHit
		if err := rows.Scan(&item.Kind, &item.ID, &item.ProjectID, &item.Label, &item.Path); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	defs, err := s.Pool.Query(ctx, `
 SELECT d.id, d.project_id, p.name || ' · ' || d.name, d.path
 FROM pipeline_definitions d
 JOIN projects p ON p.id=d.project_id
 LEFT JOIN memberships m ON m.organization_id=p.organization_id AND m.user_id=$1
 LEFT JOIN effective_project_memberships pm ON pm.project_id=p.id AND pm.user_id=$1
 WHERE (m.role IN ('owner','admin') OR pm.role IN ('read','write','admin')) AND EXISTS (SELECT FROM users WHERE id=$1 AND status='active')
   AND (m.role IN ('owner','admin') OR coalesce(pm.permissions, ARRAY[]::text[]) && ARRAY['pipeline.read'] OR pm.role IN ('read','write','admin'))
   AND strpos(lower(concat_ws(' ', d.name, d.path, p.name)), lower($2))>0
 ORDER BY d.updated_at DESC, d.id DESC
 LIMIT 8`, actor, q)
	if err != nil {
		return nil, err
	}
	defer defs.Close()
	for defs.Next() {
		var item SearchHit
		item.Kind = "definition"
		if err := defs.Scan(&item.ID, &item.ProjectID, &item.Label, &item.Path); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, defs.Err()
}

func parseHistoryQuery(w http.ResponseWriter, r *http.Request) (HistoryFilter, *time.Time, bool, bool) {
	q := r.URL.Query()
	page := 1
	if q.Has("page") {
		page, _ = strconv.Atoi(q.Get("page"))
	}
	status := q.Get("status")
	if page < 1 || page > 1000000 || (status != "" && status != "running" && status != "failed" && status != "manual") {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_field", "Invalid page or status")
		return HistoryFilter{}, nil, false, false
	}
	var since *time.Time
	activityDays := false
	if q.Has("days") {
		days, _ := strconv.Atoi(q.Get("days"))
		if (days != 7 && days != 30) || len(q) != 1 {
			httpx.WriteError(w, r, http.StatusBadRequest, "invalid_field", "Use days=7 or days=30 without other filters")
			return HistoryFilter{}, nil, false, false
		}
		first := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 1-days)
		since = &first
		activityDays = true
	}
	return HistoryFilter{
		Project: q.Get("project"), Definition: q.Get("definition"), Status: status,
		Search: strings.TrimPrefix(strings.TrimSpace(q.Get("q")), "#"), Ref: q.Get("ref"), Page: page, Since: since,
	}, since, activityDays, true
}

// History applies the same visibility rule as identity.ListProjects before pagination.
func (s *Store) History(ctx context.Context, actor, org uuid.UUID, f HistoryFilter) ([]HistoryRow, bool, error) {
	const size = 25
	rows, err := s.Pool.Query(ctx, `
 SELECT r.id,r.project_id,p.name,r.number,r.status,r.created_at,r.finished_at,r.sha,
 coalesce(s.compiled->>'name',''),r.git_ref,r.trigger_source,r.cancel_requested,
 (SELECT count(*) FROM job_runs j WHERE j.pipeline_id=r.id)
 FROM pipeline_runs r JOIN pipeline_snapshots s ON s.id=r.snapshot_id `+workspaceScope+` AND ($3='' OR p.id::text=$3) AND ($4='' OR r.definition_id::text=$4)
 AND ($5='' OR ($5='running' AND r.status IN ('created','queued','running'))
 OR ($5='failed' AND r.status='failed')
 OR ($5='manual' AND (r.status='blocked' OR EXISTS(SELECT 1 FROM job_runs j WHERE j.pipeline_id=r.id AND j.status='manual'))))
 AND ($6='' OR strpos(lower(concat_ws(' ',p.name,r.number,r.sha,s.compiled->>'name',r.git_ref)),lower($6))>0)
 AND ($7='' OR strpos(lower(r.git_ref),lower($7))>0)
 AND ($10::timestamptz IS NULL OR r.created_at >= $10)
 ORDER BY r.created_at DESC,r.id DESC LIMIT $8 OFFSET $9`, actor, org, f.Project, f.Definition, f.Status, f.Search, f.Ref, size+1, (max(1, f.Page)-1)*size, f.Since)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	items := []HistoryRow{}
	for rows.Next() {
		if len(items) == size {
			return items, true, nil
		}
		var row HistoryRow
		row.Jobs = []Job{}
		if err := rows.Scan(&row.ID, &row.ProjectID, &row.ProjectName, &row.Number, &row.Status, &row.CreatedAt, &row.FinishedAt, &row.SHA, &row.Name, &row.Ref, &row.Trigger, &row.CancelRequested, &row.JobCount); err != nil {
			return nil, false, err
		}
		items = append(items, row)
	}
	return items, false, rows.Err()
}

const workspaceScope = ` JOIN projects p ON p.id=r.project_id
 LEFT JOIN memberships m ON m.organization_id=p.organization_id AND m.user_id=$1
 LEFT JOIN effective_project_memberships pm ON pm.project_id=p.id AND pm.user_id=$1
 WHERE p.organization_id=$2 AND (m.role IN ('owner','admin') OR pm.role IN ('read','write','admin')) AND EXISTS (SELECT FROM users WHERE id=$1 AND status='active')
`

const accessibleScope = ` JOIN projects p ON p.id=r.project_id
 LEFT JOIN memberships m ON m.organization_id=p.organization_id AND m.user_id=$1
 LEFT JOIN effective_project_memberships pm ON pm.project_id=p.id AND pm.user_id=$1
 WHERE (m.role IN ('owner','admin') OR pm.role IN ('read','write','admin')) AND EXISTS (SELECT FROM users WHERE id=$1 AND status='active')
`

// HistoryAccessible lists visible runs across every organization the caller can read.
// Pagination is global and chronological. It does not merge separately paged organization histories.
func (s *Store) HistoryAccessible(ctx context.Context, actor uuid.UUID, f HistoryFilter) ([]HistoryRow, bool, error) {
	const size = 25
	rows, err := s.Pool.Query(ctx, `
 SELECT r.id,r.project_id,p.name,r.number,r.status,r.created_at,r.finished_at,r.sha,
 coalesce(s.compiled->>'name',''),r.git_ref,r.trigger_source,r.cancel_requested,
 (SELECT count(*) FROM job_runs j WHERE j.pipeline_id=r.id)
 FROM pipeline_runs r JOIN pipeline_snapshots s ON s.id=r.snapshot_id `+accessibleScope+` AND ($2='' OR p.id::text=$2) AND ($3='' OR r.definition_id::text=$3)
 AND ($4='' OR ($4='running' AND r.status IN ('created','queued','running'))
 OR ($4='failed' AND r.status='failed')
 OR ($4='manual' AND (r.status='blocked' OR EXISTS(SELECT 1 FROM job_runs j WHERE j.pipeline_id=r.id AND j.status='manual'))))
 AND ($5='' OR strpos(lower(concat_ws(' ',p.name,r.number,r.sha,s.compiled->>'name',r.git_ref)),lower($5))>0)
 AND ($6='' OR strpos(lower(r.git_ref),lower($6))>0)
 AND ($9::timestamptz IS NULL OR r.created_at >= $9)
 ORDER BY r.created_at DESC,r.id DESC LIMIT $7 OFFSET $8`, actor, f.Project, f.Definition, f.Status, f.Search, f.Ref, size+1, (max(1, f.Page)-1)*size, f.Since)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	items := []HistoryRow{}
	for rows.Next() {
		if len(items) == size {
			return items, true, nil
		}
		var row HistoryRow
		row.Jobs = []Job{}
		if err := rows.Scan(&row.ID, &row.ProjectID, &row.ProjectName, &row.Number, &row.Status, &row.CreatedAt, &row.FinishedAt, &row.SHA, &row.Name, &row.Ref, &row.Trigger, &row.CancelRequested, &row.JobCount); err != nil {
			return nil, false, err
		}
		items = append(items, row)
	}
	return items, false, rows.Err()
}

func (s *Store) ActiveAccessible(ctx context.Context, actor uuid.UUID) (int, error) {
	var count int
	err := s.Pool.QueryRow(ctx, `
 SELECT count(*) FROM pipeline_runs r `+accessibleScope+`
 AND r.finished_at IS NULL AND r.status IN ('created','queued','running','blocked')`, actor).Scan(&count)
	return count, err
}

func (s *Store) ActivityAccessible(ctx context.Context, actor uuid.UUID, since time.Time) ([]DailyRuns, error) {
	rows, err := s.Pool.Query(ctx, `
 SELECT to_char(r.created_at AT TIME ZONE 'UTC','YYYY-MM-DD'),
 count(*) FILTER (WHERE r.status='succeeded'),count(*) FILTER (WHERE r.status='failed'),
 count(*) FILTER (WHERE r.status NOT IN ('succeeded','failed')),
 coalesce(sum(extract(epoch FROM r.finished_at-r.created_at)),0)::float8,count(r.finished_at)
 FROM pipeline_runs r `+accessibleScope+` AND r.created_at >= $2 GROUP BY 1 ORDER BY 1`, actor, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []DailyRuns
	for rows.Next() {
		var day DailyRuns
		if err := rows.Scan(&day.Date, &day.Succeeded, &day.Failed, &day.Other, &day.Seconds, &day.Finished); err != nil {
			return nil, err
		}
		result = append(result, day)
	}
	return result, rows.Err()
}

type AttentionItem struct {
	ID          uuid.UUID `json:"id"`
	ProjectID   uuid.UUID `json:"project_id"`
	ProjectName string    `json:"project_name"`
	RunID       uuid.UUID `json:"run_id"`
	RunNumber   int       `json:"run_number"`
	RunName     string    `json:"run_name"`
	JobID       uuid.UUID `json:"job_id"`
	JobName     string    `json:"job_name"`
	Status      string    `json:"status"`
	Reason      string    `json:"reason"`
	CanAct      bool      `json:"can_act"`
	CreatedAt   time.Time `json:"created_at"`
}

func validProjectFilter(value string) bool {
	_, err := uuid.Parse(value)
	return err == nil
}

type AttentionFilter struct {
	Page    int
	Project string
	Reason  string
	Mine    bool
}

// Attention uses one statement snapshot, including the count on an empty last page.
// Only the requested page is encoded. In particular mine never loads every run.
func (s *Store) Attention(ctx context.Context, actor uuid.UUID, filter AttentionFilter) ([]AttentionItem, bool, int, error) {
	const size = 25
	offset := (max(1, filter.Page) - 1) * size
	var total int
	var items []AttentionItem
	err := s.Pool.QueryRow(ctx, attentionSelect, actor, filter.Project, filter.Reason, filter.Mine, size, offset).Scan(&total, &items)
	return items, offset+len(items) < total, total, err
}

// Keep the role and environment predicates in sync with Project.Allows,
// deploy.can, ManualBlocks and CanApproveJob. These are presentation hints.
// Mutations still recheck policy, plan, quorum and fencing in their transaction.
const attentionSelect = `
WITH visible AS (
 SELECT p.id,p.name,m.role AS org_role,pm.role AS project_role,
   coalesce(pm.permissions,'{}') AS grants,
   coalesce(m.role IN ('owner','admin'),false) OR coalesce(pm.role='admin',false) AS admin
 FROM projects p JOIN users u ON u.id=$1 AND u.status='active'
 LEFT JOIN memberships m ON m.organization_id=p.organization_id AND m.user_id=$1
 LEFT JOIN effective_project_memberships pm ON pm.project_id=p.id AND pm.user_id=$1
 WHERE (m.role IN ('owner','admin') OR pm.role IN ('read','write','admin'))
 AND ($2='' OR p.id::text=$2)
), scopes AS (
 SELECT j.pipeline_id, array_agg(DISTINCT coalesce(g.environment_id::text,g.environment_name)) AS environments
 FROM job_gates g JOIN job_runs j ON j.id=g.job_id
 WHERE g.environment_name<>'' GROUP BY j.pipeline_id
), results AS (
 SELECT r.id,row_number() OVER (PARTITION BY r.project_id,r.definition_id,
    CASE WHEN r.rollback_of IS NOT NULL THEN r.id
         WHEN (r.repository<>'' OR r.system_context ? 'git_source') AND
              (r.definition_id IS NULL OR coalesce(r.system_context->>'git_source','')='') THEN r.id
         WHEN r.definition_id IS NULL THEN r.snapshot_id END,
    r.repository,r.system_context->>'git_source',r.git_ref,r.protected,
    scope.environments
    ORDER BY r.number DESC) AS position
 FROM pipeline_runs r JOIN visible v ON v.id=r.project_id
 LEFT JOIN scopes scope ON scope.pipeline_id=r.id
 WHERE r.status IN ('failed','succeeded')
), relevant AS (
 SELECT r.* FROM pipeline_runs r LEFT JOIN results result ON result.id=r.id AND result.position=1
 WHERE (r.status='failed' AND result.id IS NOT NULL)
 OR r.status IN ('unknown','blocked','running','queued','created','canceled')
), candidates AS (
 SELECT r.id AS run_id,r.project_id,v.name AS project_name,r.number AS run_number,
        r.snapshot_id,coalesce(j.id,r.id) AS id,coalesce(j.name,'') AS job_name,
        coalesce(j.status,r.status) AS status,r.created_at,
        CASE
          WHEN j.status='unknown' OR (j.id IS NULL AND r.status='unknown') THEN 'unknown'
          WHEN j.status='awaiting_approval' AND a.status='pending' AND (a.expires_at IS NULL OR a.expires_at>now()) THEN 'approval'
          WHEN j.status='manual' THEN 'manual'
          WHEN previous.result='unknown' THEN 'unknown'
          WHEN previous.result='failed' OR r.status='failed' THEN 'failed'
        END AS reason,
        CASE WHEN j.status='awaiting_approval' THEN
          NOT ((a.prevent_self OR a.separation) AND r.created_by=$1)
          AND NOT EXISTS (SELECT FROM approval_decisions d WHERE d.approval_id=a.id AND d.actor_id=$1 AND d.decision='approve')
          AND (v.admin OR 'environment.approve'=ANY(v.grants) OR access.allowed)
        ELSE j.id IS NOT NULL AND j.status IN ('manual','failed','unknown','approval_expired','approval_rejected')
          AND (v.admin OR v.project_role='write' OR
              (CASE WHEN j.status='manual' THEN 'job.manual.run' ELSE 'pipeline.retry' END)=ANY(v.grants))
          AND (j.status='manual' OR r.repository='' OR EXISTS (
             SELECT FROM repositories rsrc JOIN git_integrations gi ON gi.id=rsrc.integration_id
             WHERE rsrc.project_id=r.project_id AND rsrc.clone_url=r.repository
               AND rsrc.removed_at IS NULL AND NOT rsrc.archived AND gi.status='active'
               AND (coalesce(rsrc.source_epoch,rsrc.id)::text || '/' || rsrc.integration_id::text || '/' || rsrc.external_id)=r.system_context->>'git_source'))
          AND (NOT (r.protected OR j.protected) OR v.admin OR 'pipeline.run_protected'=ANY(v.grants))
          AND (coalesce(g.environment_name,'')='' OR
            (e.id IS NOT NULL AND e.archived_at IS NULL
             AND (v.admin OR 'environment.deploy'=ANY(v.grants) OR access.allowed)
             AND NOT EXISTS (SELECT FROM deployments d JOIN pipeline_runs newer ON newer.id=d.pipeline_id
                 WHERE d.environment_id=e.id AND d.result='succeeded' AND newer.project_id=r.project_id AND newer.number>r.number)))
        END AS can_act
 FROM visible v JOIN relevant r ON r.project_id=v.id
 LEFT JOIN job_runs j ON j.pipeline_id=r.id AND (
    (j.status IN ('manual','awaiting_approval') AND r.status IN ('created','queued','running','blocked') AND r.finished_at IS NULL AND NOT r.cancel_requested AND NOT j.cancel_requested)
    OR j.status='unknown'
    OR (j.status IN ('failed','approval_expired','approval_rejected') AND r.status='failed')
    OR (j.operator_action='retry' AND j.status IN ('queued','running','ready','leased','canceled','waiting_lock')))
 LEFT JOIN LATERAL (
    SELECT result FROM job_attempts WHERE job_id=j.id AND j.operator_action='retry'
    AND j.status IN ('queued','running','ready','leased','canceled','waiting_lock')
    AND result IN ('succeeded','failed','unknown') ORDER BY number DESC LIMIT 1
 ) previous ON true
 LEFT JOIN LATERAL (
    SELECT * FROM approvals WHERE job_id=j.id AND j.status='awaiting_approval'
    ORDER BY created_at DESC,id DESC LIMIT 1
 ) a ON true
 LEFT JOIN job_gates g ON g.job_id=j.id
 LEFT JOIN environments e ON e.id=g.environment_id AND e.project_id=r.project_id
 CROSS JOIN LATERAL (
   SELECT EXISTS(SELECT FROM environment_access ea
      WHERE ea.environment_id=coalesce(a.environment_id,e.id)
      AND ea.permission=CASE WHEN j.status='awaiting_approval' THEN 'approve' ELSE 'deploy' END
      AND ((ea.subject_kind IN ('user','service_account') AND ea.subject_id=$1::text)
        OR (ea.subject_kind='group' AND ea.subject_id IN (v.org_role,'project:'||v.project_role)))) AS allowed
 ) access
 WHERE j.id IS NOT NULL OR r.status IN ('unknown','failed')
), eligible AS MATERIALIZED (
 SELECT * FROM candidates WHERE reason IS NOT NULL AND ($3='' OR reason=$3) AND (NOT $4 OR can_act)
), page AS (
 SELECT * FROM eligible ORDER BY (reason='failed'),created_at DESC,run_id DESC,id LIMIT $5 OFFSET $6
)
SELECT (SELECT count(*) FROM eligible),
 coalesce(jsonb_agg(to_jsonb(item) ORDER BY (reason='failed'),created_at DESC,run_id DESC,id),'[]')
FROM (
 SELECT p.*,p.id AS job_id,coalesce(s.compiled->>'name','') AS run_name
 FROM page p JOIN pipeline_snapshots s ON s.id=p.snapshot_id
) item`

type DailyRuns struct {
	Date      string  `json:"date"`
	Succeeded int     `json:"succeeded"`
	Failed    int     `json:"failed"`
	Other     int     `json:"other"`
	Seconds   float64 `json:"seconds"`
	Finished  int     `json:"finished"`
}

// Activity covers the entire selected UTC period, independently of the history page.
func (s *Store) Activity(ctx context.Context, actor, org uuid.UUID, since time.Time) ([]DailyRuns, error) {
	rows, err := s.Pool.Query(ctx, `
 SELECT to_char(r.created_at AT TIME ZONE 'UTC','YYYY-MM-DD'),
 count(*) FILTER (WHERE r.status='succeeded'),count(*) FILTER (WHERE r.status='failed'),
 count(*) FILTER (WHERE r.status NOT IN ('succeeded','failed')),
 coalesce(sum(extract(epoch FROM r.finished_at-r.created_at)),0)::float8,count(r.finished_at)
 FROM pipeline_runs r `+workspaceScope+` AND r.created_at >= $3 GROUP BY 1 ORDER BY 1`, actor, org, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []DailyRuns
	for rows.Next() {
		var day DailyRuns
		if err := rows.Scan(&day.Date, &day.Succeeded, &day.Failed, &day.Other, &day.Seconds, &day.Finished); err != nil {
			return nil, err
		}
		result = append(result, day)
	}
	return result, rows.Err()
}
