package artifacts

import (
	"context"

	"github.com/google/uuid"
)

// MigrationReport is the result of copying local objects to the configured S3 bucket.
// The local object is left in place. Metadata changes only after the copied checksum matches.
type MigrationReport struct {
	DryRun  bool `json:"dry_run"`
	Copied  int  `json:"copied"`
	Skipped int  `json:"skipped"`
	Failed  int  `json:"failed"`
}

// Migrate copies local artifact bytes to S3. A later run skips rows already recorded on S3.
func (s *Store) Migrate(ctx context.Context, dryRun bool) (MigrationReport, error) {
	report := MigrationReport{DryRun: dryRun}
	if s.Remote == nil || s.Root == nil {
		return report, ErrUnavailable
	}
	rows, err := s.Pool.Query(ctx, `SELECT id, bytes, sha256 FROM artifacts WHERE backend = 'local' ORDER BY created_at`)
	if err != nil {
		return report, err
	}
	defer rows.Close()
	type row struct {
		id   uuid.UUID
		size int64
		sum  string
	}
	var pending []row
	for rows.Next() {
		var item row
		if err := rows.Scan(&item.id, &item.size, &item.sum); err != nil {
			return report, err
		}
		pending = append(pending, item)
	}
	if err := rows.Err(); err != nil {
		return report, err
	}
	for _, item := range pending {
		if dryRun {
			report.Copied++
			continue
		}
		file, err := s.Root.Open(item.id.String())
		if err != nil {
			report.Failed++
			continue
		}
		size, sum, err := s.Remote.Put(ctx, item.id.String(), file)
		file.Close()
		if err != nil || size != item.size || sum != item.sum {
			report.Failed++
			continue
		}
		tag, err := s.Pool.Exec(ctx, `
			UPDATE artifacts SET backend = 's3', object_key = $2
			WHERE id = $1 AND backend = 'local' AND sha256 = $3 AND bytes = $4`, item.id, item.id.String(), item.sum, item.size)
		if err != nil || tag.RowsAffected() != 1 {
			report.Failed++
			continue
		}
		report.Copied++
	}
	return report, nil
}
