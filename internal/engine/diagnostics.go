package engine

import (
	"context"

	"github.com/google/uuid"
)

// RunnerMetrics are low-cardinality gauges scoped to an organization.
type RunnerMetrics struct {
	ConnectedRunners int   `json:"connected_runners"`
	OfflineRunners   int   `json:"offline_runners"`
	ActiveAttempts   int   `json:"active_attempts"`
	QueuedJobs       int   `json:"queued_jobs"`
	UnknownJobs      int   `json:"unknown_jobs"`
	LostAttempts     int   `json:"lost_attempts"`
	StoredLogBytes   int64 `json:"stored_log_bytes"`
}

func (s *Store) GetRunnerMetrics(ctx context.Context, actor, org uuid.UUID) (RunnerMetrics, error) {
	if err := s.orgReader(ctx, actor, org); err != nil {
		return RunnerMetrics{}, err
	}
	var m RunnerMetrics
	now := s.now()
	err := s.Pool.QueryRow(ctx, `WITH workers AS (
		SELECT id, status <> 'offline' AND last_heartbeat >= $3 AND (protocol_floor = 1 OR session_id IS NOT NULL) AS connected
		FROM runners WHERE organization_id = $1 AND archived_at IS NULL AND status <> 'revoked'
	), work AS (
		SELECT j.id, j.status FROM job_runs j JOIN pipeline_runs p ON p.id = j.pipeline_id
		JOIN projects project ON project.id = p.project_id WHERE project.organization_id = $1
	), attempts AS (
		SELECT a.id, a.status FROM job_attempts a JOIN work w ON w.id = a.job_id
	)
	SELECT (SELECT count(*) FROM workers WHERE connected), (SELECT count(*) FROM workers WHERE connected IS NOT TRUE),
		(SELECT count(*) FROM leases l JOIN attempts a ON a.id = l.attempt_id WHERE l.released_at IS NULL AND l.expires_at > $2),
		(SELECT count(*) FROM work WHERE status = 'queued'), (SELECT count(*) FROM work WHERE status = 'unknown'),
		(SELECT count(*) FROM attempts WHERE status = 'lost'),
		(SELECT coalesce(sum(octet_length(c.payload)),0) FROM log_chunks c JOIN attempts a ON a.id = c.attempt_id)`,
		org, now, now.Add(-s.heartbeatFor())).Scan(&m.ConnectedRunners, &m.OfflineRunners, &m.ActiveAttempts, &m.QueuedJobs, &m.UnknownJobs, &m.LostAttempts, &m.StoredLogBytes)
	return m, err
}

