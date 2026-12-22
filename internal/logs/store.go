package logs

import (
	"context"
	"errors"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/runnerauth"
)

// Store is the durable log spool.
type Store struct {
	Pool     *pgxpool.Pool
	Accounts *identity.Service
	Now      func() time.Time
	// Redact removes protected values before a chunk is stored or shown.
	Redact func(ctx context.Context, attemptID uuid.UUID, payload []byte) ([]byte, error)
	// RedactStored re-masks a chunk that was already redacted at ingest.
	// When unset, Read uses Redact.
	RedactStored func(ctx context.Context, attemptID uuid.UUID, payload []byte) ([]byte, error)
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Chunk is one acknowledged piece of an attempt log.
type Chunk struct {
	Sequence   int64     `json:"sequence"`
	Offset     int64     `json:"offset"`
	Text       string    `json:"text"`
	ReceivedAt time.Time `json:"received_at"`
}

// Gap is a missing sequence range, exclusive of the stored neighbours.
type Gap struct {
	After  int64 `json:"after"`
	Before int64 `json:"before"`
}

// Page is a slice of the spool plus any holes inside it.
type Page struct {
	Chunks []Chunk `json:"chunks"`
	Gaps   []Gap   `json:"gaps"`
	Next   int64   `json:"next"`
}

// Job is the attempt list a log viewer needs.
type Job struct {
	ProjectID  uuid.UUID `json:"project_id"`
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	Status     string    `json:"status"`
	PipelineID uuid.UUID `json:"pipeline_id"`
	Attempts   []Attempt `json:"attempts"`
}

// Attempt is one execution of a job.
type Attempt struct {
	ID     uuid.UUID `json:"id"`
	Number int       `json:"number"`
	Status string    `json:"status"`
	Result string    `json:"result,omitempty"`
}

// Append stores a chunk. The same sequence and bytes are acknowledged again. A different payload conflicts.
func (s *Store) Append(ctx context.Context, token string, attemptID uuid.UUID, epoch, sequence int64, payload []byte) (int64, error) {
	if sequence < 1 || len(payload) == 0 || len(payload) > MaxChunk {
		return 0, ErrInvalid
	}
	if s.Redact != nil {
		var err error
		payload, err = s.Redact(ctx, attemptID, payload)
		if err != nil {
			return 0, err
		}
		if len(payload) == 0 || len(payload) > MaxChunk {
			return 0, ErrInvalid
		}
	}
	var acked int64
	err := s.tx(ctx, func(tx pgx.Tx) error {
		runnerID, err := runnerauth.Lock(ctx, tx, identity.TokenHash(token), s.now)
		if errors.Is(err, runnerauth.ErrUnauthorized) {
			return ErrUnauthenticated
		}
		if err != nil {
			return err
		}
		var storedEpoch int64
		var status string
		var expires time.Time
		err = tx.QueryRow(ctx, `
			SELECT l.fencing_epoch, a.status, l.expires_at
			FROM job_attempts a
			JOIN leases l ON l.attempt_id = a.id
			WHERE a.id = $1 AND l.runner_id = $2
			FOR UPDATE OF a`, attemptID, runnerID).Scan(&storedEpoch, &status, &expires)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrUnauthenticated
		}
		if err != nil {
			return err
		}
		if storedEpoch != epoch || status == "lost" {
			return ErrStale
		}
		var existing []byte
		err = tx.QueryRow(ctx, `SELECT payload FROM log_chunks WHERE attempt_id = $1 AND sequence = $2`, attemptID, sequence).Scan(&existing)
		if err == nil {
			if string(existing) != string(payload) {
				return ErrConflict
			}
			acked, err = s.ack(ctx, tx, attemptID)
			return err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if (status != "leased" && status != "running") || !expires.After(s.now()) {
			return ErrStale
		}
		var used int64
		if err := tx.QueryRow(ctx, `SELECT coalesce(sum(octet_length(payload)), 0) FROM log_chunks WHERE attempt_id = $1`, attemptID).Scan(&used); err != nil {
			return err
		}
		if used+int64(len(payload)) > MaxSpool {
			return ErrInvalid
		}
		var offset int64
		if err := tx.QueryRow(ctx, `SELECT coalesce(sum(octet_length(payload)), 0) FROM log_chunks WHERE attempt_id = $1 AND sequence < $2`, attemptID, sequence).Scan(&offset); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO log_chunks (attempt_id, sequence, byte_offset, payload, created_at)
			VALUES ($1, $2, $3, $4, $5)`, attemptID, sequence, offset, payload, s.now()); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE log_chunks SET byte_offset = byte_offset + $3
			WHERE attempt_id = $1 AND sequence > $2`, attemptID, sequence, len(payload)); err != nil {
			return err
		}
		acked, err = s.ack(ctx, tx, attemptID)
		return err
	})
	return acked, err
}

