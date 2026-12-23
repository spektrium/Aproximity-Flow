// Package tfstate implements the Terraform/OpenTofu HTTP state backend.
package tfstate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"aproximity.dev/flow/internal/blobstore"
	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/identity"
)

const MaxBytes = 16 << 20
const blobTimeout = 2 * time.Minute

var (
	ErrInvalid      = errors.New("invalid state request")
	ErrConflict     = errors.New("state changed or has an incompatible serial or lineage")
	ErrQuota        = errors.New("state storage quota exceeded")
	ErrUnavailable  = errors.New("state storage unavailable")
	ErrUnauthorized = errors.New("invalid or expired state credential")
)

type Store struct {
	Pool                   *pgxpool.Pool
	Accounts               *identity.Service
	Local, Remote          blobstore.Backend
	Backend                string
	HistoryKeep            time.Duration
	Key                    []byte
	EncryptionKey          []byte
	PreviousEncryptionKeys [][]byte
}

type State struct {
	ID             uuid.UUID  `json:"id"`
	Name           string     `json:"name"`
	Created        time.Time  `json:"created_at"`
	Current        *uuid.UUID `json:"current_version,omitempty"`
	Serial         *int64     `json:"serial,omitempty"`
	Locked         bool       `json:"locked"`
	Archived       *time.Time `json:"archived_at,omitempty"`
	LockID         *string    `json:"lock_id,omitempty"`
	LockWho        string     `json:"lock_who,omitempty"`
	LockOperation  string     `json:"lock_operation,omitempty"`
	LockCreated    *time.Time `json:"lock_created,omitempty"`
	LockPipelineID *uuid.UUID `json:"lock_pipeline_id,omitempty"`
	LockJob        string     `json:"lock_job,omitempty"`
}

type Version struct {
	ID        uuid.UUID  `json:"id"`
	Actor     uuid.UUID  `json:"actor_id"`
	Attempt   *uuid.UUID `json:"attempt_id,omitempty"`
	Pipeline  *uuid.UUID `json:"pipeline_id,omitempty"`
	Lock      *uuid.UUID `json:"lock_id,omitempty"`
	Serial    int64      `json:"serial"`
	Lineage   string     `json:"lineage"`
	Bytes     int64      `json:"bytes"`
	SHA256    string     `json:"sha256"`
	Published time.Time  `json:"published_at"`
	backend   string
	keyID     string
}

type Credential struct {
	ID       uuid.UUID `json:"id"`
	Actor    uuid.UUID `json:"-"`
	State    uuid.UUID `json:"-"`
	Username string    `json:"username"`
	Password string    `json:"password"`
	Writable bool      `json:"writable"`
	Expires  time.Time `json:"expires_at"`
}

type Locked struct{ Payload json.RawMessage }

func (e *Locked) Error() string { return "state is locked" }

type rowQuery interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (s *Store) Enabled() bool { return len(s.Key) == 32 && s.storage(s.Backend) != nil }

func (s *Store) storage(backend string) blobstore.Backend {
	switch backend {
	case "local":
		return s.Local
	case "s3":
		return s.Remote
	default:
		return nil
	}
}

func (s *Store) project(ctx context.Context, actor, project uuid.UUID, permission string) error {
	p, err := s.Accounts.GetProject(ctx, actor, project)
	if err != nil {
		return err
	}
	if !p.Allows(permission) {
		return identity.ErrForbidden
	}
	return nil
}

func (s *Store) Create(ctx context.Context, actor, project uuid.UUID, name, request string) (State, error) {
	if !compiler.ValidManagedStateName(name) {
		return State{}, ErrInvalid
	}
	if err := s.project(ctx, actor, project, identity.PermStateManage); err != nil {
		return State{}, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return State{}, err
	}
	defer tx.Rollback(ctx)
	out := State{ID: uuid.New(), Name: name}
	err = tx.QueryRow(ctx, `INSERT INTO infrastructure_states (id, project_id, name) VALUES ($1,$2,$3)
		ON CONFLICT (project_id,name) DO NOTHING RETURNING created_at`, out.ID, project, name).Scan(&out.Created)
	if errors.Is(err, pgx.ErrNoRows) {
		return State{}, ErrConflict
	}
	if err != nil {
		return State{}, err
	}
	if err := audit(ctx, tx, actor, out.ID, "create", request); err != nil {
		return State{}, err
	}
	return out, tx.Commit(ctx)
}