// queueReasons mirrors the scheduler's scope, tag, trust, and capacity checks for queued jobs.
// It reports a category, never a runner name, endpoint, or another project's work.
// An unsupported runner protocol is rejected at enrollment and does not become a queued row.
// Module, service, private-data, and secret capability failures stay runner_capability_required.
func (s *Store) queueReasons(ctx context.Context, q queryer, runID uuid.UUID) (map[uuid.UUID][]string, error) {
	now := s.now()
	rows, err := q.Query(ctx, `SELECT j.id,
		array_remove(ARRAY[
			CASE WHEN count(r.id) = 0 THEN 'no_matching_runner' END,
			CASE WHEN count(r.id) > 0 AND NOT coalesce(bool_or(r.tags_match),false) THEN 'runner_tags_mismatch' END,
			CASE WHEN j.protected AND NOT coalesce(bool_or(r.protected),false) AND NOT coalesce(bool_or(r.is_eligible),false) THEN 'protected_runner_required' END,
			CASE WHEN count(r.id) > 0 AND NOT coalesce(bool_or(r.is_eligible),false) THEN 'no_matching_runner' END,
			CASE WHEN coalesce(bool_or(r.is_eligible),false) AND NOT coalesce(bool_or(r.is_matching),false) THEN 'runner_capability_required' END,
			CASE WHEN coalesce(bool_or(r.is_matching),false) AND NOT coalesce(bool_or(r.is_matching AND r.is_online),false) THEN 'runners_offline' END,
			CASE WHEN coalesce(bool_or(r.is_matching AND r.is_online),false) AND NOT coalesce(bool_or(r.is_matching AND r.is_online AND r.status = 'online'),false) THEN 'runners_paused' END,
			CASE WHEN coalesce(bool_or(r.is_matching AND r.is_online AND r.status = 'online'),false) AND NOT coalesce(bool_or(r.is_matching AND r.is_online AND r.status = 'online' AND NOT r.is_draining),false) THEN 'runners_draining' END,
			CASE WHEN coalesce(bool_or(r.is_matching AND r.is_online AND r.status = 'online' AND NOT r.is_draining),false) AND NOT coalesce(bool_or(r.is_matching AND r.is_online AND r.status = 'online' AND NOT r.is_draining AND r.is_healthy),false) THEN 'executor_unavailable' END,
			CASE WHEN coalesce(bool_or(r.is_matching AND r.is_online AND r.status = 'online' AND NOT r.is_draining AND r.is_healthy),false) AND NOT coalesce(bool_or(r.is_matching AND r.is_online AND r.status = 'online' AND NOT r.is_draining AND r.is_healthy AND r.has_slot),false) THEN 'runners_busy' END
		], NULL)
	FROM job_runs j JOIN pipeline_runs pr ON pr.id = j.pipeline_id JOIN projects project ON project.id = pr.project_id
	LEFT JOIN LATERAL (
		SELECT worker.id, worker.protected, worker.status, eligible.match AS is_eligible,
			(NOT EXISTS (
				SELECT 1 FROM jsonb_array_elements_text(j.tags) AS tag(value)
				WHERE tag.value <> '`+dockerSocketTag+`' AND tag.value <> ALL (ARRAY(SELECT jsonb_array_elements_text(worker.tags)))
			)) AS tags_match,
			(eligible.match `+runnerModuleMatch("worker.module_abi")+
		runnerServiceMatch("j", "worker.service_abi")+runnerCredentialMatch("j", "worker.module_abi", "(worker.module_abi >= 2)", "false")+`) AS is_matching,
			(worker.status IN ('online','paused') AND (worker.protocol_floor = 1 OR (worker.session_id IS NOT NULL AND worker.last_heartbeat > $3))) AS is_online,
			(worker.draining OR worker.session_draining) AS is_draining, coalesce(worker.executor_healthy,true) AS is_healthy,
			(SELECT count(*) FROM leases l WHERE l.runner_id = worker.id AND l.released_at IS NULL AND l.expires_at > $2)
				< CASE WHEN worker.protocol_floor >= 2 THEN 1 ELSE worker.concurrency END AS has_slot
		FROM runners worker
		CROSS JOIN LATERAL (
			SELECT true `+runnerProtectionMatch("j", "ARRAY(SELECT jsonb_array_elements_text(worker.tags))", "worker.protected")+runnerJobMatch("j", "pr", "ARRAY(SELECT jsonb_array_elements_text(worker.tags))", "worker.protected")+` AS match
		) eligible
		WHERE worker.organization_id = project.organization_id AND worker.status <> 'revoked' AND worker.archived_at IS NULL
	) r ON true WHERE j.pipeline_id = $1 AND j.status = 'queued' GROUP BY j.id, j.protected`, runID, now, now.Add(-s.heartbeatFor()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID][]string{}
	for rows.Next() {
		var id uuid.UUID
		var reasons []string
		if err := rows.Scan(&id, &reasons); err != nil {
			return nil, err
		}
		out[id] = reasons
	}
	return out, rows.Err()
}

// lockWaitReasons names the lock that is keeping a waiting_lock job from the queue.
// The holder and other projects are not included. An unknown outcome stays ahead of a held key
// so an operator does not treat that job as safe to run again.
func (s *Store) lockWaitReasons(ctx context.Context, q queryer, runID uuid.UUID) (map[uuid.UUID]string, error) {
	rows, err := q.Query(ctx, `SELECT j.id,
		CASE
			WHEN g.reason = 'lock_unknown' THEN 'lock_unknown'
			WHEN coalesce(bool_or(l.lock_key LIKE 'group:%'), false) AND NOT coalesce(bool_or(l.lock_key LIKE 'env:%'), false) THEN 'concurrency_lock'
			WHEN coalesce(bool_or(l.lock_key LIKE 'env:%'), false) AND NOT coalesce(bool_or(l.lock_key LIKE 'group:%'), false) THEN 'environment_lock'
			ELSE 'resource_lock'
		END
	FROM job_runs j
	JOIN pipeline_runs pr ON pr.id = j.pipeline_id
	JOIN job_gates g ON g.job_id = j.id
	LEFT JOIN resource_locks l ON l.project_id = pr.project_id
		AND l.state IN ('held', 'unknown')
		AND l.holder_job_id IS DISTINCT FROM j.id
		AND (
			(g.environment_id IS NOT NULL AND l.lock_key = 'env:' || g.environment_id::text)
			OR (g.concurrency_key <> '' AND l.lock_key = 'group:' || pr.project_id::text || ':' || g.concurrency_key)
		)
	WHERE j.pipeline_id = $1 AND j.status = 'waiting_lock'
	GROUP BY j.id, g.reason`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]string{}
	for rows.Next() {
		var id uuid.UUID
		var reason string
		if err := rows.Scan(&id, &reason); err != nil {
			return nil, err
		}
		out[id] = reason
	}
	return out, rows.Err()
}
