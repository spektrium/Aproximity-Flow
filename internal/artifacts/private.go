package artifacts

import (
	"bytes"
	"context"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/blobstore"
	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/planreport"
	"aproximity.dev/flow/internal/runnerauth"
)

const (
	MaxPrivateBytes     = 16 << 20
	privateProjectQuota = 256 << 20
	privateClass        = "private-job-data-v1"
	privateTimeout      = 2 * time.Minute
)

type privateObject struct {
	File
	run, snapshot uuid.UUID
	name, keyID   string
	protected     bool
	report        *planreport.Report
}

type privateAttempt struct {
	project, run, snapshot, job uuid.UUID
	name                        string
	compiled                    []byte
	protected, trusted          bool
}

func (s *Store) privateAttempt(ctx context.Context, tx pgx.Tx, token string, attempt uuid.UUID, epoch int64) (privateAttempt, error) {
	var out privateAttempt
	runner, err := runnerauth.Lock(ctx, tx, identity.TokenHash(token), s.now)
	if errors.Is(err, runnerauth.ErrUnauthorized) {
		return out, ErrNotFound
	}
	if err != nil {
		return out, err
	}
	var run uuid.UUID
	err = tx.QueryRow(ctx, `SELECT p.id FROM pipeline_runs p JOIN job_runs j ON j.pipeline_id=p.id
		JOIN job_attempts a ON a.job_id=j.id JOIN leases l ON l.attempt_id=a.id
		WHERE a.id=$1 AND l.runner_id=$2 FOR SHARE OF p`, attempt, runner).Scan(&run)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, ErrNotFound
	}
	if err != nil {
		return out, err
	}
	err = tx.QueryRow(ctx, `SELECT p.project_id,p.id,p.snapshot_id,j.id,j.name,ps.compiled,
		(j.protected OR r.protected),(j.protected AND p.protected AND r.protected AND p.trigger_source<>'pull_request'
		 AND p.git_ref NOT LIKE 'refs/pull/%')
		FROM job_attempts a JOIN leases l ON l.attempt_id=a.id
		JOIN runners r ON r.id=l.runner_id JOIN job_runs j ON j.id=a.job_id
		JOIN pipeline_runs p ON p.id=j.pipeline_id JOIN pipeline_snapshots ps ON ps.id=p.snapshot_id
		WHERE a.id=$1 AND p.id=$2 AND l.runner_id=$3 AND l.fencing_epoch=$4 AND a.fencing_epoch=$4
		    AND a.status IN ('leased','running') AND l.released_at IS NULL AND l.expires_at>$5
		    AND r.archived_at IS NULL AND r.status IN ('online','paused') AND r.module_abi>=3
		    AND NOT j.cancel_requested AND NOT p.cancel_requested
		FOR SHARE OF a,j,l`, attempt, run, runner, epoch, s.now()).Scan(
		&out.project, &out.run, &out.snapshot, &out.job, &out.name, &out.compiled, &out.protected, &out.trusted)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return out, err
}

func (a privateAttempt) publication(name, path string) (bool, bool) {
	var snap compiler.Snapshot
	if json.Unmarshal(a.compiled, &snap) != nil || (a.protected && !a.trusted) {
		return false, false
	}
	for _, job := range snap.Jobs {
		if job.Name == a.name {
			return slices.ContainsFunc(job.DataPublish, func(out compiler.PrivatePublication) bool { return out.Name == name && out.Path == path }), job.PlanProducer
		}
	}
	return false, false
}

func (s *Store) privateBackend(name string) blobstore.Backend {
	switch name {
	case "local":
		if s.Root != nil {
			return s.Root.Blobs()
		}
	case "s3":
		if s.Remote != nil {
			return s.Remote
		}
	}
	return nil
}

func privateAAD(item privateObject) []byte {
	return []byte(privateClass + "/" + item.ProjectID.String() + "/" + item.run.String() + "/" + item.snapshot.String() + "/" +
		item.JobID.String() + "/" + item.AttemptID.String() + "/" + item.ID.String() + "/" + item.name)
}

func privateKey(id uuid.UUID) string { return "private-" + id.String() }

func (s *Store) privateCipher(keyID string) (cipher.AEAD, error) {
	for _, key := range append([][]byte{s.PrivateKey}, s.PreviousPrivateKeys...) {
		if len(key) == 32 && blobstore.ClassKeyID(privateClass, key) == keyID {
			return blobstore.ClassCipher(privateClass, key)
		}
	}
	return nil, ErrUnavailable
}

