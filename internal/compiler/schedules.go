package compiler

import (
	"context"

	"github.com/google/uuid"
)

// syncSchedules records the schedules of this snapshot as the project's active configuration.
// A later snapshot that omits a cron deactivates that schedule. Missed minutes are not stored
// as work: misfire stays skip.
func (s *Store) syncSchedules(ctx context.Context, actor, projectID, snapshotID uuid.UUID, snapshot Snapshot, authorized bool, definitionID uuid.UUID, claimLegacy bool) error {
	var enabled bool
	if err := s.writer().QueryRow(ctx, `SELECT enabled AND NOT missing FROM pipeline_definitions WHERE id=$1 AND project_id=$2 AND snapshot_id=$3 FOR UPDATE`, definitionID, projectID, snapshotID).Scan(&enabled); err != nil {
		return err
	}
	if !enabled {
		_, err := s.writer().Exec(ctx, "UPDATE pipeline_schedules SET active=false WHERE definition_id=$1", definitionID)
		return err
	}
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
			if !claimLegacy && definitionID != uuid.Nil {
				key = definitionID.String() + "\n" + key
			}
			keys = append(keys, key)
			if _, err := s.writer().Exec(ctx, `
				INSERT INTO pipeline_schedules (
					id, project_id, snapshot_id, schedule_key, cron, timezone, active, version, misfire, actor_id, git_ref, trust_authorized, definition_id
				) VALUES ($1, $2, $3, $4, $5, $6, true, 1, 'skip', $7, $8, $9, $10)
				ON CONFLICT (project_id, schedule_key) DO UPDATE SET
					snapshot_id = EXCLUDED.snapshot_id,
					cron = EXCLUDED.cron,
					timezone = EXCLUDED.timezone,
					active = true,
					actor_id = EXCLUDED.actor_id,
					git_ref = EXCLUDED.git_ref,
					trust_authorized = EXCLUDED.trust_authorized,
					definition_id = EXCLUDED.definition_id,
					version = CASE
						WHEN pipeline_schedules.snapshot_id = EXCLUDED.snapshot_id THEN pipeline_schedules.version
						ELSE pipeline_schedules.version + 1
					END`,
				uuid.New(), projectID, snapshotID, key, schedule.Cron, zone, actor, schedule.Ref, authorized && schedule.Ref != "", nullableID(definitionID)); err != nil {
				return err
			}
		}
	}
	_, err := s.writer().Exec(ctx, `
		UPDATE pipeline_schedules SET active = false
		WHERE project_id = $1
		AND (definition_id = $2 OR ($3 AND definition_id IS NULL))
		AND NOT (schedule_key = ANY ($4::text[]))`, projectID, nullableID(definitionID), claimLegacy, keys)
	return err
}
