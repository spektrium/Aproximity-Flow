package secretprovider

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/identity"
)

// ListMappings returns mappings for a provider.
func (s *Store) ListMappings(ctx context.Context, actor, providerID uuid.UUID) ([]Mapping, error) {
	if _, _, _, err := s.loadManaged(ctx, actor, providerID); err != nil {
		return nil, err
	}
	return s.mappings(ctx, `m.provider_id = $1`, providerID)
}

// ListProjectMappings returns mappings assigned to a project the caller can read.
func (s *Store) ListProjectMappings(ctx context.Context, actor, projectID uuid.UUID) ([]Mapping, error) {
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return nil, err
	}
	if !project.Allows(identity.PermSecretMetadata) && !project.Allows(identity.PermSecretManage) {
		return nil, ErrForbidden
	}
	return s.mappings(ctx, `m.project_id = $1`, projectID)
}

func (s *Store) mappings(ctx context.Context, where string, arg uuid.UUID) ([]Mapping, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT m.id, m.provider_id, m.project_id, m.external_project_id, m.allowed_environments, m.allowed_path_prefixes, m.created_at, m.updated_at,
			p.name, p.provider_type, p.enabled
		FROM secret_provider_mappings m
		JOIN secret_providers p ON p.id = m.provider_id
		WHERE `+where+` ORDER BY m.created_at`, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Mapping{}
	for rows.Next() {
		var item Mapping
		if err := rows.Scan(&item.ID, &item.ProviderID, &item.ProjectID, &item.ExternalProjectID, &item.AllowedEnvironments, &item.AllowedPathPrefixes, &item.CreatedAt, &item.UpdatedAt, &item.ProviderName, &item.ProviderType, &item.ProviderEnabled); err != nil {
			return nil, err
		}
		if item.AllowedEnvironments == nil {
			item.AllowedEnvironments = []string{}
		}
		if item.AllowedPathPrefixes == nil {
			item.AllowedPathPrefixes = []string{}
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// PutMapping creates or updates a project mapping.
func (s *Store) PutMapping(ctx context.Context, actor, providerID, projectID uuid.UUID, externalProject string, environments, prefixes []string, requestID string) (Mapping, error) {
	item, _, _, err := s.loadManaged(ctx, actor, providerID)
	if err != nil {
		return Mapping{}, err
	}
	var org uuid.UUID
	if err := s.Pool.QueryRow(ctx, `SELECT organization_id FROM projects WHERE id = $1`, projectID).Scan(&org); err != nil {
		return Mapping{}, ErrNotFound
	}
	if org != item.OrganizationID {
		return Mapping{}, ErrNotFound
	}
	if !validExternalID(externalProject) || len(environments) == 0 || len(prefixes) == 0 {
		return Mapping{}, ErrInvalid
	}
	cleanEnv := make([]string, 0, len(environments))
	for _, env := range environments {
		env = strings.TrimSpace(env)
		if env == "" || strings.ContainsAny(env, "/\\") {
			return Mapping{}, ErrInvalid
		}
		cleanEnv = append(cleanEnv, env)
	}
	cleanPaths := make([]string, 0, len(prefixes))
	for _, prefix := range prefixes {
		normalized, err := NormalizePath(prefix)
		if err != nil {
			return Mapping{}, ErrInvalid
		}
		cleanPaths = append(cleanPaths, normalized)
	}
	now := s.now()
	var itemMapping Mapping
	err = s.Pool.QueryRow(ctx, `
		INSERT INTO secret_provider_mappings (id, provider_id, project_id, external_project_id, allowed_environments, allowed_path_prefixes, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$7)
		ON CONFLICT (provider_id, project_id, external_project_id)
		DO UPDATE SET allowed_environments = EXCLUDED.allowed_environments, allowed_path_prefixes = EXCLUDED.allowed_path_prefixes, updated_at = EXCLUDED.updated_at
		RETURNING id, provider_id, project_id, external_project_id, allowed_environments, allowed_path_prefixes, created_at, updated_at`,
		uuid.New(), providerID, projectID, externalProject, cleanEnv, cleanPaths, now).
		Scan(&itemMapping.ID, &itemMapping.ProviderID, &itemMapping.ProjectID, &itemMapping.ExternalProjectID, &itemMapping.AllowedEnvironments, &itemMapping.AllowedPathPrefixes, &itemMapping.CreatedAt, &itemMapping.UpdatedAt)
	if err != nil {
		return Mapping{}, err
	}
	_ = s.audit(ctx, actor, "secret_provider.mapping", item.OrganizationID.String()+"/"+providerID.String(), requestID)
	return itemMapping, nil
}

// DeleteMapping removes a mapping that is not referenced by a binding.
func (s *Store) DeleteMapping(ctx context.Context, actor, mappingID uuid.UUID, requestID string) error {
	var providerID, orgID uuid.UUID
	err := s.Pool.QueryRow(ctx, `
		SELECT m.provider_id, p.organization_id FROM secret_provider_mappings m
		JOIN secret_providers p ON p.id = m.provider_id WHERE m.id = $1`, mappingID).Scan(&providerID, &orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := s.requireOrgManager(ctx, actor, orgID); err != nil {
		return err
	}
	var used bool
	if err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM variables WHERE mapping_id = $1)`, mappingID).Scan(&used); err != nil {
		return err
	}
	if used {
		return ErrInUse
	}
	if _, err := s.Pool.Exec(ctx, `DELETE FROM secret_provider_mappings WHERE id = $1`, mappingID); err != nil {
		return err
	}
	_ = s.audit(ctx, actor, "secret_provider.mapping_delete", orgID.String()+"/"+providerID.String(), requestID)
	return nil
}

