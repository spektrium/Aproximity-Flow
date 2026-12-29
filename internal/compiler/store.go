package compiler

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"aproximity.dev/flow/internal/identity"
)

// Record is one stored snapshot. Rows are not updated.
type Record struct {
	ID        uuid.UUID `json:"id"`
	ProjectID uuid.UUID `json:"project_id"`
	Source    string    `json:"source"`
	Snapshot  Snapshot  `json:"snapshot"`
	CreatedAt time.Time `json:"created_at"`
}

// Store persists immutable pipeline snapshots.
type Store struct {
	gitTx    pgx.Tx
	Pool     *pgxpool.Pool
	Accounts *identity.Service
	Now      func() time.Time
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Lint compiles a document when the caller can read the project.
func (s *Store) Lint(ctx context.Context, actor, projectID uuid.UUID, source string) (Snapshot, error) {
	if _, err := s.Accounts.GetProject(ctx, actor, projectID); err != nil {
		return Snapshot{}, err
	}
	return s.compileSource(ctx, projectID, source)
}

// Save stores a new snapshot when the caller can maintain the project.
func (s *Store) Save(ctx context.Context, actor, projectID uuid.UUID, source, requestID string) (Record, error) {
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return Record{}, err
	}
	if !canMaintainProject(project) {
		return Record{}, identity.ErrForbidden
	}
	snapshot, err := s.compileSource(ctx, projectID, source)
	if err != nil {
		return Record{}, err
	}
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		return Record{}, err
	}
	record := Record{ID: uuid.New(), ProjectID: projectID, Source: source, Snapshot: snapshot, CreatedAt: s.now()}
	err = s.Pool.QueryRow(ctx, `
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
		if err := s.Pool.QueryRow(ctx, `SELECT role FROM pipeline_snapshots WHERE id = $1`, existing.ID).Scan(&role); err != nil {
			return Record{}, err
		}
		if role == "execution" {
			now := s.now()
			if _, err := s.Pool.Exec(ctx, `UPDATE pipeline_snapshots SET role = 'configuration', created_at = $2 WHERE id = $1 AND role = 'execution'`, existing.ID, now); err != nil {
				return Record{}, err
			}
			existing.CreatedAt = now
		}
		if err := s.bindManaged(ctx, actor, projectID, existing.ID, existing.Snapshot, canProtect(project)); err != nil {
			return Record{}, err
		}
		return existing, nil
	}
	if err != nil {
		return Record{}, err
	}
	if _, err := s.Pool.Exec(ctx, `
		INSERT INTO audit_events (id, actor_id, action, target, result, request_id, created_at)
		VALUES ($1, $2, 'compiler.snapshot', $3, 'ok', $4, $5)`,
		uuid.New(), actor, record.ID.String(), requestID, record.CreatedAt); err != nil {
		return Record{}, err
	}
	if err := s.bindManaged(ctx, actor, projectID, record.ID, snapshot, canProtect(project)); err != nil {
		return Record{}, err
	}
	return record, nil
}

func (s *Store) bindManaged(ctx context.Context, actor, projectID, snapshotID uuid.UUID, snapshot Snapshot, authorized bool) error {
	id, err := s.ensureDefinition(ctx, actor, projectID, ".flow.yaml", "managed", snapshot.Name, snapshotID, "", false)
	if err != nil {
		return err
	}
	return s.syncSchedules(ctx, actor, projectID, snapshotID, snapshot, authorized, id, true)
}

// StoredSnapshot loads a compiled plan by id. It does not check the caller.
func (s *Store) StoredSnapshot(ctx context.Context, id uuid.UUID) (Snapshot, error) {
	var raw []byte
	err := s.Pool.QueryRow(ctx, `SELECT compiled FROM pipeline_snapshots WHERE id = $1`, id).Scan(&raw)
	if err != nil {
		return Snapshot{}, err
	}
	var snapshot Snapshot
	err = json.Unmarshal(raw, &snapshot)
	return snapshot, err
}

// SnapshotSource returns the YAML stored for one snapshot in the project.
func (s *Store) SnapshotSource(ctx context.Context, actor, projectID, snapshotID uuid.UUID) (string, error) {
	if _, err := s.Accounts.GetProject(ctx, actor, projectID); err != nil {
		return "", err
	}
	var source string
	err := s.Pool.QueryRow(ctx, `SELECT source_yaml FROM pipeline_snapshots WHERE id = $1 AND project_id = $2`, snapshotID, projectID).Scan(&source)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", identity.ErrNotFound
	}
	return source, err
}

// Latest returns the newest snapshot in the caller's scope.
func (s *Store) Latest(ctx context.Context, actor, projectID uuid.UUID) (Record, error) {
	if _, err := s.Accounts.GetProject(ctx, actor, projectID); err != nil {
		return Record{}, err
	}
	record, err := s.scan(s.Pool.QueryRow(ctx, `
		SELECT id, project_id, source_yaml, compiled, created_at
		FROM pipeline_snapshots WHERE project_id = $1 AND role = 'configuration'
		ORDER BY created_at DESC LIMIT 1`, projectID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Record{}, identity.ErrNotFound
	}
	return record, err
}

func (s *Store) compileSource(ctx context.Context, projectID uuid.UUID, source string) (Snapshot, error) {
	digests, err := IncludeDigests([]byte(source))
	if err != nil {
		return Snapshot{}, err
	}
	templates := map[string][]byte{}
	for _, digest := range digests {
		record, err := s.byDigest(ctx, projectID, digest)
		if errors.Is(err, pgx.ErrNoRows) {
			return Snapshot{}, &Invalid{Failures: []Failure{{Field: "include", Code: "unknown", Message: "That snapshot is not in this project."}}}
		}
		if err != nil {
			return Snapshot{}, err
		}
		templates[digest] = []byte(record.Source)
	}
	return CompileWith([]byte(source), templates)
}

func (s *Store) byDigest(ctx context.Context, projectID uuid.UUID, digest string) (Record, error) {
	return s.scan(s.writer().QueryRow(ctx, `
		SELECT id, project_id, source_yaml, compiled, created_at
		FROM pipeline_snapshots WHERE project_id = $1 AND digest = $2`, projectID, digest))
}

func (s *Store) scan(row pgx.Row) (Record, error) {
	var record Record
	var compiled []byte
	err := row.Scan(&record.ID, &record.ProjectID, &record.Source, &compiled, &record.CreatedAt)
	if err != nil {
		return Record{}, err
	}
	if err := json.Unmarshal(compiled, &record.Snapshot); err != nil {
		return Record{}, err
	}
	return record, nil
}

func canProtect(project identity.Project) bool {
	return project.Allows(identity.PermPipelineRunProtected)
}

func canMaintain(role string) bool {
	if role == "owner" || role == "admin" {
		return identity.CanWriteProject(role, "")
	}
	return identity.CanWriteProject("member", role)
}

func canMaintainProject(project identity.Project) bool {
	return canMaintain(project.Role) || project.Allows(identity.PermPipelineWrite)
}
