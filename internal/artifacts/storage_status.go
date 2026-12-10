package artifacts

import "context"

type StorageClass struct {
	Class   string `json:"class"`
	Objects int64  `json:"objects"`
	Bytes   int64  `json:"bytes"`
}

type StorageStatus struct {
	Backend        string         `json:"backend"`
	Classes        []StorageClass `json:"classes,omitempty"`
	PendingCleanup int64          `json:"pending_cleanup"`
}

func (s *Store) StorageStatus(ctx context.Context) (StorageStatus, error) {
	out := StorageStatus{Backend: s.backend()}
	rows, err := s.Pool.Query(ctx, `SELECT 'artifacts',count(*),coalesce(sum(bytes),0) FROM artifacts
		UNION ALL SELECT 'private_data',count(*),coalesce(sum(bytes),0) FROM private_job_objects WHERE published_at IS NOT NULL AND plan_report IS NULL
		UNION ALL SELECT 'plans',count(*),coalesce(sum(bytes),0) FROM private_job_objects WHERE published_at IS NOT NULL AND plan_report IS NOT NULL
		UNION ALL SELECT 'state',count(*),coalesce(sum(bytes),0) FROM infrastructure_state_versions WHERE published_at IS NOT NULL
		UNION ALL SELECT 'project',count(*),coalesce(sum(bytes),0) FROM project_storage_versions WHERE published_at IS NOT NULL
		UNION ALL SELECT 'cache',count(*),coalesce(sum(bytes),0) FROM caches`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var item StorageClass
		if err := rows.Scan(&item.Class, &item.Objects, &item.Bytes); err != nil {
			return out, err
		}
		out.Classes = append(out.Classes, item)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	rows.Close()
	err = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM storage_blob_reap)
		+(SELECT count(*) FROM private_job_objects WHERE published_at IS NULL OR cleanup_claim_until IS NOT NULL)
		+(SELECT count(*) FROM infrastructure_state_versions WHERE published_at IS NULL OR cleanup_claim_until IS NOT NULL)
		+(SELECT count(*) FROM project_storage_versions WHERE published_at IS NULL OR cleanup_claim_until IS NOT NULL)`).Scan(&out.PendingCleanup)
	return out, err
}