func (s *Store) List(ctx context.Context, actor, project uuid.UUID) ([]State, error) {
	if err := s.project(ctx, actor, project, identity.PermStateRead); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT s.id, s.name, s.created_at, s.current_id, s.serial, s.lock_id, s.archived_at, s.lock_payload,
		j.pipeline_id, coalesce(j.name, '')
		FROM infrastructure_states s
		LEFT JOIN infrastructure_state_credentials c ON c.id = s.lock_credential_id
		LEFT JOIN job_attempts a ON a.id = c.attempt_id
		LEFT JOIN job_runs j ON j.id = a.job_id
		WHERE s.project_id=$1 ORDER BY s.name`, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []State{}
	for rows.Next() {
		var item State
		var payload []byte
		if err := rows.Scan(&item.ID, &item.Name, &item.Created, &item.Current, &item.Serial, &item.LockID, &item.Archived, &payload, &item.LockPipelineID, &item.LockJob); err != nil {
			return nil, err
		}
		item.Locked = item.LockID != nil
		applyLockContext(&item, payload)
		items = append(items, item)
	}
	return items, rows.Err()
}

func applyLockContext(item *State, payload []byte) {
	if len(payload) == 0 {
		return
	}
	var lock struct {
		Who       string    `json:"Who"`
		Operation string    `json:"Operation"`
		Created   time.Time `json:"Created"`
	}
	if json.Unmarshal(payload, &lock) != nil {
		return
	}
	if lock.Who != "" && len(lock.Who) <= 200 {
		item.LockWho = lock.Who
	}
	if lock.Operation != "" && len(lock.Operation) <= 80 {
		item.LockOperation = lock.Operation
	}
	if !lock.Created.IsZero() {
		created := lock.Created.UTC()
		item.LockCreated = &created
	}
}

func lookup(ctx context.Context, q rowQuery, project uuid.UUID, name string) (uuid.UUID, error) {
	var id uuid.UUID
	err := q.QueryRow(ctx, `SELECT id FROM infrastructure_states WHERE project_id=$1 AND name=$2`, project, name).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = identity.ErrNotFound
	}
	return id, err
}

const versionColumns = "id, actor_id, serial, lineage, bytes, sha256, published_at, backend, key_id, attempt_id, pipeline_id, lock_id"

func scanVersion(row pgx.Row) (Version, error) {
	var v Version
	err := row.Scan(&v.ID, &v.Actor, &v.Serial, &v.Lineage, &v.Bytes, &v.SHA256, &v.Published, &v.backend, &v.keyID, &v.Attempt, &v.Pipeline, &v.Lock)
	if errors.Is(err, pgx.ErrNoRows) {
		err = identity.ErrNotFound
	}
	return v, err
}

func (s *Store) History(ctx context.Context, actor, project uuid.UUID, name string) ([]Version, error) {
	if err := s.project(ctx, actor, project, identity.PermStateRead); err != nil {
		return nil, err
	}
	id, err := lookup(ctx, s.Pool, project, name)
	if err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT `+versionColumns+` FROM infrastructure_state_versions
		WHERE state_id=$1 AND published_at IS NOT NULL AND cleanup_claim_until IS NULL ORDER BY published_at DESC,id LIMIT 100`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	versions := []Version{}
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, err
		}
		versions = append(versions, v)
	}
	return versions, rows.Err()
}

