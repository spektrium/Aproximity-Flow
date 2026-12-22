package variables

import (
	"bytes"
	"context"
	"errors"
	"regexp"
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

var namePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

// ExternalBinding locates one external secret without holding its value.
type ExternalBinding struct {
	ProviderID  uuid.UUID
	MappingID   uuid.UUID
	Environment string
	Path        string
	Key         string
}

// ExternalFailure is a safe provider error returned to API clients.
type ExternalFailure struct {
	Code    string
	Message string
}

func (e ExternalFailure) Error() string { return e.Code }

// ExternalResolver fetches external secret values at attempt issue time.
type ExternalResolver interface {
	ValidateBinding(ctx context.Context, projectID uuid.UUID, binding ExternalBinding) error
	ResolveBinding(ctx context.Context, projectID uuid.UUID, binding ExternalBinding) (string, error)
	CheckDelivery(ctx context.Context, attemptID uuid.UUID, name, value string) error
	RememberMasks(attemptID uuid.UUID, values []string)
	AttemptMasks(attemptID uuid.UUID) []string
	DeliveryMasks(ctx context.Context, attemptID uuid.UUID) ([]string, error)
}

// Store keeps project variables and seals secrets before storing them.
type Store struct {
	Pool               *pgxpool.Pool
	Accounts           *identity.Service
	Key                []byte
	Now                func() time.Time
	AdditionalLogMasks func(context.Context, uuid.UUID) ([]string, error)
	External           ExternalResolver
}

// Variable is a public variable. A protected value is omitted.
type Variable struct {
	ID                  uuid.UUID  `json:"id"`
	Name                string     `json:"name"`
	Description         string     `json:"description"`
	HasValue            bool       `json:"has_value"`
	Value               string     `json:"value,omitempty"`
	Protected           bool       `json:"protected"`
	Delivery            string     `json:"delivery"`
	Kind                string     `json:"kind"`
	Policy              *Policy    `json:"policy,omitempty"`
	UpdatedAt           time.Time  `json:"updated_at"`
	Source              string     `json:"source,omitempty"`
	ProviderID          *uuid.UUID `json:"provider_id,omitempty"`
	MappingID           *uuid.UUID `json:"mapping_id,omitempty"`
	ExternalEnvironment string     `json:"external_environment,omitempty"`
	ExternalPath        string     `json:"external_path,omitempty"`
	ExternalKey         string     `json:"external_key,omitempty"`
}

const variableColumns = `id, name, description, CASE WHEN is_secret THEN '' ELSE value END,
			(ciphertext IS NOT NULL OR value <> '' OR source_type = 'external'), is_secret, updated_at, protected_refs_only, protected_runners_only, allowed_environments, delivery, allowed_sources,
			source_type, provider_id, mapping_id, external_environment, external_path, external_key`

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Create stores a plain value or a sealed secret.
func (s *Store) Create(ctx context.Context, actor, projectID uuid.UUID, name, value string, protected bool, requestID string) (Variable, error) {
	return s.create(ctx, actor, projectID, name, value, "", protected, "env", nil, requestID)
}

func (s *Store) create(ctx context.Context, actor, projectID uuid.UUID, name, value, description string, protected bool, delivery string, requestedPolicy *Policy, requestID string) (Variable, error) {
	if err := s.checkWrite(ctx, actor, projectID, uuid.Nil, protected); err != nil {
		return Variable{}, err
	}
	if !nameOK(name) || !descriptionOK(description) || (!protected && requestedPolicy != nil) || (delivery != "env" && (delivery != "file" || !protected)) {
		return Variable{}, ErrInvalid
	}
	stored, sealed, kid, err := s.encodeValue(value, protected, delivery)
	if err != nil {
		return Variable{}, err
	}
	policy := defaultPolicy()
	if requestedPolicy != nil {
		policy = *requestedPolicy
		if policy.Environments == nil {
			policy.Environments = []uuid.UUID{}
		}
	}
	if policy.Sources == nil {
		policy.Sources = []string{}
	}
	item := Variable{ID: uuid.New(), Name: name, Description: description, HasValue: true, Protected: protected, UpdatedAt: s.now(), Kind: "variable", Delivery: delivery}
	if protected {
		item.Kind = "secret"
		item.Policy = &policy
	}
	if !protected {
		item.Value = value
	}
	err = s.tx(ctx, func(tx pgx.Tx) error {
		if err := validatePolicy(ctx, tx, projectID, policy); err != nil {
			return err
		}
		// Serialize the project quota check with concurrent creators.
		if _, err := tx.Exec(ctx, `SELECT id FROM projects WHERE id = $1 FOR NO KEY UPDATE`, projectID); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM variables WHERE project_id = $1`, projectID).Scan(&count); err != nil {
			return err
		}
		if count >= maxVariables {
			return ErrInvalid
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO variables (id, project_id, name, value, ciphertext, key_id, is_secret, created_by, created_at, updated_at, description,
				protected_refs_only, protected_runners_only, allowed_environments, delivery, allowed_sources, requires_typed, source_type)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9, $10, $11, $12, $13, $14, $15, $16, 'builtin')`,
			item.ID, projectID, name, stored, sealed, kid, protected, actor, item.UpdatedAt, description, policy.ProtectedRefsOnly, policy.ProtectedRunnersOnly, policy.Environments, delivery, policy.Sources, protected && strings.ContainsAny(value, "\r\n"))
		if err != nil {
			return writeError(err)
		}
		return audit(ctx, tx, actor, projectID, item.ID, "variables.create", requestID, item.UpdatedAt)
	})
	return item, err
}

