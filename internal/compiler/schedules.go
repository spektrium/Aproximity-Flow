package compiler

import (
	"context"

	"github.com/google/uuid"
)

// syncSchedules records the schedules of this snapshot as the project's active configuration.
// A later snapshot that omits a cron deactivates that schedule. Missed minutes are not stored
// as work: misfire stays skip.
func (s *Store) syncSchedules(ctx context.Context, actor, projectID, snapshotID uuid.UUID, snapshot Snapshot, authorized bool) error {
	keys := make([]string, 0)
	if snapshot.Triggers != nil {
		for _, schedule := range snapshot.Triggers.Schedule {
			zone := schedule.Timezone
			if zone == "" {
				zone = "UTC"
			}
			key := schedule.Cron + "\n" + zone
			if schedule.Ref != "" {
				key += "\n" + schedule.Ref
			}
			keys = append(keys, key)
			if _, err := s.Pool.Exec(ctx, `
				INSERT INTO pipeline_schedules (
					id, project_id, snapshot_id, schedule_key, cron, timezone, active, version, misfire, actor_id, git_ref, trust_authorized
				) VALUES ($1, $2, $3, $4, $5, $6, true, 1, 'skip', $7, $8, $9)
				ON CONFLICT (project_id, schedule_key) DO UPDATE SET
					snapshot_id = EXCLUDED.snapshot_id,
					cron = EXCLUDED.cron,
					timezone = EXCLUDED.timezone,
					active = true,
					actor_id = EXCLUDED.actor_id,
					git_ref = EXCLUDED.git_ref,
					trust_authorized = EXCLUDED.trust_authorized,
					version = CASE
						WHEN pipeline_schedules.snapshot_id = EXCLUDED.snapshot_id THEN pipeline_schedules.version
						ELSE pipeline_schedules.version + 1
					END`,
				uuid.New(), projectID, snapshotID, key, schedule.Cron, zone, actor, schedule.Ref, authorized && schedule.Ref != ""); err != nil {
				return err
			}
		}
	}
	_, err := s.Pool.Exec(ctx, `
		UPDATE pipeline_schedules SET active = false
		WHERE project_id = $1 AND NOT (schedule_key = ANY ($2::text[]))`, projectID, keys)
	return err
}