func (s *Store) Issue(ctx context.Context, actor, project uuid.UUID, name string, writable bool, ttl time.Duration, request string) (Credential, error) {
	permission := identity.PermStateRead
	if writable {
		permission = identity.PermStateWrite
	}
	if ttl < time.Minute || ttl > 24*time.Hour {
		return Credential{}, ErrInvalid
	}
	if err := s.project(ctx, actor, project, permission); err != nil {
		return Credential{}, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Credential{}, err
	}
	defer tx.Rollback(ctx)
	id, err := lookup(ctx, tx, project, name)
	if err != nil {
		return Credential{}, err
	}
	token, err := identity.RandomToken(32)
	if err != nil {
		return Credential{}, err
	}
	out := Credential{ID: uuid.New(), State: id, Actor: actor, Username: "flow-state", Password: token, Writable: writable}
	err = tx.QueryRow(ctx, `INSERT INTO infrastructure_state_credentials (id,state_id,actor_id,token_hash,writable,expires_at)
		SELECT $1,id,$3,$4,$5,now()+make_interval(secs => $6) FROM infrastructure_states WHERE id=$2
		AND archived_at IS NULL RETURNING expires_at`,
		out.ID, id, actor, identity.TokenHash(token), writable, ttl.Seconds()).Scan(&out.Expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return Credential{}, ErrConflict
	}
	if err != nil {
		return Credential{}, err
	}
	if err := audit(ctx, tx, actor, id, "credential.issue", request); err != nil {
		return Credential{}, err
	}
	return out, tx.Commit(ctx)
}

func (s *Store) Authenticate(ctx context.Context, project uuid.UUID, name, token string, write bool) (Credential, error) {
	if len(token) != 43 || !compiler.ValidManagedStateName(name) {
		return Credential{}, ErrUnauthorized
	}
	c, err := authenticate(ctx, s.Pool, project, name, identity.TokenHash(token))
	if err != nil {
		return Credential{}, err
	}
	if write && !c.Writable {
		return Credential{}, identity.ErrForbidden
	}
	return c, nil
}

const liveCredential = `SELECT c.id,c.state_id,c.actor_id,c.writable,
	coalesce(m.role,''),coalesce(pm.role,''),coalesce(pm.permissions, ARRAY[]::text[])
	FROM infrastructure_state_credentials c
	JOIN infrastructure_states s ON s.id=c.state_id
	JOIN projects p ON p.id=s.project_id JOIN users u ON u.id=c.actor_id
	LEFT JOIN memberships m ON m.organization_id=p.organization_id AND m.user_id=c.actor_id
	LEFT JOIN effective_project_memberships pm ON pm.project_id=p.id AND pm.user_id=c.actor_id
	WHERE u.status='active' AND s.archived_at IS NULL AND c.revoked_at IS NULL AND c.expires_at>clock_timestamp()
	  AND (c.attempt_id IS NULL OR EXISTS (SELECT 1 FROM infrastructure_state_live_attempts a
	      WHERE a.id=c.attempt_id AND a.project_id=s.project_id))`

func scanCredential(row pgx.Row, permission string) (Credential, error) {
	var c Credential
	var orgRole, projectRole string
	var permissions []string
	err := row.Scan(&c.ID, &c.State, &c.Actor, &c.Writable, &orgRole, &projectRole, &permissions)
	if errors.Is(err, pgx.ErrNoRows) {
		return Credential{}, ErrUnauthorized
	}
	if err != nil {
		return Credential{}, err
	}
	role := identity.ProjectRole(orgRole, projectRole)
	if !identity.ActorAllows(role, permissions, permission) {
		return Credential{}, ErrUnauthorized
	}
	c.Writable = c.Writable && identity.ActorAllows(role, permissions, identity.PermStateWrite)
	return c, nil
}

func authenticate(ctx context.Context, q rowQuery, project uuid.UUID, name, hash string) (Credential, error) {
	return scanCredential(q.QueryRow(ctx, liveCredential+` AND s.project_id=$1 AND s.name=$2 AND c.token_hash=$3`,
		project, name, hash), identity.PermStateRead)
}

func revalidate(ctx context.Context, q rowQuery, credential Credential, permission string) (Credential, error) {
	return scanCredential(q.QueryRow(ctx, liveCredential+` AND c.id=$1 AND c.state_id=$2 AND c.actor_id=$3`,
		credential.ID, credential.State, credential.Actor), permission)
}