// CreateExternal stores an alias that resolves from an external provider at attempt issue time.
func (s *Store) CreateExternal(ctx context.Context, actor, projectID uuid.UUID, name, description, delivery string, requestedPolicy *Policy, binding ExternalBinding, requestID string) (Variable, error) {
	if err := s.checkWrite(ctx, actor, projectID, uuid.Nil, true); err != nil {
		return Variable{}, err
	}
	if !nameOK(name) || !descriptionOK(description) || (delivery != "env" && delivery != "file") {
		return Variable{}, ErrInvalid
	}
	if s.External == nil {
		return Variable{}, ErrUnavailable
	}
	if err := s.External.ValidateBinding(ctx, projectID, binding); err != nil {
		return Variable{}, err
	}
	policy := defaultPolicy()
	if requestedPolicy != nil {
		policy = *requestedPolicy
		if policy.Environments == nil {
			policy.Environments = []uuid.UUID{}
		}
	}
	if policy.Sources == nil {
		policy.Sources = []string{}
	}
	item := Variable{ID: uuid.New(), Name: name, Description: description, HasValue: true, Protected: true, UpdatedAt: s.now(), Kind: "secret", Delivery: delivery, Policy: &policy, Source: "external", ProviderID: &binding.ProviderID, MappingID: &binding.MappingID, ExternalEnvironment: binding.Environment, ExternalPath: binding.Path, ExternalKey: binding.Key}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := validatePolicy(ctx, tx, projectID, policy); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT id FROM projects WHERE id = $1 FOR NO KEY UPDATE`, projectID); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM variables WHERE project_id = $1`, projectID).Scan(&count); err != nil {
			return err
		}
		if count >= maxVariables {
			return ErrInvalid
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO variables (id, project_id, name, value, ciphertext, key_id, is_secret, created_by, created_at, updated_at, description,
				protected_refs_only, protected_runners_only, allowed_environments, delivery, allowed_sources, requires_typed,
				source_type, provider_id, mapping_id, external_environment, external_path, external_key)
			VALUES ($1, $2, $3, '', NULL, '', true, $4, $5, $5, $6, $7, $8, $9, $10, $11, true, 'external', $12, $13, $14, $15, $16)`,
			item.ID, projectID, name, actor, item.UpdatedAt, description, policy.ProtectedRefsOnly, policy.ProtectedRunnersOnly, policy.Environments, delivery, policy.Sources,
			binding.ProviderID, binding.MappingID, binding.Environment, binding.Path, binding.Key)
		if err != nil {
			return writeError(err)
		}
		return audit(ctx, tx, actor, projectID, item.ID, "variables.create_external", requestID, item.UpdatedAt)
	})
	return item, err
}

// List returns variables in the caller's project. Protected values are absent.
func (s *Store) List(ctx context.Context, actor, projectID uuid.UUID) ([]Variable, error) {
	if _, err := s.Accounts.GetProject(ctx, actor, projectID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT `+variableColumns+`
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
	return s.update(ctx, actor, projectID, id, name, description, nil, requestID)
}

func (s *Store) update(ctx context.Context, actor, projectID, id uuid.UUID, name, description *string, patch *PolicyPatch, requestID string) (Variable, error) {
	if err := s.checkWrite(ctx, actor, projectID, id, false); err != nil {
		return Variable{}, err
	}
	if (name == nil && description == nil && patch == nil) || (name != nil && !nameOK(*name)) || (description != nil && !descriptionOK(*description)) {
		return Variable{}, ErrInvalid
	}
	var item Variable
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var refs, runners *bool
		var environments *[]uuid.UUID
		var sources *[]string
		if patch != nil {
			secret, err := lockValueForChange(ctx, tx, projectID, id)
			if err != nil {
				return err
			}
			if !secret {
				return ErrInvalid
			}
			refs, runners, environments, sources = patch.ProtectedRefsOnly, patch.ProtectedRunnersOnly, patch.Environments, patch.Sources
			if err := validatePolicy(ctx, tx, projectID, patch.apply(defaultPolicy())); err != nil {
				return err
			}
		}
		row := tx.QueryRow(ctx, `
			UPDATE variables SET name = COALESCE($3, name), description = COALESCE($4, description), updated_at = $5,
				protected_refs_only = COALESCE($6, protected_refs_only), protected_runners_only = COALESCE($7, protected_runners_only),
				allowed_environments = COALESCE($8, allowed_environments), allowed_sources = COALESCE($9, allowed_sources)
			WHERE project_id = $1 AND id = $2
			RETURNING `+variableColumns, projectID, id, name, description, s.now(), refs, runners, environments, sources)
		if err := scanVariable(row, &item); err != nil {
			return writeError(err)
		}
		return audit(ctx, tx, actor, projectID, id, "variables.update", requestID, item.UpdatedAt)
	})
	return item, err
}

// ReplaceValue changes only the value, retaining the protection of the record.
func (s *Store) ReplaceValue(ctx context.Context, actor, projectID, id uuid.UUID, value, requestID string) (Variable, error) {
	if err := s.checkWrite(ctx, actor, projectID, id, false); err != nil {
		return Variable{}, err
	}
	var item Variable
	err := s.tx(ctx, func(tx pgx.Tx) error {
		protected, err := lockValueForChange(ctx, tx, projectID, id)
		if err != nil {
			return err
		}
		var delivery, source string
		if err := tx.QueryRow(ctx, `SELECT delivery, source_type FROM variables WHERE project_id = $1 AND id = $2`, projectID, id).Scan(&delivery, &source); err != nil {
			return err
		}
		if source == "external" {
			return ErrInvalid
		}
		stored, sealed, kid, err := s.encodeValue(value, protected, delivery)
		if err != nil {
			return err
		}
		row := tx.QueryRow(ctx, `
			UPDATE variables SET value = $3, ciphertext = $4, key_id = $5, updated_at = $6, requires_typed = $7
			WHERE project_id = $1 AND id = $2
			RETURNING `+variableColumns, projectID, id, stored, sealed, kid, s.now(), protected && strings.ContainsAny(value, "\r\n"))
		if err := scanVariable(row, &item); err != nil {
			return writeError(err)
		}
		return audit(ctx, tx, actor, projectID, id, "variables.replace_value", requestID, item.UpdatedAt)
	})
	return item, err
}

func scanVariable(row pgx.Row, item *Variable) error {
	var policy Policy
	err := row.Scan(&item.ID, &item.Name, &item.Description, &item.Value, &item.HasValue, &item.Protected, &item.UpdatedAt,
		&policy.ProtectedRefsOnly, &policy.ProtectedRunnersOnly, &policy.Environments, &item.Delivery, &policy.Sources,
		&item.Source, &item.ProviderID, &item.MappingID, &item.ExternalEnvironment, &item.ExternalPath, &item.ExternalKey)
	item.Kind = "variable"
	if item.Protected {
		item.Kind = "secret"
		item.Policy = &policy
	}
	if item.Source == "" {
		item.Source = "builtin"
	}
	return err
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
	if err := s.checkWrite(ctx, actor, projectID, id, false); err != nil {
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

// Keep the last issued value available to the log redactor while active
// attempts can append logs. A grant loads values with a shared lock after its
// attempt is committed, so it cannot load the prior value during a mutation.
func lockValueForChange(ctx context.Context, tx pgx.Tx, projectID, id uuid.UUID) (bool, error) {
	var protected bool
	var policy Policy
	if err := tx.QueryRow(ctx, `
		SELECT is_secret, protected_refs_only, protected_runners_only, allowed_environments
		FROM variables WHERE project_id = $1 AND id = $2 FOR UPDATE`, projectID, id).
		Scan(&protected, &policy.ProtectedRefsOnly, &policy.ProtectedRunnersOnly, &policy.Environments); err != nil {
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
			JOIN leases l ON l.attempt_id = a.id AND l.released_at IS NULL
			JOIN runners runner ON runner.id = l.runner_id
			LEFT JOIN job_gates g ON g.job_id = j.id
			WHERE r.project_id = $1 AND a.status IN ('leased', 'running')
				AND (r.protected OR r.trust_reason = 'ref_not_protected')
				AND (NOT $2 OR r.protected) AND (NOT $3 OR runner.protected)
				AND (cardinality($4::uuid[]) = 0 OR g.environment_id = ANY($4::uuid[]))
		)`, projectID, policy.ProtectedRefsOnly, policy.ProtectedRunnersOnly, policy.Environments).Scan(&active)
	if err != nil {
		return false, err
	}
	if active {
		return false, ErrSecretInUse
	}
	return true, nil
}