func auditPrivate(ctx context.Context, tx pgx.Tx, action string, object, attempt uuid.UUID) error {
	_, err := tx.Exec(ctx, `INSERT INTO audit_events (id,actor_id,action,target,result,request_id,created_at)
		VALUES ($1,NULL,$2,$3,'ok',$4,clock_timestamp())`, uuid.New(), "private_data."+action, object.String(), attempt.String())
	return err
}

func (s *Store) PutPrivate(ctx context.Context, token string, attempt uuid.UUID, epoch int64, path, name, sum string, body io.Reader, report *planreport.Report) (File, error) {
	if s.Root == nil || len(s.PrivateKey) != 32 {
		return File{}, ErrUnavailable
	}
	if !declaredPath(path) || len(name) > 63 || len(sum) != 64 {
		return File{}, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, privateTimeout)
	defer cancel()
	// Authenticate before accepting a request body or allocating its plaintext buffer.
	preflight, err := s.Pool.Begin(ctx)
	if err != nil {
		return File{}, err
	}
	source, err := s.privateAttempt(ctx, preflight, token, attempt, epoch)
	_ = preflight.Rollback(ctx)
	if err != nil {
		return File{}, err
	}
	allowed, requiresReport := source.publication(name, path)
	if !allowed {
		return File{}, ErrNotFound
	}
	if requiresReport != (report != nil) || (report != nil && !report.Valid(sum)) {
		return File{}, ErrInvalid
	}
	raw, err := io.ReadAll(blobstore.Limit(ctx, body, MaxPrivateBytes))
	if errors.Is(err, blobstore.ErrTooLarge) {
		return File{}, ErrTooLarge
	}
	if err != nil {
		return File{}, err
	}
	digest := sha256.Sum256(raw)
	if len(raw) == 0 || hex.EncodeToString(digest[:]) != sum {
		return File{}, ErrInvalid
	}
	item := privateObject{File: File{ID: uuid.New(), ProjectID: source.project, JobID: source.job, AttemptID: attempt,
		Path: path, Bytes: int64(len(raw)), SHA256: sum, Backend: s.backend(), ExpiresAt: s.now().Add(s.privateKeep())},
		run: source.run, snapshot: source.snapshot, name: name, keyID: blobstore.ClassKeyID(privateClass, s.PrivateKey), protected: source.trusted, report: report}
	existing, err := s.reservePrivate(ctx, token, epoch, item)
	if err != nil || existing.ID != uuid.Nil {
		return existing, err
	}
	backend := s.privateBackend(item.Backend)
	if backend == nil {
		return File{}, ErrUnavailable
	}
	aead, err := s.privateCipher(item.keyID)
	if err != nil {
		return File{}, err
	}
	ciphertext := aead.Seal(nil, nil, raw, privateAAD(item))
	n, storedSum, err := backend.Put(ctx, privateKey(item.ID), bytes.NewReader(ciphertext))
	if err != nil {
		return File{}, err
	}
	expected := sha256.Sum256(ciphertext)
	if n != int64(len(ciphertext)) || storedSum != hex.EncodeToString(expected[:]) {
		return File{}, ErrUnavailable
	}
	return s.publishPrivate(ctx, token, epoch, item)
}

func (s *Store) reservePrivate(ctx context.Context, token string, epoch int64, item privateObject) (File, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return File{}, err
	}
	defer tx.Rollback(ctx)
	source, err := s.privateAttempt(ctx, tx, token, item.AttemptID, epoch)
	if err != nil {
		return File{}, err
	}
	if allowed, _ := source.publication(item.name, item.Path); !allowed || source.project != item.ProjectID || source.job != item.JobID {
		return File{}, ErrNotFound
	}
	var project uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM projects WHERE id=$1 FOR NO KEY UPDATE`, item.ProjectID).Scan(&project); err != nil {
		return File{}, err
	}
	found, err := existingPrivate(ctx, tx, item)
	if err == nil {
		return found, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return File{}, err
	}
	var used int64
	if err := tx.QueryRow(ctx, `SELECT coalesce(sum(bytes),0) FROM private_job_objects WHERE project_id=$1`, project).Scan(&used); err != nil {
		return File{}, err
	}
	if item.Bytes+used > privateProjectQuota {
		return File{}, ErrTooLarge
	}
	_, err = tx.Exec(ctx, `INSERT INTO private_job_objects
		(id,project_id,pipeline_id,snapshot_id,producer_job_id,producer_attempt_id,name,path,sha256,bytes,backend,key_id,protected,expires_at,plan_report)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		item.ID, item.ProjectID, item.run, item.snapshot, item.JobID, item.AttemptID, item.name, item.Path, item.SHA256, item.Bytes,
		item.Backend, item.keyID, item.protected, item.ExpiresAt, item.report)
	if err != nil {
		return File{}, err
	}
	return File{}, tx.Commit(ctx)
}

