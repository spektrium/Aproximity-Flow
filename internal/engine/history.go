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
