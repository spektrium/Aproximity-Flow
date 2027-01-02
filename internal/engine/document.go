package engine

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/compiler"
)

// persistExecution is called under the project lock. A branch-only path has
// no catalog id. The source activation and path remain pinned in system_context.
func persistExecution(ctx context.Context, tx pgx.Tx, project, actor uuid.UUID, meta *RunMeta, now time.Time) error {
	doc := meta.Document
	if !meta.Verified || !exactSHA(meta.SHA) || !compiler.ValidPipelinePath(doc.Path) {
		return ErrConflict
	}
	var id uuid.UUID
	var enabled, missing bool
	var snapshot *uuid.UUID
	var sha string
	err := tx.QueryRow(ctx, `SELECT id, enabled, missing, snapshot_id, commit_sha FROM pipeline_definitions
 WHERE project_id=$1 AND source_kind='git' AND path=$2 FOR SHARE`, project, doc.Path).Scan(&id, &enabled, &missing, &snapshot, &sha)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if meta.Trigger != "webhook" || meta.DefinitionID != uuid.Nil {
			return ErrConflict
		}
	case err != nil:
		return err
	case !enabled || (meta.DefinitionID != uuid.Nil && id != meta.DefinitionID) || (meta.Trigger != "webhook" && missing):
		return ErrConflict
	}
	meta.DefinitionID = id
	raw, err := json.Marshal(doc.Snapshot)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO pipeline_snapshots (id,project_id,source_yaml,compiled,compiler_version,digest,created_by,created_at,role)
 VALUES ($1,$2,$3,$4::jsonb,$5,$6,$7,$8,'execution') ON CONFLICT(project_id,digest) DO NOTHING`,
		uuid.New(), project, doc.Source, string(raw), doc.Snapshot.CompilerVersion, doc.Snapshot.Digest, actor, now)
	if err != nil {
		return err
	}
	if err = tx.QueryRow(ctx, `SELECT id FROM pipeline_snapshots WHERE project_id=$1 AND digest=$2 AND source_yaml=$3 AND compiler_version=$4`,
		project, doc.Snapshot.Digest, doc.Source, doc.Snapshot.CompilerVersion).Scan(&meta.SnapshotID); err != nil {
		return err
	}
	if meta.scheduleID != uuid.Nil && (snapshot == nil || *snapshot != meta.SnapshotID || sha != meta.SHA) {
		return errScheduleFile
	}
	return nil
}

// Recheck the exact schedule read before network I/O, including the authority
// that granted protected execution. Manual schedule launches use the same fence.
func checkSchedule(ctx context.Context, tx pgx.Tx, project uuid.UUID, meta RunMeta) error {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT true FROM pipeline_schedules s WHERE s.id=$1 AND s.project_id=$2
 AND s.active AND s.snapshot_id=$3 AND s.git_ref=$4 AND s.trust_authorized=$5
 AND s.xmin::text=$6 AND (s.definition_id IS NULL OR EXISTS (
 SELECT FROM pipeline_definitions d WHERE d.id=s.definition_id AND d.project_id=s.project_id
 AND d.enabled AND NOT d.missing AND d.snapshot_id=s.snapshot_id)) FOR SHARE`,
		meta.scheduleID, project, meta.SnapshotID, meta.Ref, meta.ScheduleAuthorized, meta.scheduleRevision).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) {
		return errOccurrenceHeld
	}
	return err
}
