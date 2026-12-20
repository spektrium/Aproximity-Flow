package engine

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/identity"
)

type projectBinding struct {
	Object   uuid.UUID
	Version  *uuid.UUID
	Revision *int64
	Path     string
}

func projectStorageContracts(ctx context.Context, tx pgx.Tx, pipeline, job uuid.UUID, protected bool, request compiler.Job, other []GrantFile) ([]projectBinding, []GrantFile, error) {
	if len(request.StorageConsume)+len(request.StoragePublish) == 0 {
		return nil, nil, nil
	}
	var project uuid.UUID
	var orgRole, projectRole string
	var permissions []string
	err := tx.QueryRow(ctx, `SELECT p.project_id,coalesce(m.role,''),coalesce(pm.role,''),coalesce(pm.permissions, ARRAY[]::text[])
		FROM pipeline_runs p JOIN projects pr ON pr.id=p.project_id JOIN users u ON u.id=p.created_by AND u.status='active'
		LEFT JOIN memberships m ON m.organization_id=pr.organization_id AND m.user_id=u.id
		LEFT JOIN effective_project_memberships pm ON pm.project_id=pr.id AND pm.user_id=u.id WHERE p.id=$1`,
		pipeline).Scan(&project, &orgRole, &projectRole, &permissions)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrPrivateInput
	}
	if err != nil {
		return nil, nil, err
	}
	role := identity.ProjectRole(orgRole, projectRole)
	var bindings []projectBinding
	var files []GrantFile
	for _, entry := range append(append([]compiler.StorageBinding{}, request.StorageConsume...), request.StoragePublish...) {
		var object uuid.UUID
		var current *uuid.UUID
		var revision int64
		var shielded bool
		err = tx.QueryRow(ctx, `SELECT id,current_id,revision,protected FROM project_storage_objects WHERE project_id=$1
			AND name=$2 AND deleted_at IS NULL FOR SHARE`, project, entry.Name).Scan(&object, &current, &revision, &shielded)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, ErrPrivateInput
		}
		if err != nil {
			return nil, nil, err
		}
		permission := identity.PermProjectStorageRead
		if entry.Version == "" {
			permission = identity.PermProjectStorageWrite
		}
		if shielded && !protected {
			return nil, nil, ErrPrivateInput
		}
		if shielded {
			permission = identity.PermProjectStorageManage
		}
		if !identity.ActorAllows(role, permissions, permission) {
			return nil, nil, ErrPrivateInput
		}
		binding := projectBinding{Object: object, Path: entry.Path}
		if entry.Version == "" {
			binding.Revision = &revision
			bindings = append(bindings, binding)
			continue
		}
		for _, f := range other {
			if f.Path == entry.Path {
				return nil, nil, ErrPrivateInput
			}
		}
		if entry.Version == "latest" {
			var prior *uuid.UUID
			err = tx.QueryRow(ctx, `SELECT b.version_id FROM job_attempts a LEFT JOIN project_storage_bindings b
				ON b.attempt_id=a.id AND b.path=$2 AND b.object_id=$3 WHERE a.job_id=$1 ORDER BY a.number DESC LIMIT 1`,
				job, entry.Path, object).Scan(&prior)
			switch {
			case err == nil:
				current = prior
			case !errors.Is(err, pgx.ErrNoRows):
				return nil, nil, err
			}
		} else {
			id, err := uuid.Parse(entry.Version)
			if err != nil {
				return nil, nil, ErrPrivateInput
			}
			current = &id
		}
		if current == nil {
			return nil, nil, ErrPrivateInput
		}
		file := GrantFile{ID: *current, Path: entry.Path, Private: true, ProjectStorage: true}
		err = tx.QueryRow(ctx, `SELECT sha256 FROM project_storage_versions WHERE id=$1 AND object_id=$2
			AND published_at IS NOT NULL AND cleanup_claim_until IS NULL FOR SHARE`, *current, object).Scan(&file.SHA256)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, ErrPrivateInput
		}
		if err != nil {
			return nil, nil, err
		}
		binding.Version = current
		bindings = append(bindings, binding)
		files = append(files, file)
	}
	return bindings, files, nil
}

func pinProjectBindings(ctx context.Context, tx pgx.Tx, attempt uuid.UUID, bindings []projectBinding) error {
	for _, b := range bindings {
		if _, err := tx.Exec(ctx, `INSERT INTO project_storage_bindings (attempt_id,object_id,path,version_id,write_revision)
			VALUES ($1,$2,$3,$4,$5)`, attempt, b.Object, b.Path, b.Version, b.Revision); err != nil {
			return err
		}
	}
	return nil
}

func readProjectBindings(ctx context.Context, tx pgx.Tx, attempt uuid.UUID) ([]GrantFile, error) {
	rows, err := tx.Query(ctx, `SELECT v.id,b.path,v.sha256 FROM project_storage_bindings b
		JOIN project_storage_versions v ON v.id=b.version_id WHERE b.attempt_id=$1 ORDER BY b.path`, attempt)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GrantFile
	for rows.Next() {
		file := GrantFile{Private: true, ProjectStorage: true}
		if err := rows.Scan(&file.ID, &file.Path, &file.SHA256); err != nil {
			return nil, err
		}
		out = append(out, file)
	}
	return out, rows.Err()
}