func liveWriter(ctx context.Context, tx pgx.Tx, c Credential) error {
	var attempt *uuid.UUID
	err := tx.QueryRow(ctx, `SELECT attempt_id FROM infrastructure_state_credentials WHERE id=$1 AND state_id=$2`,
		c.ID, c.State).Scan(&attempt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrUnauthorized
	}
	if err != nil {
		return err
	}
	if attempt != nil {
		// Match the queue's runner, pipeline, then attempt lock order.
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT r.id FROM runners r JOIN leases l ON l.runner_id=r.id
			WHERE l.attempt_id=$1 FOR SHARE OF r`, *attempt).Scan(&id); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT p.id FROM pipeline_runs p JOIN job_runs j ON j.pipeline_id=p.id
			JOIN job_attempts a ON a.job_id=j.id WHERE a.id=$1 FOR SHARE OF p`, *attempt).Scan(&id); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT a.id FROM job_attempts a JOIN job_runs j ON j.id=a.job_id
			JOIN leases l ON l.attempt_id=a.id WHERE a.id=$1 FOR SHARE OF a,j,l`, *attempt).Scan(&id); err != nil {
			return err
		}
	}
	fresh, err := revalidate(ctx, tx, c, identity.PermStateWrite)
	if err != nil {
		return err
	}
	if !fresh.Writable {
		return ErrUnauthorized
	}
	return nil
}

func audit(ctx context.Context, tx pgx.Tx, actor, state uuid.UUID, action, request string) error {
	_, err := tx.Exec(ctx, `INSERT INTO audit_events (id,actor_id,action,target,result,request_id,created_at)
		VALUES ($1,$2,$3,$4,'ok',$5,now())`, uuid.New(), actor, "state."+action, state.String(), request)
	return err
}

func (s *Store) Read(ctx context.Context, c Credential, request string) ([]byte, error) {
	v, err := scanVersion(s.Pool.QueryRow(ctx, `SELECT `+versionColumns+` FROM infrastructure_state_versions
		WHERE id=(SELECT current_id FROM infrastructure_states WHERE id=$1) AND state_id=$1`, c.State))
	if err != nil {
		return nil, err
	}
	data, err := s.open(ctx, c.State, v)
	if err != nil {
		return nil, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err := revalidate(ctx, tx, c, identity.PermStateRead); err != nil {
		return nil, err
	}
	if err := audit(ctx, tx, c.Actor, c.State, "read", request); err != nil {
		return nil, err
	}
	return data, tx.Commit(ctx)
}

func objectIdentity(state, version uuid.UUID) []byte {
	return []byte("flow/state/v1/" + state.String() + "/" + version.String())
}

func objectKey(version uuid.UUID) string { return "state-" + version.String() }

func (s *Store) open(ctx context.Context, state uuid.UUID, v Version) ([]byte, error) {
	b := s.storage(v.backend)
	if b == nil || v.Bytes > MaxBytes {
		return nil, ErrUnavailable
	}
	aead, err := s.stateAEAD(v.keyID)
	if err != nil {
		return nil, err
	}
	readCtx, cancel := context.WithTimeout(ctx, blobTimeout)
	defer cancel()
	file, err := b.Open(readCtx, objectKey(v.ID))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	envelope, err := io.ReadAll(blobstore.Limit(readCtx, file, v.Bytes+int64(aead.Overhead())))
	if err != nil {
		return nil, err
	}
	raw, err := aead.Open(envelope[:0], nil, envelope, objectIdentity(state, v.ID))
	if err != nil || int64(len(raw)) != v.Bytes || checksum(raw) != v.SHA256 {
		return nil, ErrUnavailable
	}
	return raw, nil
}

func checksum(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func parse(raw []byte) (string, int64, error) {
	var header struct {
		Version int    `json:"version"`
		Lineage string `json:"lineage"`
		Serial  *int64 `json:"serial"`
	}
	if len(raw) > MaxBytes {
		return "", 0, blobstore.ErrTooLarge
	}
	if err := json.Unmarshal(raw, &header); err != nil || header.Version != 4 ||
		len(header.Lineage) == 0 || len(header.Lineage) > 128 || header.Serial == nil || *header.Serial < 0 {
		return "", 0, ErrInvalid
	}
	return header.Lineage, *header.Serial, nil
}

type current struct {
	version  *uuid.UUID
	lineage  *string
	serial   *int64
	lockID   *string
	owner    *uuid.UUID
	payload  json.RawMessage
	archived *time.Time
}

func lockRow(ctx context.Context, tx pgx.Tx, state uuid.UUID) (current, error) {
	var out current
	err := tx.QueryRow(ctx, `SELECT current_id,lineage,serial,lock_id,lock_credential_id,lock_payload,archived_at
		FROM infrastructure_states WHERE id=$1 FOR UPDATE`, state).Scan(
		&out.version, &out.lineage, &out.serial, &out.lockID, &out.owner, &out.payload, &out.archived)
	return out, err
}

func (c current) checkLock(credential uuid.UUID, id string) error {
	if c.lockID != nil && *c.lockID == id && *c.owner == credential {
		return nil
	}
	if c.lockID != nil {
		return &Locked{Payload: c.payload}
	}
	return ErrConflict
}

// Update stages a new state version. The writer is validated again after the upload.
func (s *Store) Update(ctx context.Context, c Credential, id string, raw []byte, request string) error {
	return s.publish(ctx, c, id, raw, nil, request)
}

func (s *Store) publish(ctx context.Context, c Credential, id string, raw []byte, restoreFrom *restorePoint, request string) error {
	lineage, serial, err := parse(raw)
	if err != nil {
		return err
	}
	v := Version{ID: uuid.New(), Actor: c.Actor, Lineage: lineage, Serial: serial, Bytes: int64(len(raw)),
		SHA256: checksum(raw), backend: s.Backend, keyID: stateKeyID(s.currentEncryptionKey())}
	if err := s.reserve(ctx, c, id, v, restoreFrom); err != nil {
		if errors.Is(err, errSameVersion) {
			return nil
		}
		return err
	}
	aead, err := s.stateAEAD(v.keyID)
	if err != nil {
		return err
	}
	encrypted := aead.Seal(nil, nil, raw, objectIdentity(c.State, v.ID))
	backend := s.storage(v.backend)
	if backend == nil {
		return ErrUnavailable
	}
	uploadCtx, cancel := context.WithTimeout(ctx, blobTimeout)
	n, sum, err := backend.Put(uploadCtx, objectKey(v.ID), bytes.NewReader(encrypted))
	cancel()
	if err != nil {
		return err
	}
	if n != int64(len(encrypted)) || sum != checksum(encrypted) {
		return ErrUnavailable
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var reserved uuid.UUID
	err = tx.QueryRow(ctx, `SELECT id FROM infrastructure_state_versions
		WHERE id=$1 AND published_at IS NULL AND created_at>clock_timestamp()-interval '10 minutes'
		    AND cleanup_claim_until IS NULL FOR UPDATE`, v.ID).Scan(&reserved)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	cur, err := lockRow(ctx, tx, c.State)
	if err != nil {
		return err
	}
	if err := s.canPublish(ctx, tx, c, id, cur, v, restoreFrom); err != nil {
		if errors.Is(err, errSameVersion) {
			return nil
		}
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE infrastructure_state_versions SET published_at=clock_timestamp() WHERE id=$1`, v.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE infrastructure_states SET current_id=$2,lineage=$3,serial=$4 WHERE id=$1`,
		c.State, v.ID, v.Lineage, v.Serial); err != nil {
		return err
	}
	action := "update"
	if restoreFrom != nil {
		action = "restore"
	}
	if err := audit(ctx, tx, c.Actor, c.State, action, request); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

var errSameVersion = errors.New("identical state version")

func (s *Store) canPublish(ctx context.Context, tx pgx.Tx, c Credential, id string, cur current, v Version, restoreFrom *restorePoint) error {
	if cur.archived != nil {
		return ErrConflict
	}
	if restoreFrom == nil {
		if err := liveWriter(ctx, tx, c); err != nil {
			return err
		}
		if err := cur.checkLock(c.ID, id); err != nil {
			return err
		}
	} else if cur.lockID != nil {
		return &Locked{Payload: cur.payload}
	} else if !restoreFrom.matches(cur) {
		return ErrConflict
	}
	if cur.lineage != nil && (*cur.lineage != v.Lineage || v.Serial < *cur.serial) {
		return ErrConflict
	}
	if cur.serial != nil && *cur.serial == v.Serial {
		var sum string
		if cur.version == nil {
			return ErrConflict
		}
		if err := tx.QueryRow(ctx, `SELECT sha256 FROM infrastructure_state_versions WHERE id=$1`, *cur.version).Scan(&sum); err != nil {
			return err
		}
		if sum == v.SHA256 {
			return errSameVersion
		}
		return ErrConflict
	}
	return nil
}

func (s *Store) reserve(ctx context.Context, c Credential, id string, v Version, restoreFrom *restorePoint) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var project uuid.UUID
	err = tx.QueryRow(ctx, `SELECT p.id FROM projects p JOIN infrastructure_states s ON s.project_id=p.id
		WHERE s.id=$1 FOR UPDATE OF p`, c.State).Scan(&project)
	if err != nil {
		return err
	}
	cur, err := lockRow(ctx, tx, c.State)
	if err != nil {
		return err
	}
	if err := s.canPublish(ctx, tx, c, id, cur, v, restoreFrom); err != nil {
		return err
	}
	var used int64
	if err := tx.QueryRow(ctx, `SELECT coalesce(sum(v.bytes),0) FROM infrastructure_state_versions v
		JOIN infrastructure_states s ON s.id=v.state_id WHERE s.project_id=$1`, project).Scan(&used); err != nil {
		return err
	}
	if v.Bytes+used > 1<<30 {
		return ErrQuota
	}
	_, err = tx.Exec(ctx, `INSERT INTO infrastructure_state_versions
			(id,state_id,actor_id,serial,lineage,bytes,sha256,backend,key_id,attempt_id,pipeline_id,lock_id)
		SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9,c.attempt_id,j.pipeline_id,NULLIF($11,'')::uuid
		FROM (VALUES ($10::uuid)) binding(credential_id)
		LEFT JOIN infrastructure_state_credentials c ON c.id=binding.credential_id
		LEFT JOIN job_attempts a ON a.id=c.attempt_id
		LEFT JOIN job_runs j ON j.id=a.job_id`,
		v.ID, c.State, v.Actor, v.Serial, v.Lineage, v.Bytes, v.SHA256, v.backend, v.keyID, c.ID, id)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type restorePoint struct {
	version *uuid.UUID
	serial  int64
}

func (p restorePoint) matches(cur current) bool {
	if cur.serial == nil || *cur.serial != p.serial {
		return false
	}
	if cur.version == nil || p.version == nil {
		return cur.version == nil && p.version == nil
	}
	return *cur.version == *p.version
}

func (s *Store) Restore(ctx context.Context, actor, project uuid.UUID, name string, version uuid.UUID, request string) error {
	if err := s.project(ctx, actor, project, identity.PermStateManage); err != nil {
		return err
	}
	state, err := lookup(ctx, s.Pool, project, name)
	if err != nil {
		return err
	}
	var expected restorePoint
	err = s.Pool.QueryRow(ctx, `SELECT current_id,serial FROM infrastructure_states
		WHERE id=$1 AND serial IS NOT NULL`, state).Scan(&expected.version, &expected.serial)
	if errors.Is(err, pgx.ErrNoRows) || expected.serial == math.MaxInt64 {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	v, err := scanVersion(s.Pool.QueryRow(ctx, `SELECT `+versionColumns+` FROM infrastructure_state_versions
		WHERE id=$1 AND state_id=$2 AND published_at IS NOT NULL AND cleanup_claim_until IS NULL`, version, state))
	if err != nil {
		return err
	}
	raw, err := s.open(ctx, state, v)
	if err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	fields["serial"], _ = json.Marshal(expected.serial + 1)
	raw, err = json.Marshal(fields)
	if err != nil {
		return err
	}
	return s.publish(ctx, Credential{State: state, Actor: actor}, "", raw, &expected, request)
}
