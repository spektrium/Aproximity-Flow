package tfstate

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/identity"
)

// AttemptEnvironment reissues the same credential during runner recovery. The
// server revalidates the live attempt, protected runner and project role.
func (s *Store) AttemptEnvironment(ctx context.Context, attempt uuid.UUID, name, publicURL string) (map[string]string, error) {
	endpoint, err := url.Parse(publicURL)
	if err != nil || endpoint.Scheme != "https" || endpoint.Host == "" || !s.Enabled() {
		return nil, ErrUnavailable
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var id, actor, project uuid.UUID
	var deadline time.Time
	err = tx.QueryRow(ctx, `SELECT s.id,a.created_by,a.project_id,attempt.created_at+interval '24 hours'
		FROM infrastructure_state_live_attempts a JOIN infrastructure_states s ON s.project_id=a.project_id
		JOIN pipeline_snapshots snap ON snap.id=a.snapshot_id
		JOIN job_attempts attempt ON attempt.id=a.id
		WHERE a.id=$1 AND s.name=$2 AND s.archived_at IS NULL
		AND attempt.created_at+interval '24 hours'>clock_timestamp() AND EXISTS (
			SELECT FROM jsonb_array_elements(snap.compiled->'jobs') job
			WHERE job->>'name'=a.job_name AND job->>'managed_state'=s.name)`, attempt, name).Scan(&id, &actor, &project, &deadline)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, identity.ErrForbidden
	}
	if err != nil {
		return nil, err
	}
	token := s.attemptToken(attempt)
	tag, err := tx.Exec(ctx, `INSERT INTO infrastructure_state_credentials (id,state_id,actor_id,token_hash,attempt_id,writable,expires_at)
		VALUES ($1,$2,$3,$4,$5,true,$6) ON CONFLICT (attempt_id) DO NOTHING`,
		uuid.New(), id, actor, identity.TokenHash(token), attempt, deadline)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 1 {
		if err := audit(ctx, tx, actor, id, "attempt.credential", attempt.String()); err != nil {
			return nil, err
		}
	}
	if _, err := authenticate(ctx, tx, project, name, identity.TokenHash(token)); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	address := endpoint.JoinPath("api", "v1", "projects", project.String(), "terraform", "state", name)
	lock := address.JoinPath("lock").String()
	return map[string]string{
		"TF_HTTP_ADDRESS": address.String(), "TF_HTTP_LOCK_ADDRESS": lock, "TF_HTTP_UNLOCK_ADDRESS": lock,
		"TF_HTTP_LOCK_METHOD": "POST", "TF_HTTP_UNLOCK_METHOD": "DELETE",
		"TF_HTTP_USERNAME": "flow-state", "TF_HTTP_PASSWORD": token,
	}, nil
}

func (s *Store) attemptToken(attempt uuid.UUID) string {
	h := hmac.New(sha256.New, s.Key)
	_, _ = h.Write([]byte("flow/state-attempt-token/v1"))
	_, _ = h.Write(attempt[:])
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}

// AttemptMasks uses the immutable snapshot even after the credential expires.
func (s *Store) AttemptMasks(ctx context.Context, attempt uuid.UUID) ([]string, error) {
	return s.AttemptMasksQuery(ctx, s.Pool, attempt)
}

func (s *Store) AttemptMasksQuery(ctx context.Context, q rowQuery, attempt uuid.UUID) ([]string, error) {
	if !s.Enabled() {
		return nil, nil
	}
	var configured bool
	err := q.QueryRow(ctx, `SELECT EXISTS (
		SELECT FROM job_attempts a JOIN job_runs j ON j.id=a.job_id
		JOIN pipeline_runs pr ON pr.id=j.pipeline_id JOIN pipeline_snapshots snap ON snap.id=pr.snapshot_id,
		jsonb_array_elements(snap.compiled->'jobs') job
		WHERE a.id=$1 AND job->>'name'=j.name AND job ? 'managed_state')`, attempt).Scan(&configured)
	if err != nil || !configured {
		return nil, err
	}
	return []string{s.attemptToken(attempt)}, nil
}