// Binding is an external secret reference stored on a project secret row.
type Binding struct {
	ProviderID  uuid.UUID
	MappingID   uuid.UUID
	Environment string
	Path        string
	Key         string
}

// ValidateBinding checks mapping, provider state, and path policy without returning a value.
func (s *Store) ValidateBinding(ctx context.Context, projectID uuid.UUID, binding Binding) error {
	_, _, _, err := s.loadBinding(ctx, projectID, binding)
	return err
}

func (s *Store) loadBinding(ctx context.Context, projectID uuid.UUID, binding Binding) (PublicConfig, []byte, Mapping, error) {
	pathValue, err := NormalizePath(binding.Path)
	if err != nil || !validSecretKey(binding.Key) {
		return PublicConfig{}, nil, Mapping{}, fail(CategoryMapping, false)
	}
	binding.Path = pathValue
	var mapping Mapping
	var enabled bool
	var raw, blob []byte
	var org uuid.UUID
	err = s.Pool.QueryRow(ctx, `
		SELECT m.id, m.provider_id, m.project_id, m.external_project_id, m.allowed_environments, m.allowed_path_prefixes, m.created_at, m.updated_at,
			p.enabled, p.public_config, p.credential_ciphertext, p.organization_id
		FROM secret_provider_mappings m
		JOIN secret_providers p ON p.id = m.provider_id
		WHERE m.id = $1 AND m.project_id = $2 AND m.provider_id = $3`, binding.MappingID, projectID, binding.ProviderID).
		Scan(&mapping.ID, &mapping.ProviderID, &mapping.ProjectID, &mapping.ExternalProjectID, &mapping.AllowedEnvironments, &mapping.AllowedPathPrefixes, &mapping.CreatedAt, &mapping.UpdatedAt,
			&enabled, &raw, &blob, &org)
	if errors.Is(err, pgx.ErrNoRows) {
		return PublicConfig{}, nil, Mapping{}, fail(CategoryMapping, false)
	}
	if err != nil {
		return PublicConfig{}, nil, Mapping{}, err
	}
	if !enabled {
		return PublicConfig{}, nil, Mapping{}, fail(CategoryDisabled, false)
	}
	if !EnvironmentAllowed(binding.Environment, mapping.AllowedEnvironments) || !PathAllowed(binding.Path, mapping.AllowedPathPrefixes) {
		return PublicConfig{}, nil, Mapping{}, fail(CategoryMapping, false)
	}
	var cfg PublicConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return PublicConfig{}, nil, Mapping{}, err
	}
	return cfg, blob, mapping, nil
}

func (s *Store) sessionFor(ctx context.Context, providerID uuid.UUID, revision, policyRevision int64, kind string, cfg PublicConfig, blob []byte) (Session, error) {
	return s.tokens().Session(ctx, providerID, revision, policyRevision, func(ctx context.Context) (Session, Token, error) {
		if s.Metrics != nil {
			s.Metrics.TokenRefresh.Add(1)
		}
		creds, err := s.openCreds(blob)
		if err != nil {
			return nil, Token{}, err
		}
		policy, err := s.Policy(ctx)
		if err != nil {
			return nil, Token{}, err
		}
		if policy.Revision != policyRevision {
			return nil, Token{}, fail(CategoryNetwork, false)
		}
		adapter, err := s.registry().Adapter(kind)
		if err != nil {
			return nil, Token{}, err
		}
		return adapter.Authenticate(ctx, cfg, creds, policy)
	})
}

