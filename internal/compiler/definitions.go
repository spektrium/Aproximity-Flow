package compiler

import (
	"context"
	"errors"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/identity"
)

// ErrInvalidPath means the path is outside the discovery rules.
var ErrInvalidPath = errors.New("invalid pipeline path")

// Definition is one pipeline document in a project. Runs keep their own snapshots
// when this row changes.
type Definition struct {
	ID          uuid.UUID  `json:"id"`
	ProjectID   uuid.UUID  `json:"project_id"`
	Path        string     `json:"path"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Source      string     `json:"source"`
	Enabled     bool       `json:"enabled"`
	Missing     bool       `json:"missing"`
	SnapshotID  *uuid.UUID `json:"snapshot_id,omitempty"`
	CommitSHA   string     `json:"commit_sha,omitempty"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// ValidPipelinePath reports whether path is one of the documents Flow discovers.
// The managed editor uses the same paths. Nested directories are not included.
func ValidPipelinePath(value string) bool {
	if value == ".flow.yaml" || value == ".flow/pipeline.yaml" {
		return true
	}
	if !strings.HasPrefix(value, ".flow/pipelines/") || !strings.HasSuffix(value, ".yaml") {
		return false
	}
	name := strings.TrimPrefix(value, ".flow/pipelines/")
	return len(name) <= 255 && !strings.ContainsAny(name, "\\\x00\r\n\t") && name == path.Base(name) && !strings.Contains(name, "..") && strings.HasSuffix(name, ".yaml") && len(name) > len(".yaml")
}

// ListDefinitions returns the project's pipeline documents. Run history is not included.
func (s *Store) ListDefinitions(ctx context.Context, actor, projectID uuid.UUID) ([]Definition, error) {
	if _, err := s.Accounts.GetProject(ctx, actor, projectID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, project_id, path, name, description, source_kind, enabled, missing, snapshot_id, commit_sha, updated_at
		FROM pipeline_definitions WHERE project_id = $1 ORDER BY source_kind, path`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Definition{}
	for rows.Next() {
		item, err := scanDefinition(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// GetDefinition returns one document in the caller's project.
func (s *Store) GetDefinition(ctx context.Context, actor, projectID, id uuid.UUID) (Definition, error) {
	if _, err := s.Accounts.GetProject(ctx, actor, projectID); err != nil {
		return Definition{}, err
	}
	return s.readDefinition(ctx, projectID, id)
}

func (s *Store) readDefinition(ctx context.Context, projectID, id uuid.UUID) (Definition, error) {
	row := s.writer().QueryRow(ctx, `
		SELECT id, project_id, path, name, description, source_kind, enabled, missing, snapshot_id, commit_sha, updated_at
		FROM pipeline_definitions WHERE id = $1 AND project_id = $2`, id, projectID)
	item, err := scanDefinition(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Definition{}, identity.ErrNotFound
	}
	return item, err
}

// SetDefinitionEnabled turns a document on or off. Disabling it does not delete runs.
func (s *Store) SetDefinitionEnabled(ctx context.Context, actor, projectID, id uuid.UUID, enabled bool, requestID string) (Definition, error) {
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return Definition{}, err
	}
	if !canMaintainProject(project) {
		return Definition{}, identity.ErrForbidden
	}
	var item Definition
	err = s.withProject(ctx, projectID, func(st *Store) error {
		var e error
		item, e = st.setEnabled(ctx, actor, projectID, id, enabled, requestID, project)
		return e
	})
	return item, err
}
func (s *Store) setEnabled(ctx context.Context, actor, projectID, id uuid.UUID, enabled bool, requestID string, project identity.Project) (Definition, error) {
	now := s.now()
	tag, err := s.writer().Exec(ctx, `
		UPDATE pipeline_definitions SET enabled = $3, updated_at = $4
		WHERE id = $1 AND project_id = $2`, id, projectID, enabled, now)
	if err != nil {
		return Definition{}, err
	}
	if tag.RowsAffected() != 1 {
		return Definition{}, identity.ErrNotFound
	}
	if !enabled {
		_, err = s.writer().Exec(ctx, `UPDATE pipeline_schedules SET active = false WHERE definition_id = $1`, id)
		if err != nil {
			return Definition{}, err
		}
	} else {
		item, err := s.readDefinition(ctx, projectID, id)
		if err != nil {
			return Definition{}, err
		}
		if item.SnapshotID != nil && !item.Missing {
			snapshot, err := s.StoredSnapshot(ctx, *item.SnapshotID)
			if err != nil {
				return Definition{}, err
			}
			claim := item.Source == "managed" && item.Path == ".flow.yaml"
			if err := s.syncSchedules(ctx, actor, projectID, *item.SnapshotID, snapshot, canProtect(project), item.ID, claim); err != nil {
				return Definition{}, err
			}
		}
	}
	_, err = s.writer().Exec(ctx, `
		INSERT INTO audit_events (id, actor_id, action, target, result, request_id, created_at)
		VALUES ($1, $2, 'compiler.definition', $3, 'ok', $4, $5)`,
		uuid.New(), actor, id.String(), requestID, now)
	if err != nil {
		return Definition{}, err
	}
	return s.readDefinition(ctx, projectID, id)
}

func (s *Store) ensureDefinition(ctx context.Context, actor, projectID uuid.UUID, filePath, source, name string, snapshotID uuid.UUID, sha string, missing bool) (uuid.UUID, error) {
	if (source == "managed" && snapshotID == uuid.Nil) || !ValidPipelinePath(filePath) || (source != "git" && source != "managed") {
		return uuid.Nil, ErrInvalidPath
	}
	if name == "" {
		name = path.Base(filePath)
	}
	if len(name) > 120 {
		name = name[:120]
	}
	now := s.now()
	var id uuid.UUID
	err := s.writer().QueryRow(ctx, `
		INSERT INTO pipeline_definitions (
			id, project_id, path, name, description, source_kind, enabled, missing, snapshot_id, commit_sha, created_at, updated_at
		) VALUES ($1, $2, $3, $4, '', $5, true, $6, $7, $8, $9, $9)
		ON CONFLICT (project_id, source_kind, path) DO UPDATE SET
			name = CASE WHEN EXCLUDED.snapshot_id IS NULL THEN pipeline_definitions.name ELSE EXCLUDED.name END,
			missing = EXCLUDED.missing,
			snapshot_id = EXCLUDED.snapshot_id,
			commit_sha = CASE WHEN EXCLUDED.commit_sha = '' THEN pipeline_definitions.commit_sha ELSE EXCLUDED.commit_sha END,
			updated_at = EXCLUDED.updated_at
		RETURNING id`,
		uuid.New(), projectID, filePath, name, source, missing, nullableID(snapshotID), sha, now).Scan(&id)
	return id, err
}

func (s *Store) markMissingGit(ctx context.Context, projectID uuid.UUID, present []string) error {
	_, err := s.writer().Exec(ctx, `
		UPDATE pipeline_definitions SET missing = true, updated_at = $3
		WHERE project_id = $1 AND source_kind = 'git' AND NOT (path = ANY ($2::text[]))`,
		projectID, present, s.now())
	if err != nil {
		return err
	}
	_, err = s.writer().Exec(ctx, `
		UPDATE pipeline_schedules SET active = false
		WHERE definition_id IN (
			SELECT id FROM pipeline_definitions WHERE project_id = $1 AND source_kind = 'git' AND missing
		)`, projectID)
	return err
}

func nullableID(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanDefinition(row rowScanner) (Definition, error) {
	var item Definition
	var snapshot *uuid.UUID
	err := row.Scan(&item.ID, &item.ProjectID, &item.Path, &item.Name, &item.Description, &item.Source, &item.Enabled, &item.Missing, &snapshot, &item.CommitSHA, &item.UpdatedAt)
	item.SnapshotID = snapshot
	return item, err
}