// Read returns chunks after the given sequence for a visible attempt.
func (s *Store) Read(ctx context.Context, actor, attemptID uuid.UUID, after int64, limit int) (Page, error) {
	if err := s.visible(ctx, actor, attemptID); err != nil {
		return Page{}, err
	}
	if limit <= 0 || limit > PageSize {
		limit = PageSize
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT sequence, byte_offset, payload, created_at FROM log_chunks
		WHERE attempt_id = $1 AND sequence > $2
		ORDER BY sequence LIMIT $3`, attemptID, after, limit)
	if err != nil {
		return Page{}, err
	}
	type rawChunk struct {
		sequence, offset int64
		payload          []byte
		receivedAt       time.Time
	}
	chunks, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (rawChunk, error) {
		var chunk rawChunk
		err := row.Scan(&chunk.sequence, &chunk.offset, &chunk.payload, &chunk.receivedAt)
		return chunk, err
	})
	if err != nil {
		return Page{}, err
	}
	page := Page{Chunks: make([]Chunk, 0, len(chunks)), Gaps: []Gap{}}
	previous := after
	for _, chunk := range chunks {
		if chunk.sequence > previous+1 {
			page.Gaps = append(page.Gaps, Gap{After: previous, Before: chunk.sequence})
		}
		payload := chunk.payload
		redact := s.RedactStored
		if redact == nil {
			redact = s.Redact
		}
		if redact != nil {
			payload, err = redact(ctx, attemptID, payload)
			if err != nil {
				return Page{}, err
			}
		}
		page.Chunks = append(page.Chunks, Chunk{Sequence: chunk.sequence, Offset: chunk.offset, Text: string(sanitize(payload)), ReceivedAt: chunk.receivedAt.UTC()})
		previous = chunk.sequence
		page.Next = chunk.sequence
	}
	return page, nil
}

// Job returns one job and its attempts inside the caller's scope.
func (s *Store) Job(ctx context.Context, actor, jobID uuid.UUID) (Job, error) {
	var job Job

	err := s.Pool.QueryRow(ctx, `
		SELECT j.id, j.name, j.status, j.pipeline_id, pr.project_id
		FROM job_runs j JOIN pipeline_runs pr ON pr.id = j.pipeline_id
		WHERE j.id = $1`, jobID).Scan(&job.ID, &job.Name, &job.Status, &job.PipelineID, &job.ProjectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, ErrNotFound
	}
	if err != nil {
		return Job{}, err
	}
	project, err := s.Accounts.GetProject(ctx, actor, job.ProjectID)
	if err != nil {
		return Job{}, err
	}
	if !project.Allows(identity.PermLogsRead) {
		return Job{}, ErrNotFound
	}
	rows, err := s.Pool.Query(ctx, `SELECT id, number, status, result FROM job_attempts WHERE job_id = $1 ORDER BY number`, jobID)
	if err != nil {
		return Job{}, err
	}
	defer rows.Close()
	job.Attempts = []Attempt{}
	for rows.Next() {
		var attempt Attempt
		if err := rows.Scan(&attempt.ID, &attempt.Number, &attempt.Status, &attempt.Result); err != nil {
			return Job{}, err
		}
		job.Attempts = append(job.Attempts, attempt)
	}
	return job, rows.Err()
}

func (s *Store) visible(ctx context.Context, actor, attemptID uuid.UUID) error {
	var projectID uuid.UUID
	err := s.Pool.QueryRow(ctx, `
		SELECT pr.project_id FROM job_attempts a
		JOIN job_runs j ON j.id = a.job_id
		JOIN pipeline_runs pr ON pr.id = j.pipeline_id
		WHERE a.id = $1`, attemptID).Scan(&projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !project.Allows(identity.PermLogsRead) {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ack(ctx context.Context, tx pgx.Tx, attemptID uuid.UUID) (int64, error) {
	var first int64
	err := tx.QueryRow(ctx, `SELECT sequence FROM log_chunks WHERE attempt_id = $1 AND sequence = 1`, attemptID).Scan(&first)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var hole int64
	err = tx.QueryRow(ctx, `
		SELECT sequence FROM log_chunks c
		WHERE c.attempt_id = $1 AND c.sequence > 1
		AND NOT EXISTS (
			SELECT 1 FROM log_chunks p WHERE p.attempt_id = c.attempt_id AND p.sequence = c.sequence - 1
		)
		ORDER BY c.sequence LIMIT 1`, attemptID).Scan(&hole)
	if errors.Is(err, pgx.ErrNoRows) {
		var maxSeq int64
		err = tx.QueryRow(ctx, `SELECT coalesce(max(sequence), 0) FROM log_chunks WHERE attempt_id = $1`, attemptID).Scan(&maxSeq)
		return maxSeq, err
	}
	if err != nil {
		return 0, err
	}
	return hole - 1, nil
}

func (s *Store) tx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func sanitize(payload []byte) []byte {
	if utf8.Valid(payload) {
		return payload
	}
	return []byte(string([]rune(string(payload))))
}