func existingPrivate(ctx context.Context, tx pgx.Tx, item privateObject) (File, error) {
	var out File
	err := tx.QueryRow(ctx, `SELECT id,project_id,producer_job_id,producer_attempt_id,path,bytes,sha256,expires_at,backend
		FROM private_job_objects WHERE producer_attempt_id=$1 AND name=$2 AND published_at IS NOT NULL`,
		item.AttemptID, item.name).Scan(&out.ID, &out.ProjectID, &out.JobID, &out.AttemptID, &out.Path, &out.Bytes, &out.SHA256, &out.ExpiresAt, &out.Backend)
	if err != nil {
		return File{}, err
	}
	if out.SHA256 != item.SHA256 || out.Path != item.Path {
		return File{}, ErrConflict
	}
	return out, nil
}

func (s *Store) publishPrivate(ctx context.Context, token string, epoch int64, item privateObject) (File, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return File{}, err
	}
	defer tx.Rollback(ctx)
	source, err := s.privateAttempt(ctx, tx, token, item.AttemptID, epoch)
	if err != nil {
		return File{}, err
	}
	if allowed, _ := source.publication(item.name, item.Path); !allowed || source.trusted != item.protected {
		return File{}, ErrNotFound
	}
	var project uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM projects WHERE id=$1 FOR NO KEY UPDATE`, item.ProjectID).Scan(&project); err != nil {
		return File{}, err
	}
	existing, err := existingPrivate(ctx, tx, item)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return File{}, err
	}
	tag, err := tx.Exec(ctx, `UPDATE private_job_objects SET published_at=clock_timestamp()
		WHERE id=$1 AND published_at IS NULL AND cleanup_claim_until IS NULL
		  AND created_at>clock_timestamp()-interval '10 minutes'`, item.ID)
	if err != nil {
		return File{}, err
	}
	if tag.RowsAffected() != 1 {
		return File{}, ErrNotFound
	}
	if err := auditPrivate(ctx, tx, "publish", item.ID, item.AttemptID); err != nil {
		return File{}, err
	}
	return item.File, tx.Commit(ctx)
}

func (s *Store) getPrivate(ctx context.Context, token string, attempt uuid.UUID, epoch int64, id uuid.UUID, audit bool) (privateObject, error) {
	var item privateObject
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return item, err
	}
	defer tx.Rollback(ctx)
	consumer, err := s.privateAttempt(ctx, tx, token, attempt, epoch)
	if err != nil {
		return item, err
	}
	if consumer.protected && !consumer.trusted {
		return item, ErrNotFound
	}
	err = tx.QueryRow(ctx, `SELECT o.id,o.project_id,o.producer_job_id,o.producer_attempt_id,o.path,o.bytes,o.sha256,o.expires_at,
		o.backend,o.pipeline_id,o.snapshot_id,o.name,o.key_id,o.protected
		FROM private_job_bindings b JOIN private_job_objects o ON o.id=b.object_id
		JOIN job_attempts p ON p.id=o.producer_attempt_id
		WHERE b.consumer_attempt_id=$1 AND o.id=$2 AND o.project_id=$3 AND o.pipeline_id=$4 AND o.snapshot_id=$5
		    AND o.published_at IS NOT NULL AND o.cleanup_claim_until IS NULL AND p.status='succeeded' AND p.result='succeeded'
		    AND (NOT $6 OR o.protected)`, attempt, id, consumer.project, consumer.run, consumer.snapshot, consumer.protected).
		Scan(&item.ID, &item.ProjectID, &item.JobID, &item.AttemptID, &item.Path, &item.Bytes, &item.SHA256, &item.ExpiresAt,
			&item.Backend, &item.run, &item.snapshot, &item.name, &item.keyID, &item.protected)
	if errors.Is(err, pgx.ErrNoRows) {
		return item, ErrNotFound
	}
	if err != nil {
		return item, err
	}
	if audit {
		if err := auditPrivate(ctx, tx, "read", id, attempt); err != nil {
			return item, err
		}
	}
	return item, tx.Commit(ctx)
}

func (s *Store) OpenPrivate(ctx context.Context, token string, attempt uuid.UUID, epoch int64, id uuid.UUID) (File, io.ReadCloser, error) {
	ctx, cancel := context.WithTimeout(ctx, privateTimeout)
	defer cancel()
	item, err := s.getPrivate(ctx, token, attempt, epoch, id, false)
	if err != nil {
		return File{}, nil, err
	}
	backend := s.privateBackend(item.Backend)
	if backend == nil || item.Bytes > MaxPrivateBytes {
		return File{}, nil, ErrUnavailable
	}
	aead, err := s.privateCipher(item.keyID)
	if err != nil {
		return File{}, nil, err
	}
	body, err := backend.Open(ctx, privateKey(id))
	if err != nil {
		return File{}, nil, err
	}
	defer body.Close()
	ciphertext, err := io.ReadAll(blobstore.Limit(ctx, body, item.Bytes+int64(aead.Overhead())))
	if err != nil {
		return File{}, nil, err
	}
	raw, err := aead.Open(ciphertext[:0], nil, ciphertext, privateAAD(item))
	if err != nil || int64(len(raw)) != item.Bytes {
		return File{}, nil, ErrUnavailable
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != item.SHA256 {
		return File{}, nil, ErrUnavailable
	}
	if _, err := s.getPrivate(ctx, token, attempt, epoch, id, true); err != nil {
		return File{}, nil, err
	}
	return item.File, io.NopCloser(bytes.NewReader(raw)), nil
}

// SweepPrivate collects abandoned uploads and expired objects from settled runs.
// A run waiting for manual action keeps its producer data.
func (s *Store) SweepPrivate(ctx context.Context) error {
	for range 50 {
		var id uuid.UUID
		var backend string
		var claim time.Time
		err := s.Pool.QueryRow(ctx, `WITH candidate AS (
			SELECT o.id FROM private_job_objects o JOIN pipeline_runs p ON p.id=o.pipeline_id
			WHERE (o.cleanup_claim_until IS NULL OR o.cleanup_claim_until<clock_timestamp())
			AND ((o.published_at IS NULL AND o.created_at<clock_timestamp()-interval '1 hour')
			     OR (o.expires_at<clock_timestamp() AND p.finished_at IS NOT NULL
				     AND NOT EXISTS (SELECT 1 FROM private_job_bindings b JOIN leases l ON l.attempt_id=b.consumer_attempt_id
						WHERE b.object_id=o.id AND l.released_at IS NULL AND l.expires_at>clock_timestamp())))
			ORDER BY o.expires_at LIMIT 1 FOR SHARE OF p SKIP LOCKED FOR UPDATE OF o SKIP LOCKED)
			UPDATE private_job_objects o SET cleanup_claim_until=clock_timestamp()+interval '10 minutes'
			FROM candidate WHERE o.id=candidate.id RETURNING o.id,o.backend,o.cleanup_claim_until`).Scan(&id, &backend, &claim)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		b := s.privateBackend(backend)
		if b == nil {
			return ErrUnavailable
		}
		if err := b.Delete(ctx, privateKey(id)); err != nil {
			return err
		}
		if _, err := s.Pool.Exec(ctx, `DELETE FROM private_job_objects WHERE id=$1 AND cleanup_claim_until=$2`, id, claim); err != nil {
			return err
		}
	}
	return nil
}

type PrivateMetadata struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Attempt   uuid.UUID `json:"attempt_id"`
	Bytes     int64     `json:"bytes"`
	SHA256    string    `json:"sha256"`
	Published time.Time `json:"published_at"`
	Expires   time.Time `json:"expires_at"`
}

func (s *Store) ListPrivate(ctx context.Context, actor, job uuid.UUID) ([]PrivateMetadata, error) {
	var projectID uuid.UUID
	err := s.Pool.QueryRow(ctx, `SELECT p.project_id FROM pipeline_runs p JOIN job_runs j ON j.pipeline_id=p.id WHERE j.id=$1`, job).Scan(&projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return nil, err
	}
	if !identity.RoleAllows(project.Role, identity.PermPrivateDataInspect) {
		return nil, identity.ErrForbidden
	}
	rows, err := s.Pool.Query(ctx, `SELECT o.id,o.name,o.producer_attempt_id,o.bytes,o.sha256,o.published_at,o.expires_at
		FROM private_job_objects o JOIN job_attempts a ON a.id=o.producer_attempt_id WHERE o.project_id=$1 AND o.producer_job_id=$2
		AND o.published_at IS NOT NULL AND o.cleanup_claim_until IS NULL AND a.status='succeeded' AND a.result='succeeded'
		ORDER BY o.published_at DESC,o.id LIMIT 100`, projectID, job)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []PrivateMetadata{}
	for rows.Next() {
		var item PrivateMetadata
		if err := rows.Scan(&item.ID, &item.Name, &item.Attempt, &item.Bytes, &item.SHA256, &item.Published, &item.Expires); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) privateKeep() time.Duration {
	if s.PrivateKeep > 0 {
		return s.PrivateKeep
	}
	return 14 * 24 * time.Hour
}
