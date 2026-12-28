package engine

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/identity"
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
		Items    []HistoryRow `json:"items"`
		More     bool         `json:"has_more"`
		Activity []DailyRuns  `json:"activity,omitempty"`
		Active   *int         `json:"active,omitempty"`
	}{items, more, activity, active})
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
	if page < 1 || page > 1000000 || (project != "" && !validProjectFilter(project)) {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_field", "Invalid page or project")
		return
	}
	items, more, total, err := h.Store.Attention(r.Context(), actor, page, project)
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
 WHERE p.organization_id=$2 AND (m.role IN ('owner','admin') OR pm.user_id IS NOT NULL)
`

const accessibleScope = ` JOIN projects p ON p.id=r.project_id
 LEFT JOIN memberships m ON m.organization_id=p.organization_id AND m.user_id=$1
 LEFT JOIN effective_project_memberships pm ON pm.project_id=p.id AND pm.user_id=$1
 WHERE (m.role IN ('owner','admin') OR pm.user_id IS NOT NULL)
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
 AND r.status IN ('created','queued','running','blocked','pending','leased')`, actor).Scan(&count)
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

// Attention lists jobs and runs that need a person: failed or unknown runs,
// manual jobs, and approvals. Dependency waits are excluded.
func validProjectFilter(value string) bool {
	_, err := uuid.Parse(value)
	return err == nil
}

func (s *Store) Attention(ctx context.Context, actor uuid.UUID, page int, project string) ([]AttentionItem, bool, int, error) {
	const size = 25
	rows, err := s.Pool.Query(ctx, `
 SELECT r.id, r.project_id, p.name, r.number, coalesce(s.compiled->>'name',''),
        coalesce(j.id, r.id), coalesce(j.name, ''), coalesce(j.status, r.status), r.created_at,
        CASE
          WHEN j.status='awaiting_approval' THEN 'approval'
          WHEN j.status='manual' THEN 'manual'
          WHEN r.status='unknown' OR j.status='unknown' THEN 'unknown'
          ELSE 'failed'
        END,
        CASE
          WHEN j.status='awaiting_approval' THEN EXISTS (
            SELECT 1 FROM approvals a
            WHERE a.job_id=j.id AND a.status='pending'
              AND (a.expires_at IS NULL OR a.expires_at > now())
              AND NOT ((a.prevent_self OR a.separation) AND r.created_by=$1)
              AND NOT EXISTS (SELECT 1 FROM approval_decisions d WHERE d.approval_id=a.id AND d.actor_id=$1 AND d.decision='approve')
              AND (
                m.role IN ('owner','admin') OR pm.role='admin'
                OR coalesce(pm.permissions, ARRAY[]::text[]) && ARRAY['environment.approve']
                OR EXISTS (
                  SELECT 1 FROM environment_access ea
                  WHERE ea.environment_id=a.environment_id AND ea.permission='approve'
                    AND ea.subject_kind IN ('user','service_account') AND ea.subject_id=$1::text
                )
              )
          )
          WHEN j.status='manual' THEN (coalesce(pm.permissions, ARRAY[]::text[]) && ARRAY['job.manual.run'] OR m.role IN ('owner','admin') OR pm.role IN ('write','admin'))
          WHEN r.status IN ('failed','unknown') OR j.status IN ('failed','unknown') THEN (coalesce(pm.permissions, ARRAY[]::text[]) && ARRAY['pipeline.retry'] OR m.role IN ('owner','admin') OR pm.role IN ('write','admin'))
          ELSE false
        END
 FROM pipeline_runs r
 JOIN pipeline_snapshots s ON s.id=r.snapshot_id
 JOIN projects p ON p.id=r.project_id
 LEFT JOIN memberships m ON m.organization_id=p.organization_id AND m.user_id=$1
 LEFT JOIN effective_project_memberships pm ON pm.project_id=p.id AND pm.user_id=$1
 LEFT JOIN job_runs j ON j.pipeline_id=r.id AND j.status IN ('manual','awaiting_approval','failed','unknown')
 WHERE (m.role IN ('owner','admin') OR pm.user_id IS NOT NULL)
   AND ($4='' OR p.id::text=$4)
   AND (
     j.id IS NOT NULL
     OR (r.status IN ('failed','unknown') AND NOT EXISTS (
       SELECT 1 FROM job_runs x WHERE x.pipeline_id=r.id AND x.status IN ('manual','awaiting_approval','failed','unknown')
     ))
   )
 ORDER BY r.created_at DESC, r.id DESC, j.name
 LIMIT $2 OFFSET $3`, actor, size+1, (max(1, page)-1)*size, project)
	if err != nil {
		return nil, false, 0, err
	}
	defer rows.Close()
	items := []AttentionItem{}
	for rows.Next() {
		if len(items) == size {
			var total int
			if err := s.Pool.QueryRow(ctx, `
 SELECT count(*) FROM (
   SELECT 1
   FROM pipeline_runs r
   JOIN projects p ON p.id=r.project_id
   LEFT JOIN memberships m ON m.organization_id=p.organization_id AND m.user_id=$1
   LEFT JOIN effective_project_memberships pm ON pm.project_id=p.id AND pm.user_id=$1
   LEFT JOIN job_runs j ON j.pipeline_id=r.id AND j.status IN ('manual','awaiting_approval','failed','unknown')
   WHERE (m.role IN ('owner','admin') OR pm.user_id IS NOT NULL)
     AND ($2='' OR p.id::text=$2)
     AND (
       j.id IS NOT NULL
       OR (r.status IN ('failed','unknown') AND NOT EXISTS (
         SELECT 1 FROM job_runs x WHERE x.pipeline_id=r.id AND x.status IN ('manual','awaiting_approval','failed','unknown')
       ))
     )
 ) counted`, actor, project).Scan(&total); err != nil {
				return nil, false, 0, err
			}
			if err := s.refineApprovalActions(ctx, actor, items); err != nil {
				return nil, false, 0, err
			}
			return items, true, total, nil
		}
		var item AttentionItem
		if err := rows.Scan(&item.RunID, &item.ProjectID, &item.ProjectName, &item.RunNumber, &item.RunName, &item.JobID, &item.JobName, &item.Status, &item.CreatedAt, &item.Reason, &item.CanAct); err != nil {
			return nil, false, 0, err
		}
		item.ID = item.JobID
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, false, 0, err
	}
	if err := s.refineApprovalActions(ctx, actor, items); err != nil {
		return nil, false, 0, err
	}
	return items, false, (max(1, page)-1)*size + len(items), nil
}

func (s *Store) refineApprovalActions(ctx context.Context, actor uuid.UUID, items []AttentionItem) error {
	if s.Deploy == nil {
		return nil
	}
	for i := range items {
		if items[i].Reason != "approval" {
			continue
		}
		can, err := s.Deploy.CanApproveJob(ctx, actor, items[i].JobID)
		if err != nil {
			if errors.Is(err, identity.ErrNotFound) || errors.Is(err, identity.ErrForbidden) {
				items[i].CanAct = false
				continue
			}
			return err
		}
		items[i].CanAct = can
	}
	return nil
}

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
