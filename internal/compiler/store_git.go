package compiler

import (
	"context"
	"encoding/json"
	"errors"
	"path"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/identity"
)

// PipelineFile is one document read from a commit. Discovery does not start it.
type PipelineFile struct {
	Path   string
	Source string
}

// Discovery is the result of reading a commit. Failures do not delete older runs.
type Discovery struct {
	Definitions []Definition `json:"definitions"`
	Failures    []Failure    `json:"failures"`
}

func (s *Store) maintainDefinitions(ctx context.Context, actor, projectID uuid.UUID) (identity.Project, error) {
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return identity.Project{}, err
	}
	if !canMaintainProject(project) {
		return identity.Project{}, identity.ErrForbidden
	}
	return project, nil
}

// SaveGitSource stores the YAML from one commit as that path's git definition.
// The snapshot is the file at sha, not whichever configuration was saved last.
func (s *Store) SaveGitSource(ctx context.Context, actor, projectID uuid.UUID, filePath, source, sha, requestID string) (Definition, Record, error) {
	project, err := s.maintainDefinitions(ctx, actor, projectID)
	if err != nil {
		return Definition{}, Record{}, err
	}
	var item Definition
	var record Record
	err = s.withSource(ctx, projectID, func(st *Store) error {
		var e error
		item, record, e = st.saveGitSource(ctx, actor, projectID, filePath, source, sha, requestID, project)
		return e
	})
	return item, record, err
}

func (s *Store) saveGitSource(ctx context.Context, actor, projectID uuid.UUID, filePath, source, sha, requestID string, project identity.Project) (Definition, Record, error) {
	if !ValidPipelinePath(filePath) {
		return Definition{}, Record{}, ErrInvalidPath
	}
	snapshot, err := s.compileSource(ctx, projectID, source)
	if err != nil {
		return Definition{}, Record{}, WithFile(err, filePath)
	}
	record, err := s.insertSnapshot(ctx, actor, projectID, source, snapshot)
	if err != nil {
		return Definition{}, Record{}, err
	}
	id, err := s.ensureDefinition(ctx, actor, projectID, filePath, "git", snapshot.Name, record.ID, sha, false)
	if err != nil {
		return Definition{}, Record{}, err
	}
	if err := s.syncSchedules(ctx, actor, projectID, record.ID, snapshot, canProtect(project), id, false); err != nil {
		return Definition{}, Record{}, err
	}
	_, _ = s.writer().Exec(ctx, `
		INSERT INTO audit_events (id, actor_id, action, target, result, request_id, created_at)
		VALUES ($1, $2, 'compiler.definition', $3, 'ok', $4, $5)`,
		uuid.New(), actor, id.String(), requestID, s.now())
	item, err := s.readDefinition(ctx, projectID, id)
	return item, record, err
}

// ApplyGitFiles updates git definitions to the files of one commit and marks
// removed paths missing. It does not create a run.
func (s *Store) ApplyGitFiles(ctx context.Context, actor, projectID uuid.UUID, sha string, files []PipelineFile, requestID string) (Discovery, error) {
	project, err := s.maintainDefinitions(ctx, actor, projectID)
	if err != nil {
		return Discovery{}, err
	}
	var result Discovery
	err = s.withSource(ctx, projectID, func(st *Store) error {
		var e error
		result, e = st.applyGitFiles(ctx, actor, projectID, sha, files, requestID, project)
		return e
	})
	return result, err
}

func (s *Store) applyGitFiles(ctx context.Context, actor, projectID uuid.UUID, sha string, files []PipelineFile, requestID string, project identity.Project) (Discovery, error) {
	found := Discovery{Definitions: []Definition{}, Failures: []Failure{}}
	present := make([]string, 0, len(files))
	for _, file := range files {
		if !ValidPipelinePath(file.Path) {
			continue
		}
		item, record, err := s.saveGitSource(ctx, actor, projectID, file.Path, file.Source, sha, requestID, project)
		if err != nil {
			var invalid *Invalid
			if errors.As(err, &invalid) {
				for _, failure := range invalid.Failures {
					failure.File = file.Path
					found.Failures = append(found.Failures, failure)
				}
				// The file is still in the commit. Keep the previous snapshot and do not mark it missing.
				present = append(present, file.Path)
				if kept, keepErr := s.keepInvalidGitFile(ctx, actor, projectID, file.Path, sha); keepErr != nil {
					return Discovery{}, keepErr
				} else if kept.ID != uuid.Nil {
					found.Definitions = append(found.Definitions, kept)
				}
				continue
			}
			return Discovery{}, err
		}
		item.SnapshotID = &record.ID
		item.CommitSHA = sha
		present = append(present, file.Path)
		found.Definitions = append(found.Definitions, item)
	}
	if err := s.markMissingGit(ctx, projectID, present); err != nil {
		return Discovery{}, err
	}
	return found, nil
}

func (s *Store) keepInvalidGitFile(ctx context.Context, actor, projectID uuid.UUID, filePath, sha string) (Definition, error) {
	tag, err := s.writer().Exec(ctx, `
		UPDATE pipeline_definitions SET missing = false, commit_sha = $3, updated_at = $4
		WHERE project_id = $1 AND source_kind = 'git' AND path = $2`, projectID, filePath, sha, s.now())
	if err != nil {
		return Definition{}, err
	}
	if tag.RowsAffected() == 0 {
		if _, err := s.ensureDefinition(ctx, actor, projectID, filePath, "git", path.Base(filePath), uuid.Nil, sha, false); err != nil {
			return Definition{}, err
		}
	}
	var id uuid.UUID
	if err := s.writer().QueryRow(ctx, `SELECT id FROM pipeline_definitions WHERE project_id = $1 AND source_kind = 'git' AND path = $2`, projectID, filePath).Scan(&id); err != nil {
		return Definition{}, err
	}
	return s.readDefinition(ctx, projectID, id)
}

func (s *Store) insertSnapshot(ctx context.Context, actor, projectID uuid.UUID, source string, snapshot Snapshot) (Record, error) {
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		return Record{}, err
	}
	record := Record{ID: uuid.New(), ProjectID: projectID, Source: source, Snapshot: snapshot, CreatedAt: s.now()}
	err = s.writer().QueryRow(ctx, `
		INSERT INTO pipeline_snapshots (id, project_id, source_yaml, compiled, compiler_version, digest, created_by, created_at)
		VALUES ($1, $2, $3, $4::jsonb, $5, $6, $7, $8)
		ON CONFLICT (project_id, digest) DO NOTHING
		RETURNING id, created_at`,
		record.ID, projectID, source, string(encoded), snapshot.CompilerVersion, snapshot.Digest, actor, record.CreatedAt,
	).Scan(&record.ID, &record.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		existing, err := s.byDigest(ctx, projectID, snapshot.Digest)
		if err != nil {
			return Record{}, err
		}
		var role string
		if err := s.writer().QueryRow(ctx, `SELECT role FROM pipeline_snapshots WHERE id = $1`, existing.ID).Scan(&role); err != nil {
			return Record{}, err
		}
		if role == "execution" {
			now := s.now()
			if _, err := s.writer().Exec(ctx, `UPDATE pipeline_snapshots SET role = 'configuration', created_at = $2 WHERE id = $1 AND role = 'execution'`, existing.ID, now); err != nil {
				return Record{}, err
			}
			existing.CreatedAt = now
		}
		return existing, nil
	}
	return record, err
}
