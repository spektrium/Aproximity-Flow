package artifacts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"aproximity.dev/flow/internal/blobstore"
	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/runnerauth"
)

// Store keeps artifact and cache bytes inside one project.
type Store struct {
	PrivateKey          []byte
	PreviousPrivateKeys [][]byte
	Pool                *pgxpool.Pool
	Accounts            *identity.Service
	Root                fileRoot
	Now                 func() time.Time
	Keep                time.Duration
	MaxStream           int64
	MaxProject          int64
	// Remote stores new objects when Backend is s3. Existing local objects stay readable.
	Remote  *S3
	Backend string
}

type fileRoot interface {
	Blobs() *blobstore.Local
	Create(name string) (io.WriteCloser, error)
	Open(name string) (io.ReadCloser, error)
	Remove(name string) error
	Close() error
}

// File is one stored artifact. The checksum is sha256 of the bytes.
type File struct {
	ID        uuid.UUID `json:"id"`
	ProjectID uuid.UUID `json:"project_id"`
	JobID     uuid.UUID `json:"job_id"`
	AttemptID uuid.UUID `json:"attempt_id"`
	Path      string    `json:"path"`
	Bytes     int64     `json:"bytes"`
	SHA256    string    `json:"sha256"`
	ExpiresAt time.Time `json:"expires_at"`
	Backend   string    `json:"backend,omitempty"`
	ObjectKey string    `json:"-"`
}