// ResolveBinding fetches one secret after mapping checks. The value is not stored.
func (s *Store) ResolveBinding(ctx context.Context, projectID uuid.UUID, binding Binding) (Resolved, error) {
	started := time.Now()
	cfg, blob, mapping, err := s.loadBinding(ctx, projectID, binding)
	if err != nil {
		s.Metrics.observe(err, time.Since(started).Milliseconds())
		return Resolved{}, err
	}
	var revision int64
	var kind string
	if err := s.Pool.QueryRow(ctx, `SELECT config_revision, provider_type FROM secret_providers WHERE id = $1 AND enabled`, binding.ProviderID).Scan(&revision, &kind); err != nil {
		err = fail(CategoryDisabled, false)
		s.Metrics.observe(err, time.Since(started).Milliseconds())
		return Resolved{}, err
	}
	policy, err := s.Policy(ctx)
	if err != nil {
		s.Metrics.observe(err, time.Since(started).Milliseconds())
		return Resolved{}, err
	}
	if err := s.acquireProvider(ctx, binding.ProviderID); err != nil {
		s.Metrics.observe(err, time.Since(started).Milliseconds())
		return Resolved{}, err
	}
	defer s.releaseProvider(binding.ProviderID)
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var resolved Resolved
	err = withRetry(ctx, 3, func(ctx context.Context) error {
		session, err := s.sessionFor(ctx, binding.ProviderID, revision, policy.Revision, kind, cfg, blob)
		if err != nil {
			if categoryOf(err) == CategoryAuthFailed {
				s.tokens().Invalidate(binding.ProviderID)
			}
			return err
		}
		value, err := session.ResolveSecret(ctx, Reference{Project: mapping.ExternalProjectID, Environment: binding.Environment, Path: binding.Path, Key: binding.Key})
		if categoryOf(err) == CategoryAuthFailed {
			s.tokens().Invalidate(binding.ProviderID)
		}
		resolved = value
		return err
	})
	if err == nil {
		if _, _, _, err = s.loadBinding(ctx, projectID, binding); err != nil {
			s.Metrics.observe(err, time.Since(started).Milliseconds())
			return Resolved{}, err
		}
		var current int64
		var enabled bool
		if err = s.Pool.QueryRow(ctx, `SELECT config_revision, enabled FROM secret_providers WHERE id = $1`, binding.ProviderID).Scan(&current, &enabled); err != nil || !enabled || current != revision {
			err = fail(CategoryConflict, false)
			s.Metrics.observe(err, time.Since(started).Milliseconds())
			return Resolved{}, err
		}
		after, policyErr := s.Policy(ctx)
		if policyErr != nil || after.Revision != policy.Revision {
			err = fail(CategoryNetwork, false)
			s.Metrics.observe(err, time.Since(started).Milliseconds())
			return Resolved{}, err
		}
	}
	s.Metrics.observe(err, time.Since(started).Milliseconds())
	return resolved, err
}

// Browse lists metadata inside a mapping. Values are never returned.
func (s *Store) Browse(ctx context.Context, actor, projectID, mappingID uuid.UUID, environment, secretPath string) (map[string]any, error) {
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return nil, err
	}
	if !project.Allows(identity.PermSecretManage) && !project.Allows(identity.PermSecretMetadata) {
		return nil, ErrForbidden
	}
	var mapping Mapping
	err = s.Pool.QueryRow(ctx, `
		SELECT id, provider_id, project_id, external_project_id, allowed_environments, allowed_path_prefixes, created_at, updated_at
		FROM secret_provider_mappings WHERE id = $1 AND project_id = $2`, mappingID, projectID).
		Scan(&mapping.ID, &mapping.ProviderID, &mapping.ProjectID, &mapping.ExternalProjectID, &mapping.AllowedEnvironments, &mapping.AllowedPathPrefixes, &mapping.CreatedAt, &mapping.UpdatedAt)
	if err != nil {
		return nil, ErrNotFound
	}
	if environment != "" && !EnvironmentAllowed(environment, mapping.AllowedEnvironments) {
		return nil, fail(CategoryMapping, false)
	}
	out := map[string]any{"mapping": mapping, "environments": mapping.AllowedEnvironments, "prefixes": mapping.AllowedPathPrefixes}
	if environment == "" || secretPath == "" {
		return out, nil
	}
	pathValue, err := NormalizePath(secretPath)
	if err != nil || !PathAllowed(pathValue, mapping.AllowedPathPrefixes) {
		return nil, fail(CategoryMapping, false)
	}
	var raw, blob []byte
	var revision int64
	var kind string
	var enabled bool
	if err := s.Pool.QueryRow(ctx, `SELECT public_config, credential_ciphertext, config_revision, provider_type, enabled FROM secret_providers WHERE id = $1`, mapping.ProviderID).
		Scan(&raw, &blob, &revision, &kind, &enabled); err != nil {
		return nil, err
	}
	if !enabled {
		return nil, fail(CategoryDisabled, false)
	}
	var cfg PublicConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	policy, err := s.Policy(ctx)
	if err != nil {
		return nil, err
	}
	session, err := s.sessionFor(ctx, mapping.ProviderID, revision, policy.Revision, kind, cfg, blob)
	if err != nil {
		return nil, err
	}
	folders, err := session.ListFolders(ctx, mapping.ExternalProjectID, environment, pathValue)
	if err != nil && categoryOf(err) != CategoryNotFound && categoryOf(err) != CategoryUnsupported {
		return nil, err
	}
	filteredFolders := []Folder{}
	for _, folder := range folders {
		if PathAllowed(folder.Path, mapping.AllowedPathPrefixes) {
			filteredFolders = append(filteredFolders, folder)
		}
	}
	secrets, err := session.ListSecretMetadata(ctx, mapping.ExternalProjectID, environment, pathValue)
	if err != nil {
		return nil, err
	}
	filteredSecrets := []Metadata{}
	for _, item := range secrets {
		if PathAllowed(item.Path, mapping.AllowedPathPrefixes) {
			filteredSecrets = append(filteredSecrets, item)
		}
	}
	out["folders"] = filteredFolders
	out["secrets"] = filteredSecrets
	out["path"] = pathValue
	return out, nil
}

