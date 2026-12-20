package artifacts

import (
	"bytes"
	"context"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/blobstore"
	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/identity"
)

const projectClass = "project-storage-v1"
const projectStorageQuota = 512 << 20

type ProjectObject struct {
	VersionCount *int64     `json:"version_count,omitempty"`
	CurrentBytes *int64     `json:"current_bytes,omitempty"`
	Published    *time.Time `json:"published_at,omitempty"`
	ID           uuid.UUID  `json:"id"`
	Name         string     `json:"name"`
	Protected    bool       `json:"protected"`
	Revision     int64      `json:"revision"`
	Current      *uuid.UUID `json:"current_version,omitempty"`
	Deleted      *time.Time `json:"deleted_at,omitempty"`
}

type ProjectVersion struct {
	ID        uuid.UUID `json:"id"`
	Bytes     int64     `json:"bytes"`
	SHA256    string    `json:"sha256"`
	Published time.Time `json:"published_at"`
	backend   string
	key       string
}

type projectStorageAccess struct {
	project, actor, attempt uuid.UUID
	token                   string
	epoch                   int64
	path                    string
}

func (s *Store) projectStoreCipher(id string) (cipher.AEAD, error) {
	for _, master := range append([][]byte{s.PrivateKey}, s.PreviousPrivateKeys...) {
		if len(master) == 32 && blobstore.ClassKeyID(projectClass, master) == id {
			return blobstore.ClassCipher(projectClass, master)
		}
	}
	return nil, ErrUnavailable
}

func projectObjectKey(id uuid.UUID) string { return "project-" + id.String() }

func projectObjectIdentity(project, object, version uuid.UUID) []byte {
	return []byte(projectClass + "/" + project.String() + "/" + object.String() + "/" + version.String())
}

func scanProjectObject(row pgx.Row) (ProjectObject, error) {
	var object ProjectObject
	err := row.Scan(&object.ID, &object.Name, &object.Protected, &object.Revision, &object.Current, &object.Deleted)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return object, err
}

const projectObjectColumns = "id,name,protected,revision,current_id,deleted_at"
const projectVersionColumns = "id,bytes,sha256,published_at,backend,key_id"

func projectStorageAllows(role string, permissions []string, protected, write bool) bool {
	switch {
	case protected:
		return identity.ActorAllows(role, permissions, identity.PermProjectStorageManage)
	case write:
		return identity.ActorAllows(role, permissions, identity.PermProjectStorageWrite)
	default:
		return identity.ActorAllows(role, permissions, identity.PermProjectStorageRead)
	}
}

func (s *Store) browserObject(ctx context.Context, q rowQuery, access projectStorageAccess, id uuid.UUID, write, lock bool) (ProjectObject, error) {
	var orgRole, projectRole string
	var permissions []string
	err := q.QueryRow(ctx, `SELECT coalesce(m.role,''),coalesce(pm.role,''),coalesce(pm.permissions, ARRAY[]::text[])
		FROM projects p JOIN users u ON u.id=$2 AND u.status='active'
		LEFT JOIN memberships m ON m.organization_id=p.organization_id AND m.user_id=u.id
		LEFT JOIN effective_project_memberships pm ON pm.project_id=p.id AND pm.user_id=u.id WHERE p.id=$1`,
		access.project, access.actor).Scan(&orgRole, &projectRole, &permissions)
	if errors.Is(err, pgx.ErrNoRows) {
		return ProjectObject{}, ErrNotFound
	}
	if err != nil {
		return ProjectObject{}, err
	}
	role := identity.ProjectRole(orgRole, projectRole)
	if !projectStorageAllows(role, permissions, false, write) {
		return ProjectObject{}, ErrNotFound
	}
	lockClause := ""
	if lock {
		lockClause = " FOR UPDATE"
	}
	object, err := scanProjectObject(q.QueryRow(ctx, `SELECT `+projectObjectColumns+` FROM project_storage_objects
		WHERE id=$1 AND project_id=$2`+lockClause, id, access.project))
	if err != nil {
		return ProjectObject{}, err
	}
	if !projectStorageAllows(role, permissions, object.Protected, write) {
		return ProjectObject{}, ErrNotFound
	}
	return object, nil
}