func (s *Store) checkWrite(ctx context.Context, actor, projectID, id uuid.UUID, secret bool) error {
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if id != uuid.Nil && !secret {
		err = s.Pool.QueryRow(ctx, "SELECT is_secret FROM variables WHERE project_id=$1 AND id=$2", projectID, id).Scan(&secret)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
	}
	if secret {
		if !project.Allows(identity.PermSecretManage) {
			return identity.ErrForbidden
		}
		return nil
	}
	if !project.Allows(identity.PermVariableManage) {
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

// ForJob is the legacy environment interface. Production uses ForAttempt so policy
// resolution also checks the authenticated runner and admitted environment.
func (s *Store) ForJob(ctx context.Context, jobID uuid.UUID) (map[string]string, error) {
	var projectID uuid.UUID
	var access jobAccess
	err := s.Pool.QueryRow(ctx, `
		SELECT pr.project_id, j.protected, j.protected, pr.trust_reason, pr.trigger_source
		FROM job_runs j JOIN pipeline_runs pr ON pr.id = j.pipeline_id
		WHERE j.id = $1`, jobID).Scan(&projectID, &access.refProtected, &access.runnerProtected, &access.trustReason, &access.source)
	if err != nil {
		return nil, err
	}
	bundle, err := s.environment(ctx, projectID, access, false, s.now(), uuid.Nil)
	return bundle.Env, err
}

// ForAttempt resolves project variables for a live lease.
func (s *Store) ForAttempt(ctx context.Context, attemptID uuid.UUID, typed bool) (Resolved, error) {
	var projectID uuid.UUID
	var access jobAccess
	var createdAt time.Time
	err := s.Pool.QueryRow(ctx, `
		SELECT pr.project_id, pr.protected, r.protected, pr.trust_reason, pr.trigger_source, coalesce(e.id, '00000000-0000-0000-0000-000000000000'::uuid), a.created_at
		FROM job_attempts a
		JOIN leases l ON l.attempt_id = a.id AND l.released_at IS NULL
		JOIN runners r ON r.id = l.runner_id
		JOIN job_runs j ON j.id = a.job_id
		JOIN pipeline_runs pr ON pr.id = j.pipeline_id
		LEFT JOIN job_gates g ON g.job_id = j.id
		LEFT JOIN environments e ON e.id = g.environment_id AND e.project_id = pr.project_id AND e.archived_at IS NULL
		WHERE a.id = $1 AND a.status IN ('leased', 'running') AND l.expires_at > $2 AND r.status <> 'revoked'`,
		attemptID, s.now()).Scan(&projectID, &access.refProtected, &access.runnerProtected, &access.trustReason, &access.source, &access.environment, &createdAt)
	if err != nil {
		return Resolved{}, err
	}
	resolved, err := s.environment(ctx, projectID, access, typed, createdAt, attemptID)
	if err != nil {
		return Resolved{}, err
	}
	if err := s.recheckAttempt(ctx, attemptID); err != nil {
		return Resolved{}, err
	}
	return resolved, nil
}

func (s *Store) recheckAttempt(ctx context.Context, attemptID uuid.UUID) error {
	scope := scopeFrom(ctx)
	query := `
		SELECT true
		FROM job_attempts a
		JOIN leases l ON l.attempt_id = a.id AND l.released_at IS NULL
		JOIN runners r ON r.id = l.runner_id
		JOIN job_runs j ON j.id = a.job_id
		JOIN pipeline_runs pr ON pr.id = j.pipeline_id
		WHERE a.id = $1 AND a.status IN ('leased', 'running') AND l.expires_at > $2 AND r.status <> 'revoked'
		AND (a.status <> 'leased' OR (NOT j.cancel_requested AND NOT pr.cancel_requested))`
	args := []any{attemptID, s.now()}
	if scope.LeaseID != uuid.Nil {
		query += ` AND l.id = $3 AND a.fencing_epoch = $4 AND l.runner_id = $5`
		args = append(args, scope.LeaseID, scope.Epoch, scope.RunnerID)
	}
	var live bool
	err := s.Pool.QueryRow(ctx, query, args...).Scan(&live)
	return err
}

// Redact removes protected values of the attempt's project from a log chunk.
// New chunks fail closed when external masks are gone, so an unredacted secret
// is not stored.
func (s *Store) Redact(ctx context.Context, attemptID uuid.UUID, payload []byte) ([]byte, error) {
	return s.redact(ctx, attemptID, payload, false)
}

// RedactStored re-masks a chunk that was already redacted at ingest. After a
// process restart the in-memory external masks are gone; the stored bytes can
// still be shown because they were masked before they were written.
func (s *Store) RedactStored(ctx context.Context, attemptID uuid.UUID, payload []byte) ([]byte, error) {
	return s.redact(ctx, attemptID, payload, true)
}

func (s *Store) redact(ctx context.Context, attemptID uuid.UUID, payload []byte, stored bool) ([]byte, error) {
	secrets, err := s.ProjectLogMasks(ctx, s.Pool, attemptID)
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
	if s.External != nil {
		masks, err := s.External.DeliveryMasks(ctx, attemptID)
		if err != nil {
			// A stored chunk was redacted before it was written. After restart
			// the external masks are gone, and that already-redacted text can
			// be shown. Any other mask error stays fail-closed, including a
			// database failure. A new chunk is never stored without masks.
			if stored && errors.Is(err, ErrMasksGone) {
				return redactPayload(payload, secrets)
			}
			return nil, ErrUnavailable
		}
		secrets = append(secrets, masks...)
	}
	return redactPayload(payload, secrets)
}

func redactPayload(payload []byte, secrets []string) ([]byte, error) {
	if len(secrets) == 0 {
		return payload, nil
	}
	var out bytes.Buffer
	redactor := NewRedactor(&out, secrets)
	if _, err := redactor.Write(payload); err != nil {
		return nil, err
	}
	if err := redactor.Flush(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

type maskQuery interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

// ProjectLogMasks reads the project masks on the caller's connection or transaction.
func (s *Store) ProjectLogMasks(ctx context.Context, q maskQuery, attemptID uuid.UUID) ([]string, error) {
	var projectID uuid.UUID
	err := q.QueryRow(ctx, `
		SELECT pr.project_id
		FROM job_attempts a
		JOIN job_runs j ON j.id = a.job_id
		JOIN pipeline_runs pr ON pr.id = j.pipeline_id
		WHERE a.id = $1`, attemptID).Scan(&projectID)
	if err != nil {
		return nil, err
	}
	return s.secrets(ctx, q, projectID)
}

// Resolved separates ordinary environment values from encrypted credentials.
type Resolved struct {
	Env     map[string]string
	Secrets map[string]string
	Files   map[string]string
	Denied  map[string]string
}

type pendingExternal struct {
	name     string
	delivery string
	binding  ExternalBinding
}

func (s *Store) environment(ctx context.Context, projectID uuid.UUID, access jobAccess, typed bool, createdAt time.Time, attemptID uuid.UUID) (Resolved, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT name, value, ciphertext, is_secret, protected_refs_only, protected_runners_only, allowed_environments, delivery, allowed_sources,
			source_type, provider_id, mapping_id, external_environment, external_path, external_key
		FROM variables WHERE project_id = $1 AND (NOT is_secret OR created_at <= $2) ORDER BY name FOR SHARE`,
		projectID, createdAt)
	if err != nil {
		return Resolved{}, err
	}
	out := Resolved{Env: map[string]string{}, Secrets: map[string]string{}, Files: map[string]string{}, Denied: map[string]string{}}
	pending := []pendingExternal{}
	for rows.Next() {
		var name, value, delivery, source, environment, pathValue, key string
		var blob []byte
		var secret bool
		var policy Policy
		var providerID, mappingID *uuid.UUID
		if err := rows.Scan(&name, &value, &blob, &secret, &policy.ProtectedRefsOnly, &policy.ProtectedRunnersOnly, &policy.Environments, &delivery, &policy.Sources,
			&source, &providerID, &mappingID, &environment, &pathValue, &key); err != nil {
			rows.Close()
			return Resolved{}, err
		}
		if !secret {
			out.Env[name] = value
			continue
		}
		if !scopeSelects(scopeFrom(ctx), name) {
			continue
		}
		if reason := policy.denial(access); reason != "" {
			if typed {
				out.Denied[name] = reason
			}
			continue
		}
		if source == "external" {
			if !typed || providerID == nil || mappingID == nil {
				continue
			}
			pending = append(pending, pendingExternal{name: name, delivery: delivery, binding: ExternalBinding{
				ProviderID: *providerID, MappingID: *mappingID, Environment: environment, Path: pathValue, Key: key,
			}})
			continue
		}
		if !typed && (delivery != "env" || !policy.ProtectedRefsOnly || !policy.ProtectedRunnersOnly || len(policy.Environments) > 0 || len(policy.Sources) > 0) {
			continue
		}
		plain, err := open(s.Key, blob)
		if err != nil {
			rows.Close()
			return Resolved{}, err
		}
		if !typed && strings.ContainsAny(string(plain), "\r\n") {
			continue
		}
		switch {
		case !typed:
			out.Env[name] = string(plain)
		case delivery == "file":
			out.Files[name] = string(plain)
		default:
			out.Secrets[name] = string(plain)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return Resolved{}, err
	}
	masks := []string{}
	for _, item := range pending {
		if s.External == nil {
			return Resolved{}, ErrUnavailable
		}
		plain, err := s.External.ResolveBinding(ctx, projectID, item.binding)
		if err != nil {
			return Resolved{}, err
		}
		if _, _, _, err := s.encodeValue(plain, true, item.delivery); err != nil {
			return Resolved{}, err
		}
		if err := s.recheckBinding(ctx, projectID, item); err != nil {
			return Resolved{}, err
		}
		if attemptID != uuid.Nil {
			if err := s.External.CheckDelivery(ctx, attemptID, item.name, plain); err != nil {
				return Resolved{}, err
			}
		}
		if item.delivery == "file" {
			out.Files[item.name] = plain
		} else {
			out.Secrets[item.name] = plain
		}
		if plain != "" {
			masks = append(masks, plain)
		}
	}
	if attemptID != uuid.Nil && s.External != nil {
		s.External.RememberMasks(attemptID, masks)
	}
	return out, nil
}

func (s *Store) recheckBinding(ctx context.Context, projectID uuid.UUID, item pendingExternal) error {
	var providerID, mappingID uuid.UUID
	var environment, pathValue, key, delivery string
	err := s.Pool.QueryRow(ctx, `
		SELECT provider_id, mapping_id, external_environment, external_path, external_key, delivery
		FROM variables
		WHERE project_id = $1 AND name = $2 AND source_type = 'external' AND is_secret`, projectID, item.name).
		Scan(&providerID, &mappingID, &environment, &pathValue, &key, &delivery)
	if err != nil {
		return ErrUnavailable
	}
	if providerID != item.binding.ProviderID || mappingID != item.binding.MappingID || environment != item.binding.Environment || pathValue != item.binding.Path || key != item.binding.Key || delivery != item.delivery {
		return ErrUnavailable
	}
	return nil
}

func (s *Store) secrets(ctx context.Context, q maskQuery, projectID uuid.UUID) ([]string, error) {
	rows, err := q.Query(ctx, `SELECT ciphertext FROM variables WHERE project_id = $1 AND is_secret AND source_type = 'builtin' AND ciphertext IS NOT NULL`, projectID)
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

func (s *Store) encodeValue(value string, protected bool, delivery string) (string, []byte, string, error) {
	limit := 4096
	if protected {
		limit = 16 << 10
	}
	if delivery == "file" {
		limit = 64 << 10
	}
	if len(value) < 1 || len(value) > limit || strings.ContainsRune(value, 0) || !utf8.ValidString(value) {
		return "", nil, "", ErrInvalid
	}
	if !protected {
		return value, nil, "", nil
	}
	if len(value) < 8 {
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
