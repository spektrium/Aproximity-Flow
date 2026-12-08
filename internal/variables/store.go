package variables

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"aproximity.dev/flow/internal/identity"
)

const maxVariables = 50

var namePattern = regexp.MustCompile(`^[A-Z_][A-Z0-9_]{0,63}$`)

// Store keeps project variables and seals secrets before storing them.
type Store struct {
	Pool               *pgxpool.Pool
	Accounts           *identity.Service
	Key                []byte
	Now                func() time.Time
	AdditionalLogMasks func(context.Context, uuid.UUID) ([]string, error)
}

// Variable is a public variable. A protected value is omitted.
type Variable struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	HasValue    bool      `json:"has_value"`
	Value       string    `json:"value,omitempty"`
	Protected   bool      `json:"protected"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Create stores a plain value or a sealed secret.
func (s *Store) Create(ctx context.Context, actor, projectID uuid.UUID, name, value string, protected bool, requestID string) (Variable, error) {
	return s.create(ctx, actor, projectID, name, value, "", protected, requestID)
}

func (s *Store) create(ctx context.Context, actor, projectID uuid.UUID, name, value, description string, protected bool, requestID string) (Variable, error) {
	if err := s.checkWrite(ctx, actor, projectID); err != nil {
		return Variable{}, err
	}
	if !nameOK(name) || !descriptionOK(description) {
		return Variable{}, ErrInvalid
	}
	stored, sealed, kid, err := s.encodeValue(value, protected)
	if err != nil {
		return Variable{}, err
	}
	item := Variable{ID: uuid.New(), Name: name, Description: description, HasValue: true, Protected: protected, UpdatedAt: s.now()}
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
		_, err := tx.Exec(ctx, `
			INSERT INTO variables (id, project_id, name, value, ciphertext, key_id, protected, created_by, created_at, updated_at, description)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9, $10)`,
			item.ID, projectID, name, stored, sealed, kid, protected, actor, item.UpdatedAt, description)
		if err != nil {
			return writeError(err)
		}
		return audit(ctx, tx, actor, projectID, item.ID, "variables.create", requestID, item.UpdatedAt)
	})
	return item, err
}

// List returns variables in the caller's project. Protected values are absent.
func (s *Store) List(ctx context.Context, actor, projectID uuid.UUID) ([]Variable, error) {
	if _, err := s.Accounts.GetProject(ctx, actor, projectID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, name, description, CASE WHEN protected THEN '' ELSE value END,
			(ciphertext IS NOT NULL OR value <> ''), protected, updated_at
		FROM variables WHERE project_id = $1 ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Variable{}
	for rows.Next() {
		var item Variable
		if err := scanVariable(rows, &item); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// UpdateMetadata edits the name and description without reading or rewriting the stored value.
func (s *Store) UpdateMetadata(ctx context.Context, actor, projectID, id uuid.UUID, name, description *string, requestID string) (Variable, error) {
	if err := s.checkWrite(ctx, actor, projectID); err != nil {
		return Variable{}, err
	}
	if (name == nil && description == nil) || (name != nil && !nameOK(*name)) || (description != nil && !descriptionOK(*description)) {
		return Variable{}, ErrInvalid
	}
	var item Variable
	err := s.tx(ctx, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `
			UPDATE variables SET name = COALESCE($3, name), description = COALESCE($4, description), updated_at = $5
			WHERE project_id = $1 AND id = $2
			RETURNING id, name, description, CASE WHEN protected THEN '' ELSE value END,
				(ciphertext IS NOT NULL OR value <> ''), protected, updated_at`, projectID, id, name, description, s.now())
		if err := scanVariable(row, &item); err != nil {
			return writeError(err)
		}
		return audit(ctx, tx, actor, projectID, id, "variables.update", requestID, item.UpdatedAt)
	})
	return item, err
}

// ReplaceValue changes only the value, retaining the protection of the record.
func (s *Store) ReplaceValue(ctx context.Context, actor, projectID, id uuid.UUID, value, requestID string) (Variable, error) {
	if err := s.checkWrite(ctx, actor, projectID); err != nil {
		return Variable{}, err
	}
	var item Variable
	err := s.tx(ctx, func(tx pgx.Tx) error {
		protected, err := lockValueForChange(ctx, tx, projectID, id)
		if err != nil {
			return err
		}
		stored, sealed, kid, err := s.encodeValue(value, protected)
		if err != nil {
			return err
		}
		row := tx.QueryRow(ctx, `
			UPDATE variables SET value = $3, ciphertext = $4, key_id = $5, updated_at = $6
			WHERE project_id = $1 AND id = $2
			RETURNING id, name, description, CASE WHEN protected THEN '' ELSE value END,
				(ciphertext IS NOT NULL OR value <> ''), protected, updated_at`, projectID, id, stored, sealed, kid, s.now())
		if err := scanVariable(row, &item); err != nil {
			return writeError(err)
		}
		return audit(ctx, tx, actor, projectID, id, "variables.replace_value", requestID, item.UpdatedAt)
	})
	return item, err
}

func scanVariable(row pgx.Row, item *Variable) error {
	return row.Scan(&item.ID, &item.Name, &item.Description, &item.Value, &item.HasValue, &item.Protected, &item.UpdatedAt)
}

func writeError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var dbErr *pgconn.PgError
	if errors.As(err, &dbErr) && dbErr.ConstraintName == "variables_name_unique" {
		return ErrConflict
	}
	return err
}

// Delete removes one variable inside the project.
func (s *Store) Delete(ctx context.Context, actor, projectID, id uuid.UUID, requestID string) error {
	if err := s.checkWrite(ctx, actor, projectID); err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := lockValueForChange(ctx, tx, projectID, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM variables WHERE id = $1 AND project_id = $2`, id, projectID); err != nil {
			return err
		}
		return audit(ctx, tx, actor, projectID, id, "variables.delete", requestID, s.now())
	})
}

