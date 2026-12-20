package artifacts

import (
	"context"
	"errors"
	"io"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/identity"
)

func (s *Store) getProjectStorageBinding(ctx context.Context, access projectStorageAccess, id, version uuid.UUID, write bool) (ProjectObject, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return ProjectObject{}, err
	}
	defer tx.Rollback(ctx)
	out, err := s.authorizeProjectStorage(ctx, tx, access, id, version, write, false)
	if err != nil {
		return ProjectObject{}, err
	}
	return out, tx.Commit(ctx)
}

func (s *Store) authorizeProjectStorage(ctx context.Context, tx pgx.Tx, access projectStorageAccess, id, version uuid.UUID, write, lock bool) (ProjectObject, error) {
	if access.attempt == uuid.Nil {
		return s.browserObject(ctx, tx, access, id, write, lock)
	}
	scope, err := s.privateAttempt(ctx, tx, access.token, access.attempt, access.epoch)
	if err != nil || scope.project != access.project {
		if err == nil {
			err = ErrNotFound
		}
		return ProjectObject{}, err
	}
	var org, project string
	var permissions []string
	err = tx.QueryRow(ctx, `SELECT coalesce(m.role,''),coalesce(pm.role,''),coalesce(pm.permissions, ARRAY[]::text[]) FROM pipeline_runs p
		JOIN projects pr ON pr.id=p.project_id JOIN users u ON u.id=p.created_by AND u.status='active'
		LEFT JOIN memberships m ON m.organization_id=pr.organization_id AND m.user_id=u.id
		LEFT JOIN effective_project_memberships pm ON pm.project_id=pr.id AND pm.user_id=u.id
		WHERE p.id=$1`, scope.run).Scan(&org, &project, &permissions)
	if errors.Is(err, pgx.ErrNoRows) {
		return ProjectObject{}, ErrNotFound
	}
	if err != nil {
		return ProjectObject{}, err
	}
	role := identity.ProjectRole(org, project)
	lockClause := ""
	if lock {
		lockClause = " FOR UPDATE"
	}
	object, err := scanProjectObject(tx.QueryRow(ctx, `SELECT `+projectObjectColumns+` FROM project_storage_objects
		WHERE id=$1 AND project_id=$2`+lockClause, id, scope.project))
	if err != nil {
		return ProjectObject{}, err
	}
	if (object.Protected && !scope.trusted) || !projectStorageAllows(role, permissions, object.Protected, write) {
		return ProjectObject{}, ErrNotFound
	}
	var authorized bool
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM project_storage_bindings
		WHERE attempt_id=$1 AND object_id=$2 AND path=$3
		  AND (($4 AND write_revision IS NOT NULL) OR (NOT $4 AND version_id=$5)))`,
		access.attempt, id, access.path, write, version).Scan(&authorized)
	if err != nil {
		return ProjectObject{}, err
	}
	if !authorized {
		return ProjectObject{}, ErrNotFound
	}
	return object, nil
}

func (s *Store) RunnerProjectUpload(ctx context.Context, token string, attempt uuid.UUID, epoch int64, path, sha string, body io.Reader) (ProjectObject, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return ProjectObject{}, err
	}
	defer tx.Rollback(ctx)
	scope, err := s.privateAttempt(ctx, tx, token, attempt, epoch)
	if err != nil {
		return ProjectObject{}, err
	}
	var id uuid.UUID
	var revision int64
	err = tx.QueryRow(ctx, `SELECT b.object_id,b.write_revision FROM project_storage_bindings b
		JOIN project_storage_objects o ON o.id=b.object_id
		WHERE b.attempt_id=$1 AND b.path=$2 AND b.write_revision IS NOT NULL AND o.project_id=$3`,
		attempt, path, scope.project).Scan(&id, &revision)
	if errors.Is(err, pgx.ErrNoRows) {
		return ProjectObject{}, ErrNotFound
	}
	if err != nil {
		return ProjectObject{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ProjectObject{}, err
	}
	access := projectStorageAccess{project: scope.project, epoch: epoch, attempt: attempt, token: token, path: path}
	return s.putProjectVersion(ctx, access, id, revision, sha, body, "")
}

func (s *Store) RunnerProjectDownload(ctx context.Context, token string, attempt uuid.UUID, epoch int64, version uuid.UUID, path string) (ProjectVersion, io.ReadCloser, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return ProjectVersion{}, nil, err
	}
	defer tx.Rollback(ctx)
	scope, err := s.privateAttempt(ctx, tx, token, attempt, epoch)
	if err != nil {
		return ProjectVersion{}, nil, err
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `SELECT b.object_id FROM project_storage_bindings b JOIN project_storage_objects o ON o.id=b.object_id
		WHERE b.attempt_id=$1 AND b.version_id=$2 AND b.path=$3 AND o.project_id=$4`, attempt, version, path, scope.project).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ProjectVersion{}, nil, ErrNotFound
	}
	if err != nil {
		return ProjectVersion{}, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ProjectVersion{}, nil, err
	}
	return s.openProjectVersion(ctx, projectStorageAccess{project: scope.project, epoch: epoch, attempt: attempt, token: token, path: path}, id, version, "")
}