// RememberDelivery stores a digest so reconnect cannot silently replace a value.
func (s *Store) RememberDelivery(ctx context.Context, attemptID uuid.UUID, name, value string) error {
	return s.CheckDelivery(ctx, attemptID, name, value)
}

// CheckDelivery records the first keyed digest for an attempt and rejects a different replay.
func (s *Store) CheckDelivery(ctx context.Context, attemptID uuid.UUID, name, value string) error {
	if len(s.Key) != 32 {
		return ErrUnavailable
	}
	digest := deliveryDigest(s.Key, attemptID, name, value)
	var stored string
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO secret_attempt_deliveries (attempt_id, name, digest, delivered_at)
		VALUES ($1,$2,$3,$4)
		ON CONFLICT (attempt_id, name) DO UPDATE SET delivered_at = secret_attempt_deliveries.delivered_at
		RETURNING digest`, attemptID, name, digest, s.now()).Scan(&stored)
	if err != nil {
		return err
	}
	if stored != digest {
		return fail(CategoryConflict, false)
	}
	return nil
}

type maskRecord struct {
	values []string
	until  time.Time
}

// RememberMasks keeps resolved values in memory for log redaction of active attempts.
func (s *Store) RememberMasks(attemptID uuid.UUID, values []string) {
	if len(values) == 0 {
		return
	}
	s.masks.Store(attemptID, maskRecord{values: append([]string(nil), values...), until: s.now().Add(15 * time.Minute)})
}

// AttemptMasks returns in-memory masks for an attempt.
func (s *Store) AttemptMasks(attemptID uuid.UUID) []string {
	value, ok := s.masks.Load(attemptID)
	if !ok {
		return nil
	}
	record, ok := value.(maskRecord)
	if !ok || !record.until.After(s.now()) {
		s.masks.Delete(attemptID)
		return nil
	}
	return append([]string(nil), record.values...)
}

// DeliveryMasks returns attempt masks and fails closed when a delivery was recorded but the masks are gone.
func (s *Store) DeliveryMasks(ctx context.Context, attemptID uuid.UUID) ([]string, error) {
	masks := s.AttemptMasks(attemptID)
	var count int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM secret_attempt_deliveries WHERE attempt_id = $1`, attemptID).Scan(&count); err != nil {
		return nil, err
	}
	if count > 0 && len(masks) == 0 {
		return nil, fail(CategoryConflict, false)
	}
	return masks, nil
}

// ForgetAttempt drops in-memory masks after the attempt ends.
func (s *Store) ForgetAttempt(attemptID uuid.UUID) {
	s.masks.Delete(attemptID)
}

// ListExternalProjects returns Infisical projects visible to the machine identity.
func (s *Store) ListExternalProjects(ctx context.Context, actor, providerID uuid.UUID) ([]ExternalProject, error) {
	item, blob, cfg, err := s.loadManaged(ctx, actor, providerID)
	if err != nil {
		return nil, err
	}
	if !item.Enabled {
		return nil, fail(CategoryDisabled, false)
	}
	policy, err := s.Policy(ctx)
	if err != nil {
		return nil, err
	}
	session, err := s.sessionFor(ctx, item.ID, item.ConfigRevision, policy.Revision, item.ProviderType, cfg, blob)
	if err != nil {
		return nil, err
	}
	return session.ListProjects(ctx)
}

// ValidateReference resolves a binding and discards the value.
func (s *Store) ValidateReference(ctx context.Context, actor, projectID uuid.UUID, binding Binding) error {
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !project.Allows(identity.PermSecretManage) {
		return ErrForbidden
	}
	_, err = s.ResolveBinding(ctx, projectID, binding)
	return err
}