// Keep the last issued value available to the log redactor while protected
// attempts can append logs. A grant loads values with a shared lock after its
// attempt is committed, so it cannot load the prior value during a mutation.
func lockValueForChange(ctx context.Context, tx pgx.Tx, projectID, id uuid.UUID) (bool, error) {
	var protected bool
	if err := tx.QueryRow(ctx, `SELECT protected FROM variables WHERE project_id = $1 AND id = $2 FOR UPDATE`, projectID, id).Scan(&protected); err != nil {
		return false, writeError(err)
	}
	if !protected {
		return false, nil
	}
	var active bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM job_attempts a
			JOIN job_runs j ON j.id = a.job_id
			JOIN pipeline_runs r ON r.id = j.pipeline_id
			WHERE r.project_id = $1 AND j.protected AND a.status IN ('leased', 'running')
		)`, projectID).Scan(&active)
	if err != nil {
		return false, err
	}
	if active {
		return false, ErrSecretInUse
	}
	return true, nil
}

func (s *Store) checkWrite(ctx context.Context, actor, projectID uuid.UUID) error {
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !identity.CanWriteProject(project.Role, project.Role) {
		return identity.ErrForbidden
	}
	return nil
}

func audit(ctx context.Context, tx pgx.Tx, actor, projectID, id uuid.UUID, action, requestID string, at time.Time) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO audit_events (id, actor_id, action, target, result, request_id, created_at)
		VALUES ($1, $2, $3, $4, 'ok', $5, $6)`, uuid.New(), actor, action, projectID.String()+"/"+id.String(), requestID, at)
	return err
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
	if s.AdditionalLogMasks != nil {
		masks, err := s.AdditionalLogMasks(ctx, attemptID)
		if err != nil {
			return nil, err
		}
		secrets = append(secrets, masks...)
	}
	if len(secrets) == 0 {
		return payload, nil
	}
	sort.Slice(secrets, func(i, j int) bool { return len(secrets[i]) > len(secrets[j]) })
	pairs := make([]string, 0, len(secrets)*2)
	for _, secret := range secrets {
		if secret != "" {
			pairs = append(pairs, secret, "***")
		}
	}
	return []byte(strings.NewReplacer(pairs...).Replace(string(payload))), nil
}

func (s *Store) environment(ctx context.Context, projectID uuid.UUID, protected bool) (map[string]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT name, value, ciphertext, protected FROM variables WHERE project_id = $1 ORDER BY name FOR SHARE`, projectID)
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

func nameOK(name string) bool {
	return namePattern.MatchString(name) && !strings.HasPrefix(name, "AFLOW_")
}

func descriptionOK(description string) bool {
	return len(description) <= 1024 && !strings.ContainsRune(description, 0) && utf8.ValidString(description)
}

func (s *Store) encodeValue(value string, protected bool) (string, []byte, string, error) {
	if len(value) < 1 || len(value) > 4096 || strings.ContainsRune(value, 0) || !utf8.ValidString(value) {
		return "", nil, "", ErrInvalid
	}
	if !protected {
		return value, nil, "", nil
	}
	if len(value) < 8 || strings.ContainsAny(value, "\r\n") {
		return "", nil, "", ErrInvalid
	}
	if len(s.Key) != 32 {
		return "", nil, "", ErrUnavailable
	}
	sealed, err := seal(s.Key, []byte(value))
	return "", sealed, keyID(s.Key), err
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