// Cache is one project-scoped cache object.
type Cache struct {
	Name   string `json:"name"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Store) keep() time.Duration {
	if s.Keep > 0 {
		return s.Keep
	}
	return 14 * 24 * time.Hour
}

func (s *Store) maxStream() int64 {
	if s.MaxStream > 0 {
		return s.MaxStream
	}
	return MaxStream
}

func (s *Store) maxProject() int64 {
	if s.MaxProject > 0 {
		return s.MaxProject
	}
	return MaxProject
}

// Put stores a declared artifact for a live runner attempt.
func (s *Store) Put(ctx context.Context, token string, attemptID uuid.UUID, epoch int64, path, sum string, body []byte) (File, error) {
	if s.Root == nil || !declaredPath(path) || len(body) == 0 || len(body) > MaxFile || sha256.Sum256(body) != parseSHA(sum) {
		if s.Root == nil {
			return File{}, ErrUnavailable
		}
		return File{}, ErrInvalid
	}
	if strings.HasSuffix(strings.ToLower(path), ".zip") {
		if err := safeZip(body); err != nil {
			return File{}, err
		}
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return File{}, err
	}
	defer tx.Rollback(ctx)
	runnerID, err := runnerauth.Lock(ctx, tx, identity.TokenHash(token), s.now)
	if errors.Is(err, runnerauth.ErrUnauthorized) {
		return File{}, ErrNotFound
	}
	if err != nil {
		return File{}, err
	}
	var projectID, jobID uuid.UUID
	var name string
	var compiled []byte
	var status string
	var expires time.Time
	err = tx.QueryRow(ctx, `
		SELECT pr.project_id, j.id, j.name, a.status, s.compiled, l.expires_at
		FROM job_attempts a
		JOIN leases l ON l.attempt_id = a.id
		JOIN job_runs j ON j.id = a.job_id
		JOIN pipeline_runs pr ON pr.id = j.pipeline_id
		JOIN pipeline_snapshots s ON s.id = pr.snapshot_id
		WHERE a.id = $1 AND l.runner_id = $2 AND l.fencing_epoch = $3 FOR UPDATE OF a`,
		attemptID, runnerID, epoch).Scan(&projectID, &jobID, &name, &status, &compiled, &expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return File{}, ErrNotFound
	}
	if err != nil {
		return File{}, err
	}
	if status == "lost" || !expires.After(s.now()) || !declared(compiled, name, path) {
		return File{}, ErrInvalid
	}
	item, err := s.insert(ctx, tx, projectID, jobID, attemptID, path, sum, body)
	if err != nil {
		return File{}, err
	}
	return item, tx.Commit(ctx)
}

// PutStream stores a declared artifact without holding the bytes in memory.
// The database lock is not held while the body is copied, so cancel and a lost
// connection can still reject the object. The same attempt, path, and checksum
// returns the existing row and does not write another object.
func (s *Store) PutStream(ctx context.Context, token string, attemptID uuid.UUID, epoch int64, path, sum string, body io.Reader) (File, error) {
	if s.Root == nil || !declaredPath(path) || len(sum) != 64 {
		if s.Root == nil {
			return File{}, ErrUnavailable
		}
		return File{}, ErrInvalid
	}
	projectID, jobID, limit, cappedByStream, err := s.prepareStream(ctx, token, attemptID, epoch, path)
	if err != nil {
		return File{}, err
	}
	existing, err := s.sameArtifact(ctx, s.Pool, attemptID, path, sum)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return File{}, err
	}
	item := File{
		ID: uuid.New(), ProjectID: projectID, JobID: jobID, AttemptID: attemptID,
		Path: path, SHA256: sum, Backend: s.backend(),
	}
	item.ObjectKey = item.ID.String()
	var size int64
	var digest string
	if item.Backend == "s3" {
		size, digest, err = s.writeRemote(ctx, item.ObjectKey, body, limit, cappedByStream)
	} else {
		size, digest, err = s.writeLimited(ctx, item.ID.String(), body, limit, cappedByStream)
	}
	if err != nil {
		_ = s.removeObject(ctx, item)
		return File{}, err
	}
	if digest != sum {
		_ = s.removeObject(ctx, item)
		return File{}, ErrInvalid
	}
	if strings.HasSuffix(strings.ToLower(path), ".zip") {
		if err := s.rejectStoredZip(ctx, item); err != nil {
			_ = s.removeObject(ctx, item)
			return File{}, err
		}
	}
	item.Bytes = size
	stored, err := s.commitStream(ctx, token, attemptID, epoch, item)
	if err != nil || stored.ID != item.ID {
		_ = s.removeObject(ctx, item)
	}
	return stored, err
}

func (s *Store) prepareStream(ctx context.Context, token string, attemptID uuid.UUID, epoch int64, path string) (uuid.UUID, uuid.UUID, int64, bool, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, uuid.Nil, 0, false, err
	}
	defer tx.Rollback(ctx)
	projectID, jobID, err := s.streamAllowed(ctx, tx, token, attemptID, epoch, path)
	if err != nil {
		return uuid.Nil, uuid.Nil, 0, false, err
	}
	var used int64
	if err := tx.QueryRow(ctx, `SELECT coalesce(sum(bytes), 0) FROM artifacts WHERE project_id = $1 AND expires_at > $2`, projectID, s.now()).Scan(&used); err != nil {
		return uuid.Nil, uuid.Nil, 0, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, uuid.Nil, 0, false, err
	}
	remaining := s.maxProject() - used
	if remaining < 1 {
		return uuid.Nil, uuid.Nil, 0, false, ErrInvalid
	}
	limit := s.maxStream()
	cappedByStream := true
	if remaining < limit {
		limit = remaining
		cappedByStream = false
	}
	return projectID, jobID, limit, cappedByStream, nil
}

func (s *Store) commitStream(ctx context.Context, token string, attemptID uuid.UUID, epoch int64, item File) (File, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return File{}, err
	}
	defer tx.Rollback(ctx)
	if _, _, err := s.streamAllowed(ctx, tx, token, attemptID, epoch, item.Path); err != nil {
		return File{}, err
	}
	var used int64
	if err := tx.QueryRow(ctx, `SELECT coalesce(sum(bytes), 0) FROM artifacts WHERE project_id = $1 AND expires_at > $2`, item.ProjectID, s.now()).Scan(&used); err != nil {
		return File{}, err
	}
	if used+item.Bytes > s.maxProject() {
		return File{}, ErrInvalid
	}
	item.ExpiresAt = s.now().Add(s.keep())
	backend := item.Backend
	if backend == "" {
		backend = "local"
	}
	key := item.ObjectKey
	if key == "" {
		key = item.ID.String()
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO artifacts (id, project_id, job_id, attempt_id, path, bytes, sha256, created_at, expires_at, backend, object_key)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		item.ID, item.ProjectID, item.JobID, attemptID, item.Path, item.Bytes, item.SHA256, s.now(), item.ExpiresAt, backend, key)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			existing, lookupErr := s.sameArtifact(ctx, tx, attemptID, item.Path, item.SHA256)
			if lookupErr != nil {
				return File{}, lookupErr
			}
			if err := tx.Commit(ctx); err != nil {
				return File{}, err
			}
			return existing, nil
		}
		return File{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return File{}, err
	}
	return item, nil
}

func (s *Store) streamAllowed(ctx context.Context, tx pgx.Tx, token string, attemptID uuid.UUID, epoch int64, path string) (uuid.UUID, uuid.UUID, error) {
	runnerID, err := runnerauth.Lock(ctx, tx, identity.TokenHash(token), s.now)
	if errors.Is(err, runnerauth.ErrUnauthorized) {
		return uuid.Nil, uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	var projectID, jobID uuid.UUID
	var name, status string
	var compiled []byte
	var expires time.Time
	var canceled bool
	err = tx.QueryRow(ctx, `
		SELECT pr.project_id, j.id, j.name, a.status, s.compiled, l.expires_at,
		       j.cancel_requested OR pr.cancel_requested
		FROM job_attempts a
		JOIN leases l ON l.attempt_id = a.id
		JOIN job_runs j ON j.id = a.job_id
		JOIN pipeline_runs pr ON pr.id = j.pipeline_id
		JOIN pipeline_snapshots s ON s.id = pr.snapshot_id
		WHERE a.id = $1 AND l.runner_id = $2 AND l.fencing_epoch = $3
		FOR UPDATE OF a`,
		attemptID, runnerID, epoch).Scan(&projectID, &jobID, &name, &status, &compiled, &expires, &canceled)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	if status == "lost" || status == "canceled" || canceled || !expires.After(s.now()) || !declared(compiled, name, path) {
		return uuid.Nil, uuid.Nil, ErrInvalid
	}
	return projectID, jobID, nil
}

// OpenForRunner returns an artifact produced by the latest successful attempt of a needed job in this run.
func (s *Store) OpenForRunner(ctx context.Context, token string, attemptID uuid.UUID, epoch int64, fileID uuid.UUID) (File, io.ReadCloser, error) {
	if s.Root == nil && s.Remote == nil {
		return File{}, nil, ErrUnavailable
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return File{}, nil, err
	}
	defer tx.Rollback(ctx)
	runnerID, err := runnerauth.Lock(ctx, tx, identity.TokenHash(token), s.now)
	if errors.Is(err, runnerauth.ErrUnauthorized) {
		return File{}, nil, ErrNotFound
	}
	if err != nil {
		return File{}, nil, err
	}
	var projectID, pipelineID uuid.UUID
	var needs []byte
	var expires time.Time
	err = tx.QueryRow(ctx, `
		SELECT pr.project_id, pr.id, j.needs, l.expires_at
		FROM job_attempts a
		JOIN leases l ON l.attempt_id = a.id
		JOIN job_runs j ON j.id = a.job_id
		JOIN pipeline_runs pr ON pr.id = j.pipeline_id
		WHERE a.id = $1 AND l.runner_id = $2 AND l.fencing_epoch = $3 AND a.status <> 'lost'`,
		attemptID, runnerID, epoch).Scan(&projectID, &pipelineID, &needs, &expires)
	if errors.Is(err, pgx.ErrNoRows) || !expires.After(s.now()) {
		if err == nil || errors.Is(err, pgx.ErrNoRows) {
			return File{}, nil, ErrNotFound
		}
	}
	if err != nil {
		return File{}, nil, err
	}
	var item File
	var producer string
	err = tx.QueryRow(ctx, `
		SELECT a.id, a.project_id, a.job_id, a.attempt_id, a.path, a.bytes, a.sha256, a.expires_at, a.backend, a.object_key, j.name
		FROM artifacts a
		JOIN job_runs j ON j.id = a.job_id
		JOIN job_attempts att ON att.id = a.attempt_id
		JOIN pipeline_runs pr ON pr.id = j.pipeline_id
		WHERE a.id = $1 AND a.project_id = $2 AND pr.id = $3 AND a.expires_at > $4
		AND j.status = 'succeeded' AND att.status = 'succeeded' AND att.result = 'succeeded'
		AND att.number = (
			SELECT max(number) FROM job_attempts
			WHERE job_id = j.id AND status = 'succeeded' AND result = 'succeeded'
		)`, fileID, projectID, pipelineID, s.now()).Scan(
		&item.ID, &item.ProjectID, &item.JobID, &item.AttemptID, &item.Path, &item.Bytes, &item.SHA256, &item.ExpiresAt, &item.Backend, &item.ObjectKey, &producer)
	if errors.Is(err, pgx.ErrNoRows) {
		return File{}, nil, ErrNotFound
	}
	if err != nil {
		return File{}, nil, err
	}
	var names []string
	if json.Unmarshal(needs, &names) != nil || !containsName(names, producer) {
		return File{}, nil, ErrNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return File{}, nil, err
	}
	file, err := s.openObject(ctx, item)
	if err != nil {
		return File{}, nil, ErrNotFound
	}
	checked, err := verifyStored(file, item)
	if err != nil {
		return File{}, nil, err
	}
	return item, checked, nil
}

func verifyStored(file io.ReadCloser, item File) (io.ReadCloser, error) {
	seeker, ok := file.(io.ReadSeeker)
	if !ok {
		return &checkingReader{r: file, h: sha256.New(), want: item.SHA256, size: item.Bytes}, nil
	}
	sum := sha256.New()
	n, err := io.Copy(sum, seeker)
	if err != nil || n != item.Bytes || hex.EncodeToString(sum.Sum(nil)) != item.SHA256 {
		file.Close()
		return nil, ErrConflict
	}
	if _, err := seeker.Seek(0, io.SeekStart); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

func containsName(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// List returns unexpired artifacts in a visible project.
func (s *Store) List(ctx context.Context, actor, projectID uuid.UUID) ([]File, error) {
	if _, err := s.Accounts.GetProject(ctx, actor, projectID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, project_id, job_id, attempt_id, path, bytes, sha256, expires_at
		FROM artifacts WHERE project_id = $1 AND expires_at > $2 ORDER BY path`, projectID, s.now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []File{}
	for rows.Next() {
		var item File
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.JobID, &item.AttemptID, &item.Path, &item.Bytes, &item.SHA256, &item.ExpiresAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// Open returns a visible artifact and its bytes.
func (s *Store) Open(ctx context.Context, actor, id uuid.UUID) (File, io.ReadCloser, error) {
	item, err := s.lookup(ctx, id)
	if err != nil {
		return File{}, nil, err
	}
	if _, err := s.Accounts.GetProject(ctx, actor, item.ProjectID); err != nil {
		return File{}, nil, err
	}
	file, err := s.openObject(ctx, item)
	if err != nil {
		return File{}, nil, ErrNotFound
	}
	checked, err := verifyStored(file, item)
	if err != nil {
		return File{}, nil, err
	}
	return item, checked, nil
}

// Delete removes an artifact when the caller can write the project.
func (s *Store) Delete(ctx context.Context, actor, id uuid.UUID, requestID string) error {
	item, err := s.lookup(ctx, id)
	if err != nil {
		return err
	}
	project, err := s.Accounts.GetProject(ctx, actor, item.ProjectID)
	if err != nil {
		return err
	}
	if !identity.CanWriteProject(project.Role, project.Role) {
		return identity.ErrForbidden
	}
	tag, err := s.Pool.Exec(ctx, `DELETE FROM artifacts WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	_ = s.removeObject(ctx, item)
	_, _ = s.Pool.Exec(ctx, `
		INSERT INTO audit_events (id, actor_id, action, target, result, request_id, created_at)
		VALUES ($1, $2, 'artifacts.delete', $3, 'ok', $4, $5)`,
		uuid.New(), actor, item.ProjectID.String()+"/"+item.Path, requestID, s.now())
	return nil
}

// PutCache stores bytes that another project cannot read.
func (s *Store) PutCache(ctx context.Context, actor, projectID uuid.UUID, name, sum string, body []byte) error {
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !identity.CanWriteProject(project.Role, project.Role) {
		return identity.ErrForbidden
	}
	if s.Root == nil || !cacheName(name) || len(body) == 0 || len(body) > MaxFile || sha256.Sum256(body) != parseSHA(sum) {
		if s.Root == nil {
			return ErrUnavailable
		}
		return ErrInvalid
	}
	var id uuid.UUID
	err = s.Pool.QueryRow(ctx, `SELECT id FROM caches WHERE project_id = $1 AND name = $2`, projectID, name).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		id = uuid.New()
		_, err = s.Pool.Exec(ctx, `
			INSERT INTO caches (id, project_id, name, bytes, sha256, created_at)
			VALUES ($1, $2, $3, $4, $5, $6)`, id, projectID, name, len(body), sum, s.now())
	} else if err == nil {
		_, err = s.Pool.Exec(ctx, `UPDATE caches SET bytes = $2, sha256 = $3, created_at = $4 WHERE id = $1`, id, len(body), sum, s.now())
	}
	if err != nil {
		return err
	}
	return s.write(id.String(), body)
}

// OpenDir opens a directory that cannot escape its root.
func OpenDir(dir string) (fileRoot, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	blobs, err := blobstore.OpenLocal(dir)
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	return disk{root: root, blobs: blobs}, nil
}

type disk struct {
	root  *os.Root
	blobs *blobstore.Local
}

func (d disk) Blobs() *blobstore.Local { return d.blobs }

func (d disk) Create(name string) (io.WriteCloser, error) { return d.root.Create(name) }
func (d disk) Open(name string) (io.ReadCloser, error)    { return d.root.Open(name) }
func (d disk) Remove(name string) error                   { return d.root.Remove(name) }
func (d disk) Close() error                               { return errors.Join(d.root.Close(), d.blobs.Close()) }

// OpenCache returns a cache object from the caller's project.
func (s *Store) OpenCache(ctx context.Context, actor, projectID uuid.UUID, name string) (Cache, io.ReadCloser, error) {
	if _, err := s.Accounts.GetProject(ctx, actor, projectID); err != nil {
		return Cache{}, nil, err
	}
	var item Cache
	var id uuid.UUID
	err := s.Pool.QueryRow(ctx, `SELECT id, name, bytes, sha256 FROM caches WHERE project_id = $1 AND name = $2`, projectID, name).Scan(&id, &item.Name, &item.Bytes, &item.SHA256)
	if errors.Is(err, pgx.ErrNoRows) {
		return Cache{}, nil, ErrNotFound
	}
	if err != nil {
		return Cache{}, nil, err
	}
	if s.Root == nil {
		return Cache{}, nil, ErrUnavailable
	}
	file, err := s.Root.Open(id.String())
	if err != nil {
		return Cache{}, nil, ErrNotFound
	}
	return item, file, nil
}

// Sweep removes expired artifact rows and their files.
func (s *Store) Sweep(ctx context.Context) error {
	rows, err := s.Pool.Query(ctx, `DELETE FROM artifacts WHERE expires_at <= $1 RETURNING id, backend, object_key`, s.now())
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var item File
		if err := rows.Scan(&item.ID, &item.Backend, &item.ObjectKey); err != nil {
			return err
		}
		_ = s.removeObject(ctx, item)
	}
	return rows.Err()
}

func (s *Store) insert(ctx context.Context, tx pgx.Tx, projectID, jobID, attemptID uuid.UUID, path, sum string, body []byte) (File, error) {
	var used int64
	if err := tx.QueryRow(ctx, `SELECT coalesce(sum(bytes), 0) FROM artifacts WHERE project_id = $1 AND expires_at > $2`, projectID, s.now()).Scan(&used); err != nil {
		return File{}, err
	}
	if used+int64(len(body)) > s.maxProject() {
		return File{}, ErrInvalid
	}
	var existing File
	err := tx.QueryRow(ctx, `
		SELECT id, project_id, job_id, attempt_id, path, bytes, sha256, expires_at
		FROM artifacts WHERE attempt_id = $1 AND path = $2`, attemptID, path).Scan(
		&existing.ID, &existing.ProjectID, &existing.JobID, &existing.AttemptID, &existing.Path, &existing.Bytes, &existing.SHA256, &existing.ExpiresAt)
	if err == nil {
		if existing.SHA256 != sum {
			return File{}, ErrConflict
		}
		return existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return File{}, err
	}
	item := File{
		ID: uuid.New(), ProjectID: projectID, JobID: jobID, AttemptID: attemptID,
		Path: path, Bytes: int64(len(body)), SHA256: sum, ExpiresAt: s.now().Add(s.keep()),
	}
	if _, _, err := s.Root.Blobs().Put(ctx, item.ID.String(), bytes.NewReader(body)); err != nil {
		return File{}, err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO artifacts (id, project_id, job_id, attempt_id, path, bytes, sha256, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		item.ID, projectID, jobID, attemptID, path, item.Bytes, sum, s.now(), item.ExpiresAt)
	if err != nil {
		_ = s.Root.Remove(item.ID.String())
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return s.sameArtifact(ctx, tx, attemptID, path, sum)
		}
		return File{}, err
	}
	return item, nil
}

type rowQuery interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (s *Store) sameArtifact(ctx context.Context, q rowQuery, attemptID uuid.UUID, path, sum string) (File, error) {
	var existing File
	err := q.QueryRow(ctx, `
		SELECT id, project_id, job_id, attempt_id, path, bytes, sha256, expires_at
		FROM artifacts WHERE attempt_id = $1 AND path = $2`, attemptID, path).Scan(
		&existing.ID, &existing.ProjectID, &existing.JobID, &existing.AttemptID, &existing.Path, &existing.Bytes, &existing.SHA256, &existing.ExpiresAt)
	if err != nil {
		return File{}, err
	}
	if existing.SHA256 != sum {
		return File{}, ErrConflict
	}
	return existing, nil
}

func (s *Store) write(name string, body []byte) error {
	file, err := s.Root.Create(name)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.Write(body)
	return err
}

func (s *Store) writeLimited(ctx context.Context, name string, r io.Reader, limit int64, cappedByStream bool) (int64, string, error) {
	return putLimited(ctx, s.Root.Blobs(), name, r, limit, cappedByStream)
}

func putLimited(ctx context.Context, backend blobstore.Backend, key string, r io.Reader, limit int64, cappedByStream bool) (int64, string, error) {
	size, sum, err := backend.Put(ctx, key, blobstore.Limit(ctx, r, limit))
	if errors.Is(err, blobstore.ErrTooLarge) {
		if cappedByStream {
			return 0, "", ErrTooLarge
		}
		return 0, "", ErrInvalid
	}
	if err != nil {
		return 0, "", err
	}
	if size == 0 {
		return 0, "", ErrInvalid
	}
	return size, sum, nil
}

func (s *Store) rejectZip(ctx context.Context, name string) error {
	file, err := s.Root.Blobs().Open(ctx, name)
	if err != nil {
		return err
	}
	defer file.Close()
	body, err := io.ReadAll(io.LimitReader(file, MaxZipSize+1))
	if err != nil {
		return err
	}
	if int64(len(body)) > MaxZipSize {
		return ErrInvalid
	}
	return safeZip(body)
}

func (s *Store) backend() string {
	if s.Backend == "s3" && s.Remote != nil {
		return "s3"
	}
	return "local"
}

func (s *Store) writeRemote(ctx context.Context, key string, r io.Reader, limit int64, cappedByStream bool) (int64, string, error) {
	if s.Remote == nil {
		return 0, "", ErrUnavailable
	}
	return putLimited(ctx, s.Remote, key, r, limit, cappedByStream)
}

func (s *Store) openObject(ctx context.Context, item File) (io.ReadCloser, error) {
	if item.Backend == "s3" {
		if s.Remote == nil {
			return nil, ErrUnavailable
		}
		key := item.ObjectKey
		if key == "" {
			key = item.ID.String()
		}
		return s.Remote.Open(ctx, key)
	}
	if s.Root == nil {
		return nil, ErrUnavailable
	}
	return s.Root.Blobs().Open(ctx, item.ID.String())
}

func (s *Store) removeObject(ctx context.Context, item File) error {
	if item.Backend == "s3" {
		if s.Remote == nil {
			return ErrUnavailable
		}
		key := item.ObjectKey
		if key == "" {
			key = item.ID.String()
		}
		return s.Remote.Delete(ctx, key)
	}
	if s.Root == nil {
		return nil
	}
	return s.Root.Blobs().Delete(ctx, item.ID.String())
}

func (s *Store) rejectStoredZip(ctx context.Context, item File) error {
	if item.Backend != "s3" {
		return s.rejectZip(ctx, item.ID.String())
	}
	file, err := s.openObject(ctx, item)
	if err != nil {
		return err
	}
	defer file.Close()
	body, err := io.ReadAll(io.LimitReader(file, MaxZipSize+1))
	if err != nil {
		return err
	}
	if int64(len(body)) > MaxZipSize {
		return ErrInvalid
	}
	return safeZip(body)
}

type checkingReader struct {
	r    io.ReadCloser
	h    hashHash
	n    int64
	want string
	size int64
}

type hashHash interface {
	io.Writer
	Sum([]byte) []byte
}

func (c *checkingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 {
		_, _ = c.h.Write(p[:n])
		c.n += int64(n)
	}
	if err == io.EOF && (c.n != c.size || hex.EncodeToString(c.h.Sum(nil)) != c.want) {
		return n, ErrConflict
	}
	return n, err
}

func (c *checkingReader) Close() error { return c.r.Close() }

func (s *Store) lookup(ctx context.Context, id uuid.UUID) (File, error) {
	var item File
	err := s.Pool.QueryRow(ctx, `
		SELECT id, project_id, job_id, attempt_id, path, bytes, sha256, expires_at, backend, object_key
		FROM artifacts WHERE id = $1 AND expires_at > $2`, id, s.now()).Scan(
		&item.ID, &item.ProjectID, &item.JobID, &item.AttemptID, &item.Path, &item.Bytes, &item.SHA256, &item.ExpiresAt, &item.Backend, &item.ObjectKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return File{}, ErrNotFound
	}
	return item, err
}

func declared(compiled []byte, job, path string) bool {
	var snapshot compiler.Snapshot
	if json.Unmarshal(compiled, &snapshot) != nil {
		return false
	}
	for _, item := range snapshot.Jobs {
		if item.Name != job {
			continue
		}
		if compiler.PrivateArtifactPath(item, path) {
			return false
		}
		for _, declared := range item.Artifacts {
			if declared == path {
				return true
			}
		}
	}
	return false
}

func declaredPath(path string) bool {
	if path == "" || strings.Contains(path, "\\") || strings.Contains(path, "\x00") || strings.HasPrefix(path, "/") {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

func cacheName(name string) bool {
	if name == "" || len(name) > 64 {
		return false
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '.' && r != '_' {
			return false
		}
	}
	return name[0] >= 'a' && name[0] <= 'z'
}

func parseSHA(sum string) [32]byte {
	var out [32]byte
	raw, err := hex.DecodeString(sum)
	if err != nil || len(raw) != 32 {
		return [32]byte{}
	}
	copy(out[:], raw)
	return out
}