func (s *Store) ListProjectObjects(ctx context.Context, actor, project uuid.UUID) ([]ProjectObject, error) {
	p, err := s.Accounts.GetProject(ctx, actor, project)
	if err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT `+projectObjectColumns+`,v.total,v.current_bytes,v.published
 FROM project_storage_objects o
 CROSS JOIN LATERAL (
 SELECT count(*) AS total, max(bytes) FILTER (WHERE id=o.current_id) AS current_bytes,
 max(published_at) FILTER (WHERE id=o.current_id) AS published
 FROM project_storage_versions WHERE object_id=o.id AND published_at IS NOT NULL AND cleanup_claim_until IS NULL
 ) v WHERE project_id=$1
 AND (NOT protected OR $2) ORDER BY name LIMIT 500`, project, p.Allows(identity.PermProjectStorageManage))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []ProjectObject{}
	for rows.Next() {
		var item ProjectObject
		err := rows.Scan(&item.ID, &item.Name, &item.Protected, &item.Revision, &item.Current, &item.Deleted, &item.VersionCount, &item.CurrentBytes, &item.Published)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) CreateProjectObject(ctx context.Context, actor, project uuid.UUID, name string, protected bool, request string) (ProjectObject, error) {
	if !compiler.ValidProjectStorageName(name) {
		return ProjectObject{}, ErrInvalid
	}
	p, err := s.Accounts.GetProject(ctx, actor, project)
	if err != nil {
		return ProjectObject{}, err
	}
	if !projectStorageAllows(p.Role, p.Permissions, protected, true) {
		return ProjectObject{}, identity.ErrForbidden
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return ProjectObject{}, err
	}
	defer tx.Rollback(ctx)
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM projects WHERE id=$1 FOR NO KEY UPDATE`, project).Scan(&id); err != nil {
		return ProjectObject{}, err
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM project_storage_objects WHERE project_id=$1`, project).Scan(&count); err != nil {
		return ProjectObject{}, err
	}
	if count >= 500 {
		return ProjectObject{}, ErrTooLarge
	}
	item, err := scanProjectObject(tx.QueryRow(ctx, `INSERT INTO project_storage_objects (id,project_id,name,protected)
		VALUES ($1,$2,$3,$4) ON CONFLICT (project_id,name) DO NOTHING RETURNING `+projectObjectColumns,
		uuid.New(), project, name, protected))
	if errors.Is(err, ErrNotFound) {
		return ProjectObject{}, ErrConflict
	}
	if err != nil {
		return ProjectObject{}, err
	}
	if err := auditProjectStorage(ctx, tx, projectStorageAccess{actor: actor}, "create", item.ID, request); err != nil {
		return ProjectObject{}, err
	}
	return item, tx.Commit(ctx)
}

func auditProjectStorage(ctx context.Context, tx pgx.Tx, access projectStorageAccess, action string, id uuid.UUID, request string) error {
	var actor *uuid.UUID
	if access.actor != uuid.Nil {
		actor = &access.actor
	}
	if access.attempt != uuid.Nil {
		request = access.attempt.String()
	}
	_, err := tx.Exec(ctx, `INSERT INTO audit_events (id,actor_id,action,target,result,request_id,created_at)
		VALUES ($1,$2,$3,$4,'ok',$5,clock_timestamp())`, uuid.New(), actor, "project_storage."+action, id.String(), request)
	return err
}

func scanProjectVersion(row pgx.Row) (ProjectVersion, error) {
	var v ProjectVersion
	err := row.Scan(&v.ID, &v.Bytes, &v.SHA256, &v.Published, &v.backend, &v.key)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return v, err
}

func (s *Store) ProjectVersions(ctx context.Context, actor, project, id uuid.UUID) ([]ProjectVersion, error) {
	if _, err := s.browserObject(ctx, s.Pool, projectStorageAccess{project: project, actor: actor}, id, false, false); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT `+projectVersionColumns+` FROM project_storage_versions
		WHERE object_id=$1 AND published_at IS NOT NULL AND cleanup_claim_until IS NULL ORDER BY published_at DESC,id LIMIT 100`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []ProjectVersion{}
	for rows.Next() {
		item, err := scanProjectVersion(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) OpenProjectVersion(ctx context.Context, actor, project, id, version uuid.UUID, request string) (ProjectVersion, io.ReadCloser, error) {
	return s.openProjectVersion(ctx, projectStorageAccess{project: project, actor: actor}, id, version, request)
}

func (s *Store) openProjectVersion(ctx context.Context, access projectStorageAccess, id, version uuid.UUID, request string) (ProjectVersion, io.ReadCloser, error) {
	ctx, cancel := context.WithTimeout(ctx, privateTimeout)
	defer cancel()
	object, err := s.getProjectStorageBinding(ctx, access, id, version, false)
	if err != nil {
		return ProjectVersion{}, nil, err
	}
	if version == uuid.Nil {
		if object.Current == nil || object.Deleted != nil {
			return ProjectVersion{}, nil, ErrNotFound
		}
		version = *object.Current
	}
	v, err := scanProjectVersion(s.Pool.QueryRow(ctx, `SELECT `+projectVersionColumns+` FROM project_storage_versions
		WHERE object_id=$1 AND id=$2 AND published_at IS NOT NULL AND cleanup_claim_until IS NULL`, object.ID, version))
	if err != nil {
		return ProjectVersion{}, nil, err
	}
	b := s.privateBackend(v.backend)
	if b == nil || v.Bytes > MaxPrivateBytes {
		return ProjectVersion{}, nil, ErrUnavailable
	}
	aead, err := s.projectStoreCipher(v.key)
	if err != nil {
		return ProjectVersion{}, nil, err
	}
	f, err := b.Open(ctx, projectObjectKey(v.ID))
	if err != nil {
		return ProjectVersion{}, nil, err
	}
	raw, err := io.ReadAll(blobstore.Limit(ctx, f, v.Bytes+int64(aead.Overhead())))
	_ = f.Close()
	if err != nil {
		return ProjectVersion{}, nil, err
	}
	data, err := aead.Open(raw[:0], nil, raw, projectObjectIdentity(access.project, object.ID, v.ID))
	if err != nil || int64(len(data)) != v.Bytes || storageDigest(data) != v.SHA256 {
		return ProjectVersion{}, nil, ErrUnavailable
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return ProjectVersion{}, nil, err
	}
	defer tx.Rollback(ctx)
	if _, err := s.authorizeProjectStorage(ctx, tx, access, id, version, false, false); err != nil {
		return ProjectVersion{}, nil, err
	}
	if err := auditProjectStorage(ctx, tx, access, "read", v.ID, request); err != nil {
		return ProjectVersion{}, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ProjectVersion{}, nil, err
	}
	return v, io.NopCloser(bytes.NewReader(data)), nil
}

func storageDigest(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }

func (s *Store) PutProjectVersion(ctx context.Context, actor, project, id uuid.UUID, revision int64, raw io.Reader, request string) (ProjectObject, error) {
	return s.putProjectVersion(ctx, projectStorageAccess{project: project, actor: actor}, id, revision, "", raw, request)
}

func (s *Store) putProjectVersion(ctx context.Context, access projectStorageAccess, id uuid.UUID, revision int64, expected string, raw io.Reader, request string) (ProjectObject, error) {
	ctx, cancel := context.WithTimeout(ctx, privateTimeout)
	defer cancel()
	if _, err := s.getProjectStorageBinding(ctx, access, id, uuid.Nil, true); err != nil {
		return ProjectObject{}, err
	}
	body, err := io.ReadAll(blobstore.Limit(ctx, raw, MaxPrivateBytes))
	if errors.Is(err, blobstore.ErrTooLarge) {
		return ProjectObject{}, ErrTooLarge
	}
	if err != nil {
		return ProjectObject{}, err
	}
	v := ProjectVersion{ID: uuid.New(), SHA256: storageDigest(body), Bytes: int64(len(body)), backend: s.backend(), key: blobstore.ClassKeyID(projectClass, s.PrivateKey)}
	if v.Bytes == 0 || (expected != "" && expected != v.SHA256) {
		return ProjectObject{}, ErrInvalid
	}
	same, err := s.reserveProjectVersion(ctx, access, id, revision, v)
	if err != nil || same.ID != uuid.Nil {
		return same, err
	}
	backend := s.privateBackend(v.backend)
	if backend == nil {
		return ProjectObject{}, ErrUnavailable
	}
	aead, err := s.projectStoreCipher(v.key)
	if err != nil {
		return ProjectObject{}, err
	}
	ciphertext := aead.Seal(nil, nil, body, projectObjectIdentity(access.project, id, v.ID))
	n, sum, err := backend.Put(ctx, projectObjectKey(v.ID), bytes.NewReader(ciphertext))
	if err != nil {
		return ProjectObject{}, err
	}
	if n != int64(len(ciphertext)) || sum != storageDigest(ciphertext) {
		return ProjectObject{}, ErrUnavailable
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return ProjectObject{}, err
	}
	defer tx.Rollback(ctx)
	o, err := s.authorizeProjectStorage(ctx, tx, access, id, uuid.Nil, true, true)
	if err != nil {
		return ProjectObject{}, err
	}
	if repeat, err := repeatedProjectPublication(ctx, tx, access, id, v); repeat || err != nil {
		return o, err
	}
	if o.Deleted != nil || o.Revision != revision {
		return ProjectObject{}, ErrConflict
	}
	tag, err := tx.Exec(ctx, `UPDATE project_storage_versions SET published_at=clock_timestamp()
		WHERE id=$1 AND published_at IS NULL AND cleanup_claim_until IS NULL AND created_at>clock_timestamp()-interval '10 minutes'`, v.ID)
	if err != nil {
		return ProjectObject{}, err
	}
	if tag.RowsAffected() != 1 {
		return ProjectObject{}, ErrConflict
	}
	up, err := scanProjectObject(tx.QueryRow(ctx, `UPDATE project_storage_objects SET current_id=$2,revision=revision+1
		WHERE id=$1 RETURNING `+projectObjectColumns, id, v.ID))
	if err != nil {
		return ProjectObject{}, err
	}
	if err := auditProjectStorage(ctx, tx, access, "publish", v.ID, request); err != nil {
		return ProjectObject{}, err
	}
	return up, tx.Commit(ctx)
}

func repeatedProjectPublication(ctx context.Context, tx pgx.Tx, access projectStorageAccess, id uuid.UUID, v ProjectVersion) (bool, error) {
	if access.attempt == uuid.Nil {
		return false, nil
	}
	var hash string
	err := tx.QueryRow(ctx, `SELECT sha256 FROM project_storage_versions WHERE object_id=$1 AND attempt_id=$2
		AND published_at IS NOT NULL`, id, access.attempt).Scan(&hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if hash != v.SHA256 {
		return true, ErrConflict
	}
	return true, nil
}

func (s *Store) reserveProjectVersion(ctx context.Context, access projectStorageAccess, id uuid.UUID, revision int64, v ProjectVersion) (ProjectObject, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return ProjectObject{}, err
	}
	defer tx.Rollback(ctx)
	o, err := s.authorizeProjectStorage(ctx, tx, access, id, uuid.Nil, true, true)
	if err != nil {
		return ProjectObject{}, err
	}
	if repeat, err := repeatedProjectPublication(ctx, tx, access, id, v); repeat || err != nil {
		return o, err
	}
	if o.Deleted != nil || o.Revision != revision {
		return ProjectObject{}, ErrConflict
	}
	var p uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM projects WHERE id=$1 FOR NO KEY UPDATE`, access.project).Scan(&p); err != nil {
		return ProjectObject{}, err
	}
	var used int64
	if err := tx.QueryRow(ctx, `SELECT coalesce(sum(v.bytes),0) FROM project_storage_versions v
		JOIN project_storage_objects o ON o.id=v.object_id WHERE o.project_id=$1`, p).Scan(&used); err != nil {
		return ProjectObject{}, err
	}
	if used+v.Bytes > projectStorageQuota {
		return ProjectObject{}, ErrTooLarge
	}
	var actor, attempt *uuid.UUID
	if access.actor != uuid.Nil {
		actor = &access.actor
	}
	if access.attempt != uuid.Nil {
		attempt = &access.attempt
	}
	if _, err := tx.Exec(ctx, `INSERT INTO project_storage_versions
		(id,object_id,sha256,bytes,backend,key_id,actor_id,attempt_id) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		v.ID, id, v.SHA256, v.Bytes, v.backend, v.key, actor, attempt); err != nil {
		return ProjectObject{}, err
	}
	return ProjectObject{}, tx.Commit(ctx)
}

func (s *Store) ChangeProjectPointer(ctx context.Context, actor, project, id, restore uuid.UUID, revision int64, request string) (ProjectObject, error) {
	access := projectStorageAccess{project: project, actor: actor}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return ProjectObject{}, err
	}
	defer tx.Rollback(ctx)
	o, err := s.authorizeProjectStorage(ctx, tx, access, id, uuid.Nil, true, true)
	if err != nil {
		return ProjectObject{}, err
	}
	if o.Revision != revision || (restore == uuid.Nil && o.Deleted != nil) {
		return ProjectObject{}, ErrConflict
	}
	action := "delete"
	query := `UPDATE project_storage_objects SET current_id=NULL,deleted_at=clock_timestamp(),revision=revision+1 WHERE id=$1 AND $2::uuid IS NULL`
	var revisionID *uuid.UUID
	if restore != uuid.Nil {
		action = "restore"
		var existing uuid.UUID
		err = tx.QueryRow(ctx, `SELECT id FROM project_storage_versions WHERE id=$1 AND object_id=$2 AND published_at IS NOT NULL
			AND cleanup_claim_until IS NULL FOR SHARE`, restore, id).Scan(&existing)
		if errors.Is(err, pgx.ErrNoRows) {
			return ProjectObject{}, ErrNotFound
		}
		if err != nil {
			return ProjectObject{}, err
		}
		query = `UPDATE project_storage_objects SET current_id=$2,deleted_at=NULL,revision=revision+1 WHERE id=$1`
		revisionID = &restore
	}
	updated, err := scanProjectObject(tx.QueryRow(ctx, query+" RETURNING "+projectObjectColumns, id, revisionID))
	if err != nil {
		return ProjectObject{}, err
	}
	if err := auditProjectStorage(ctx, tx, access, action, id, request); err != nil {
		return ProjectObject{}, err
	}
	return updated, tx.Commit(ctx)
}

