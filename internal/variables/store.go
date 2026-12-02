package variables

import (
	"context"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"aproximity.dev/flow/internal/identity"
)

const maxVariables = 50

var namePattern = regexp.MustCompile(`^[A-Z_][A-Z0-9_]{0,63}$`)

// Store keeps project variables. Protected values are sealed and never returned.
type Store struct {
	Pool     *pgxpool.Pool
	Accounts *identity.Service
	Key      []byte
	Now      func() time.Time
}

// Variable is a public variable. A protected value is omitted.
type Variable struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Value     string    `json:"value,omitempty"`
	Protected bool      `json:"protected"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Create stores a plain value or a sealed secret.
func (s *Store) Create(ctx context.Context, actor, projectID uuid.UUID, name, value string, protected bool, requestID string) (Variable, error) {
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return Variable{}, err
	}
	if !identity.CanWriteProject(project.Role, project.Role) {
		return Variable{}, identity.ErrForbidden
	}
	if !namePattern.MatchString(name) || strings.HasPrefix(name, "AFLOW_") || !valueOK(value, protected) {
		return Variable{}, ErrInvalid
	}
	var sealed []byte
	stored := value
	kid := ""
	if protected {
		if len(s.Key) != 32 {
			return Variable{}, ErrUnavailable
		}
		sealed, err = seal(s.Key, []byte(value))
		if err != nil {
			return Variable{}, err
		}
		stored = ""
		kid = keyID(s.Key)
	}
	item := Variable{ID: uuid.New(), Name: name, Protected: protected, UpdatedAt: s.now()}
	if !protected {
		item.Value = value
	}
	err = s.tx(ctx, func(tx pgx.Tx) error {
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM variables WHERE project_id = $1`, projectID).Scan(&count); err != nil {
			return err
		}
		if count >= maxVariables {
			return ErrInvalid
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO variables (id, project_id, name, value, ciphertext, key_id, protected, created_by, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)`,
			item.ID, projectID, name, stored, sealed, kid, protected, actor, item.UpdatedAt); err != nil {
			if strings.Contains(err.Error(), "unique") {
				return ErrConflict
			}
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO audit_events (id, actor_id, action, target, result, request_id, created_at)
			VALUES ($1, $2, 'variables.create', $3, 'ok', $4, $5)`,
			uuid.New(), actor, projectID.String()+"/"+name, requestID, item.UpdatedAt)
		return err
	})
	return item, err
}

// List returns variables in the caller's project. Protected values are absent.
func (s *Store) List(ctx context.Context, actor, projectID uuid.UUID) ([]Variable, error) {
	if _, err := s.Accounts.GetProject(ctx, actor, projectID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, name, value, protected, updated_at
		FROM variables WHERE project_id = $1 ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Variable{}
	for rows.Next() {
		var item Variable
		if err := rows.Scan(&item.ID, &item.Name, &item.Value, &item.Protected, &item.UpdatedAt); err != nil {
			return nil, err
		}
		if item.Protected {
			item.Value = ""
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// Delete removes one variable inside the project.
func (s *Store) Delete(ctx context.Context, actor, projectID, id uuid.UUID, requestID string) error {
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !identity.CanWriteProject(project.Role, project.Role) {
		return identity.ErrForbidden
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM variables WHERE id = $1 AND project_id = $2`, id, projectID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrNotFound
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO audit_events (id, actor_id, action, target, result, request_id, created_at)
			VALUES ($1, $2, 'variables.delete', $3, 'ok', $4, $5)`,
			uuid.New(), actor, projectID.String()+"/"+id.String(), requestID, s.now())
		return err
	})
}

// ForJob returns the environment for one job. Protected secrets are included only for a protected job.
func (s *Store) ForJob(ctx context.Context, jobID uuid.UUID) (map[string]string, error) {
	var projectID uuid.UUID
	var protected bool
	err := s.Pool.QueryRow(ctx, `
		SELECT pr.project_id, j.protected
		FROM job_runs j JOIN pipeline_runs pr ON pr.id = j.pipeline_id
		WHERE j.id = $1`, jobID).Scan(&projectID, &protected)
	if err != nil {
		return nil, err
	}
	return s.environment(ctx, projectID, protected)
}

// Redact removes protected values of the attempt's project from a log chunk.
func (s *Store) Redact(ctx context.Context, attemptID uuid.UUID, payload []byte) ([]byte, error) {
	var projectID uuid.UUID
	err := s.Pool.QueryRow(ctx, `
		SELECT pr.project_id
		FROM job_attempts a
		JOIN job_runs j ON j.id = a.job_id
		JOIN pipeline_runs pr ON pr.id = j.pipeline_id
		WHERE a.id = $1`, attemptID).Scan(&projectID)
	if err != nil {
		return payload, nil
	}
	secrets, err := s.secrets(ctx, projectID)
	if err != nil {
		return nil, err
	}
	text := string(payload)
	for _, secret := range secrets {
		text = strings.ReplaceAll(text, secret, "***")
	}
	return []byte(text), nil
}

func (s *Store) environment(ctx context.Context, projectID uuid.UUID, protected bool) (map[string]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT name, value, ciphertext, protected FROM variables WHERE project_id = $1 ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	env := map[string]string{}
	for rows.Next() {
		var name, value string
		var blob []byte
		var secret bool
		if err := rows.Scan(&name, &value, &blob, &secret); err != nil {
			return nil, err
		}
		if secret {
			if !protected {
				continue
			}
			plain, err := open(s.Key, blob)
			if err != nil {
				return nil, err
			}
			value = string(plain)
		}
		env[name] = value
	}
	return env, rows.Err()
}

func (s *Store) secrets(ctx context.Context, projectID uuid.UUID) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT ciphertext FROM variables WHERE project_id = $1 AND protected`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var secrets []string
	for rows.Next() {
		var blob []byte
		if err := rows.Scan(&blob); err != nil {
			return nil, err
		}
		plain, err := open(s.Key, blob)
		if err != nil {
			return nil, err
		}
		if len(plain) > 0 {
			secrets = append(secrets, string(plain))
		}
	}
	return secrets, rows.Err()
}

func valueOK(value string, protected bool) bool {
	if strings.ContainsAny(value, "\x00\r\n") || !utf8.ValidString(value) {
		return false
	}
	if protected {
		return len(value) >= 8 && len(value) <= 4096
	}
	return len(value) >= 1 && len(value) <= 4096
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