// SweepProjectStorage reclaims abandoned uploads and inactive historical versions.
func (s *Store) SweepProjectStorage(ctx context.Context) error {
	for range 50 {
		var id uuid.UUID
		var backend string
		var claim time.Time
		err := s.Pool.QueryRow(ctx, `WITH eligible AS (
			SELECT v.id FROM project_storage_versions v JOIN project_storage_objects o ON o.id=v.object_id
			WHERE o.current_id IS DISTINCT FROM v.id AND (v.cleanup_claim_until IS NULL OR v.cleanup_claim_until<clock_timestamp())
			AND ((v.published_at IS NULL AND v.created_at<clock_timestamp()-interval '1 hour')
			  OR ((o.deleted_at<clock_timestamp()-interval '14 days'
			       OR (v.published_at<$1
			           AND (SELECT count(*) FROM project_storage_versions newer WHERE newer.object_id=o.id
			               AND (newer.published_at,newer.id)>(v.published_at,v.id))>=5))
			      AND NOT EXISTS (SELECT FROM project_storage_bindings b JOIN job_attempts a ON a.id=b.attempt_id
			          JOIN job_runs j ON j.id=a.job_id JOIN pipeline_runs r ON r.id=j.pipeline_id
			          LEFT JOIN leases l ON l.attempt_id=a.id
			          WHERE b.version_id=v.id AND (r.finished_at IS NULL
			              OR (l.released_at IS NULL AND l.expires_at>clock_timestamp())))))
			ORDER BY v.created_at LIMIT 1 FOR UPDATE OF o,v SKIP LOCKED
		)
		UPDATE project_storage_versions v SET cleanup_claim_until=clock_timestamp()+interval '10 minutes'
		FROM eligible WHERE v.id=eligible.id RETURNING v.id,v.backend,v.cleanup_claim_until`, s.now().Add(-s.projectHistoryKeep())).Scan(&id, &backend, &claim)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		store := s.privateBackend(backend)
		if store == nil {
			return ErrUnavailable
		}
		if err := store.Delete(ctx, projectObjectKey(id)); err != nil {
			return err
		}
		if _, err := s.Pool.Exec(ctx, `DELETE FROM project_storage_versions WHERE id=$1 AND cleanup_claim_until=$2`, id, claim); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) projectHistoryKeep() time.Duration {
	if s.ProjectHistoryKeep > 0 {
		return s.ProjectHistoryKeep
	}
	return 90 * 24 * time.Hour
}
