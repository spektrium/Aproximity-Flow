package secretprovider

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/variables"
)

// Store manages provider connections, mappings, and runtime resolution.
type Store struct {
	Pool          *pgxpool.Pool
	Accounts      *identity.Service
	Key           []byte
	Registry      *Registry
	Tokens        *TokenCache
	Metrics       *Metrics
	Now           func() time.Time
	limit         chan struct{}
	masks         sync.Map
	testMu        sync.Mutex
	lastTest      map[uuid.UUID]time.Time
	initOnce      sync.Once
	providerMu    sync.Mutex
	providerSlots map[uuid.UUID]chan struct{}
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Store) ensure() {
	s.initOnce.Do(func() {
		if s.Registry == nil {
			s.Registry = NewRegistry()
		}
		if s.Tokens == nil {
			s.Tokens = NewTokenCache()
		}
		if s.limit == nil {
			s.limit = make(chan struct{}, maxProviderConns)
		}
		if s.lastTest == nil {
			s.lastTest = map[uuid.UUID]time.Time{}
		}
		if s.providerSlots == nil {
			s.providerSlots = map[uuid.UUID]chan struct{}{}
		}
	})
}

func (s *Store) registry() *Registry {
	s.ensure()
	return s.Registry
}

func (s *Store) tokens() *TokenCache {
	s.ensure()
	return s.Tokens
}

func (s *Store) gate() {
	s.ensure()
}

func (s *Store) acquire(ctx context.Context) error {
	s.gate()
	select {
	case s.limit <- struct{}{}:
		return nil
	case <-ctx.Done():
		return failCause(CategoryTimeout, true, ctx.Err())
	}
}

func (s *Store) acquireProvider(ctx context.Context, id uuid.UUID) error {
	if err := s.acquire(ctx); err != nil {
		return err
	}
	s.providerMu.Lock()
	slot := s.providerSlots[id]
	if slot == nil {
		slot = make(chan struct{}, 2)
		s.providerSlots[id] = slot
	}
	s.providerMu.Unlock()
	select {
	case slot <- struct{}{}:
		return nil
	case <-ctx.Done():
		s.release()
		return failCause(CategoryTimeout, true, ctx.Err())
	}
}

func (s *Store) release() {
	select {
	case <-s.limit:
	default:
	}
}

func (s *Store) releaseProvider(id uuid.UUID) {
	s.providerMu.Lock()
	slot := s.providerSlots[id]
	s.providerMu.Unlock()
	if slot != nil {
		select {
		case <-slot:
		default:
		}
	}
	s.release()
}

// Policy loads the platform network policy.
func (s *Store) Policy(ctx context.Context) (NetworkPolicy, error) {
	var policy NetworkPolicy
	err := s.Pool.QueryRow(ctx, `SELECT revision, allow_private, allow_http, allow_loopback, allowed_hosts FROM secret_provider_network_policy WHERE id = 1`).
		Scan(&policy.Revision, &policy.AllowPrivate, &policy.AllowHTTP, &policy.AllowLoopback, &policy.AllowedHosts)
	if policy.AllowedHosts == nil {
		policy.AllowedHosts = []string{}
	}
	return policy, err
}

// SetPolicy updates platform network policy. Only a platform administrator may call it.
func (s *Store) SetPolicy(ctx context.Context, actor uuid.UUID, policy NetworkPolicy, requestID string) (NetworkPolicy, error) {
	if err := s.requirePlatformAdmin(ctx, actor); err != nil {
		return NetworkPolicy{}, err
	}
	if policy.AllowedHosts == nil {
		policy.AllowedHosts = []string{}
	}
	_, err := s.Pool.Exec(ctx, `
		UPDATE secret_provider_network_policy
		SET allow_private = $1, allow_http = $2, allow_loopback = $3, allowed_hosts = $4, updated_at = $5, updated_by = $6, revision = revision + 1
		WHERE id = 1`, policy.AllowPrivate, policy.AllowHTTP, policy.AllowLoopback, policy.AllowedHosts, s.now(), actor)
	if err != nil {
		return NetworkPolicy{}, err
	}
	s.tokens().InvalidateAll()
	_ = s.audit(ctx, actor, "secret_provider.network_policy", "platform", requestID)
	return s.Policy(ctx)
}

func (s *Store) requirePlatformAdmin(ctx context.Context, actor uuid.UUID) error {
	var role string
	err := s.Pool.QueryRow(ctx, `SELECT platform_role FROM users WHERE id = $1 AND status = 'active'`, actor).Scan(&role)
	if err != nil || role != "admin" {
		return ErrForbidden
	}
	return nil
}

func (s *Store) orgRole(ctx context.Context, actor, orgID uuid.UUID) (string, error) {
	var role string
	err := s.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE organization_id = $1 AND user_id = $2`, orgID, actor).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return role, err
}

func (s *Store) requireOrgManager(ctx context.Context, actor, orgID uuid.UUID) error {
	role, err := s.orgRole(ctx, actor, orgID)
	if err != nil {
		return err
	}
	if !identity.CanManageOrgMembers(role) {
		return ErrForbidden
	}
	return nil
}

func nameOK(name string) bool {
	name = strings.TrimSpace(name)
	return name != "" && utf8.RuneCountInString(name) <= 80 && !strings.ContainsRune(name, 0)
}

func descriptionOK(description string) bool {
	return len(description) <= 1024 && utf8.ValidString(description) && !strings.ContainsRune(description, 0)
}

func (s *Store) sealCreds(creds Credentials) ([]byte, string, error) {
	if len(s.Key) != 32 {
		return nil, "", ErrUnavailable
	}
	raw, err := json.Marshal(creds)
	if err != nil {
		return nil, "", ErrInvalid
	}
	sealed, err := variables.Seal(s.Key, raw)
	return sealed, variables.KeyID(s.Key), err
}

func (s *Store) openCreds(blob []byte) (Credentials, error) {
	plain, err := variables.OpenBox(s.Key, blob)
	if err != nil {
		return Credentials{}, ErrUnavailable
	}
	var creds Credentials
	if err := json.Unmarshal(plain, &creds); err != nil {
		return Credentials{}, ErrUnavailable
	}
	return creds, nil
}

func scanProvider(row pgx.Row) (Provider, []byte, PublicConfig, error) {
	var item Provider
	var raw []byte
	var blob []byte
	err := row.Scan(&item.ID, &item.OrganizationID, &item.Name, &item.ProviderType, &item.Description, &item.Enabled, &raw, &blob,
		&item.ConfigRevision, &item.CreatedAt, &item.UpdatedAt, &item.CredentialsRotatedAt, &item.LastTestAt, &item.LastTestResult, &item.LastTestCategory, &item.LinkedProjects, &item.PendingRotation)
	if err != nil {
		return Provider{}, nil, PublicConfig{}, err
	}
	var cfg PublicConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return Provider{}, nil, PublicConfig{}, err
	}
	cfg.CAPEM = ""
	item.PublicConfig = cfg
	item.HasCredentials = len(blob) > 0
	return item, blob, cfg, nil
}

const providerSelect = `
	SELECT p.id, p.organization_id, p.name, p.provider_type, p.description, p.enabled, p.public_config, p.credential_ciphertext,
		p.config_revision, p.created_at, p.updated_at, p.credentials_rotated_at, p.last_test_at, p.last_test_result, p.last_test_category,
		(SELECT count(DISTINCT project_id) FROM secret_provider_mappings m WHERE m.provider_id = p.id),
		(p.pending_credential_ciphertext IS NOT NULL)
	FROM secret_providers p`

// List returns organization providers without credentials.
func (s *Store) List(ctx context.Context, actor, orgID uuid.UUID) ([]Provider, error) {
	if err := s.requireOrgManager(ctx, actor, orgID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, providerSelect+` WHERE p.organization_id = $1 ORDER BY p.name`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Provider{}
	for rows.Next() {
		item, _, _, err := scanProvider(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// Get returns one provider in the caller's organization.
func (s *Store) Get(ctx context.Context, actor, id uuid.UUID) (Provider, error) {
	item, _, _, err := s.loadManaged(ctx, actor, id)
	return item, err
}

func (s *Store) loadManaged(ctx context.Context, actor, id uuid.UUID) (Provider, []byte, PublicConfig, error) {
	row := s.Pool.QueryRow(ctx, providerSelect+` WHERE p.id = $1`, id)
	item, blob, cfg, err := scanProvider(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Provider{}, nil, PublicConfig{}, ErrNotFound
	}
	if err != nil {
		return Provider{}, nil, PublicConfig{}, err
	}
	if err := s.requireOrgManager(ctx, actor, item.OrganizationID); err != nil {
		if errors.Is(err, ErrForbidden) {
			return Provider{}, nil, PublicConfig{}, ErrNotFound
		}
		return Provider{}, nil, PublicConfig{}, err
	}
	return item, blob, cfg, nil
}

func normalizePublic(cfg PublicConfig) PublicConfig {
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	cfg.ClientID = strings.TrimSpace(cfg.ClientID)
	cfg.OrganizationSlug = strings.TrimSpace(cfg.OrganizationSlug)
	cfg.CAPEM = strings.TrimSpace(cfg.CAPEM)
	if cfg.AuthMethod == "" {
		cfg.AuthMethod = AuthUniversal
	}
	if cfg.Deployment == DeployCloudUS && cfg.BaseURL == "" {
		cfg.BaseURL = CloudUSURL
	}
	if cfg.Deployment == DeployCloudEU && cfg.BaseURL == "" {
		cfg.BaseURL = CloudEUURL
	}
	return cfg
}

// Create stores a new organization provider.
func (s *Store) Create(ctx context.Context, actor, orgID uuid.UUID, name, description, kind string, cfg PublicConfig, creds Credentials, requestID string) (Provider, error) {
	if err := s.requireOrgManager(ctx, actor, orgID); err != nil {
		return Provider{}, err
	}
	if !nameOK(name) || !descriptionOK(description) {
		return Provider{}, ErrInvalid
	}
	adapter, err := s.registry().Adapter(kind)
	if err != nil {
		return Provider{}, ErrInvalid
	}
	cfg = normalizePublic(cfg)
	if err := adapter.ValidateConfiguration(cfg, creds); err != nil {
		return Provider{}, ErrInvalid
	}
	policy, err := s.Policy(ctx)
	if err != nil {
		return Provider{}, err
	}
	if _, err := authorizeURL(ctx, cfg.BaseURL, policy); err != nil {
		return Provider{}, err
	}
	sealed, kid, err := s.sealCreds(creds)
	if err != nil {
		return Provider{}, err
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return Provider{}, err
	}
	now := s.now()
	id := uuid.New()
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO secret_providers (id, organization_id, name, provider_type, description, enabled, public_config, credential_ciphertext, credential_key_id, config_revision, created_by, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,true,$6,$7,$8,1,$9,$10,$10)`,
		id, orgID, strings.TrimSpace(name), kind, description, raw, sealed, kid, actor, now)
	if err != nil {
		if strings.Contains(err.Error(), "secret_providers_name_unique") {
			return Provider{}, ErrConflict
		}
		return Provider{}, err
	}
	_ = s.audit(ctx, actor, "secret_provider.create", orgID.String()+"/"+id.String(), requestID)
	return s.Get(ctx, actor, id)
}

// Update changes public metadata. Empty credential fields keep the stored secret.
func (s *Store) Update(ctx context.Context, actor, id uuid.UUID, name, description *string, cfg *PublicConfig, requestID string) (Provider, error) {
	item, blob, current, err := s.loadManaged(ctx, actor, id)
	if err != nil {
		return Provider{}, err
	}
	if name != nil && !nameOK(*name) {
		return Provider{}, ErrInvalid
	}
	if description != nil && !descriptionOK(*description) {
		return Provider{}, ErrInvalid
	}
	next := current
	if cfg != nil {
		merged := *cfg
		if merged.CAPEM == "" {
			merged.CAPEM = current.CAPEM
		}
		if merged.ClientID == "" {
			merged.ClientID = current.ClientID
		}
		next = normalizePublic(merged)
		if !sameEndpoint(current.BaseURL, next.BaseURL) || current.CAPEM != next.CAPEM {
			return Provider{}, fail(CategoryInvalidConfig, false)
		}
		creds, err := s.openCreds(blob)
		if err != nil {
			return Provider{}, err
		}
		adapter, err := s.registry().Adapter(item.ProviderType)
		if err != nil {
			return Provider{}, err
		}
		if err := adapter.ValidateConfiguration(next, creds); err != nil {
			return Provider{}, ErrInvalid
		}
		policy, err := s.Policy(ctx)
		if err != nil {
			return Provider{}, err
		}
		if _, err := authorizeURL(ctx, next.BaseURL, policy); err != nil {
			return Provider{}, err
		}
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return Provider{}, err
	}
	revision := item.ConfigRevision
	if cfg != nil {
		revision++
	}
	tag, err := s.Pool.Exec(ctx, `
		UPDATE secret_providers SET name = COALESCE($2, name), description = COALESCE($3, description), public_config = $4, config_revision = $5, updated_at = $6
		WHERE id = $1 AND config_revision=$7`, id, name, description, raw, revision, s.now(), item.ConfigRevision)
	if err != nil {
		return Provider{}, err
	}
	if tag.RowsAffected() != 1 {
		return Provider{}, fail(CategoryConflict, false)
	}
	s.tokens().Invalidate(id)
	_ = s.audit(ctx, actor, "secret_provider.update", item.OrganizationID.String()+"/"+id.String(), requestID)
	return s.Get(ctx, actor, id)
}

// SetEnabled enables or disables a provider. Disabled providers cannot resolve new secrets.
func (s *Store) SetEnabled(ctx context.Context, actor, id uuid.UUID, enabled bool, requestID string) (Provider, error) {
	item, _, _, err := s.loadManaged(ctx, actor, id)
	if err != nil {
		return Provider{}, err
	}
	_, err = s.Pool.Exec(ctx, `UPDATE secret_providers SET enabled = $2, updated_at = $3, config_revision = config_revision + 1 WHERE id = $1`, id, enabled, s.now())
	if err != nil {
		return Provider{}, err
	}
	s.tokens().Invalidate(id)
	action := "secret_provider.disable"
	if enabled {
		action = "secret_provider.enable"
	}
	_ = s.audit(ctx, actor, action, item.OrganizationID.String()+"/"+id.String(), requestID)
	return s.Get(ctx, actor, id)
}

// StageRotation stores a candidate credential without replacing the working configuration.
func (s *Store) StageRotation(ctx context.Context, actor, id uuid.UUID, cfg *PublicConfig, creds Credentials, requestID string) (Provider, error) {
	item, blob, current, err := s.loadManaged(ctx, actor, id)
	if err != nil {
		return Provider{}, err
	}
	next := current
	if cfg != nil {
		next = normalizePublic(*cfg)
		if next.CAPEM == "" {
			next.CAPEM = current.CAPEM
		}
		if next.ClientID == "" {
			next.ClientID = current.ClientID
		}
	}
	endpointChanged := !sameEndpoint(current.BaseURL, next.BaseURL) || current.CAPEM != next.CAPEM
	if strings.TrimSpace(creds.ClientSecret) == "" {
		if endpointChanged {
			return Provider{}, fail(CategoryInvalidConfig, false)
		}
		opened, err := s.openCreds(blob)
		if err != nil {
			return Provider{}, err
		}
		creds = opened
	}
	adapter, err := s.registry().Adapter(item.ProviderType)
	if err != nil {
		return Provider{}, err
	}
	if err := adapter.ValidateConfiguration(next, creds); err != nil {
		return Provider{}, ErrInvalid
	}
	sealed, kid, err := s.sealCreds(creds)
	if err != nil {
		return Provider{}, err
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return Provider{}, err
	}
	_, err = s.Pool.Exec(ctx, `
		UPDATE secret_providers SET pending_public_config = $2, pending_credential_ciphertext = $3, pending_credential_key_id = $4, updated_at = $5
		WHERE id = $1`, id, raw, sealed, kid, s.now())
	if err != nil {
		return Provider{}, err
	}
	_ = s.audit(ctx, actor, "secret_provider.rotate_stage", item.OrganizationID.String()+"/"+id.String(), requestID)
	return s.Get(ctx, actor, id)
}

// ActivateRotation promotes a tested candidate. Failure leaves the previous credentials in place.
func (s *Store) ActivateRotation(ctx context.Context, actor, id uuid.UUID, requestID string) (Provider, error) {
	item, _, _, err := s.loadManaged(ctx, actor, id)
	if err != nil {
		return Provider{}, err
	}
	var raw []byte
	var blob []byte
	var kid string
	var revision int64
	err = s.Pool.QueryRow(ctx, `SELECT pending_public_config, pending_credential_ciphertext, pending_credential_key_id, config_revision FROM secret_providers WHERE id = $1`, id).Scan(&raw, &blob, &kid, &revision)
	if err != nil || len(blob) == 0 || len(raw) == 0 {
		return Provider{}, ErrInvalid
	}
	if err := s.probe(ctx, item.ProviderType, raw, blob); err != nil {
		return Provider{}, err
	}
	now := s.now()
	tag, err := s.Pool.Exec(ctx, `
		UPDATE secret_providers SET public_config = pending_public_config, credential_ciphertext = pending_credential_ciphertext,
			credential_key_id = pending_credential_key_id, pending_public_config = NULL, pending_credential_ciphertext = NULL,
			pending_credential_key_id = '', config_revision = config_revision + 1, credentials_rotated_at = $2, updated_at = $2
		WHERE id = $1 AND config_revision = $3 AND pending_credential_ciphertext = $4`, id, now, revision, blob)
	if err != nil {
		return Provider{}, err
	}
	if tag.RowsAffected() != 1 {
		return Provider{}, ErrConflict
	}
	s.tokens().Invalidate(id)
	_ = s.audit(ctx, actor, "secret_provider.rotate", item.OrganizationID.String()+"/"+id.String(), requestID)
	return s.Get(ctx, actor, id)
}

// Delete removes an unused provider. Bindings block deletion.
func (s *Store) Delete(ctx context.Context, actor, id uuid.UUID, requestID string) error {
	item, _, _, err := s.loadManaged(ctx, actor, id)
	if err != nil {
		return err
	}
	var used bool
	if err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM variables WHERE provider_id = $1)`, id).Scan(&used); err != nil {
		return err
	}
	if used {
		return ErrInUse
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM secret_provider_mappings WHERE provider_id = $1`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM secret_providers WHERE id = $1`, id); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.tokens().Invalidate(id)
	_ = s.audit(ctx, actor, "secret_provider.delete", item.OrganizationID.String()+"/"+id.String(), requestID)
	return nil
}

func (s *Store) rateLimitTest(id uuid.UUID) error {
	s.ensure()
	s.testMu.Lock()
	defer s.testMu.Unlock()
	if last, ok := s.lastTest[id]; ok && s.now().Sub(last) < 5*time.Second {
		return fail(CategoryRateLimited, true)
	}
	s.lastTest[id] = s.now()
	return nil
}

// TestConnection authenticates and reads identity details. It does not read a secret value.
func (s *Store) TestConnection(ctx context.Context, actor, id uuid.UUID, pending bool, requestID string) (Provider, error) {
	item, blob, cfg, err := s.loadManaged(ctx, actor, id)
	if err != nil {
		return Provider{}, err
	}
	if err := s.rateLimitTest(id); err != nil {
		return Provider{}, err
	}
	raw, _ := json.Marshal(cfg)
	if pending {
		var pendingRaw, pendingBlob []byte
		if err := s.Pool.QueryRow(ctx, `SELECT pending_public_config, pending_credential_ciphertext FROM secret_providers WHERE id = $1`, id).Scan(&pendingRaw, &pendingBlob); err != nil || len(pendingBlob) == 0 {
			return Provider{}, ErrInvalid
		}
		raw, blob = pendingRaw, pendingBlob
	} else {
		// Reload full config including CA.
		if err := s.Pool.QueryRow(ctx, `SELECT public_config FROM secret_providers WHERE id = $1`, id).Scan(&raw); err != nil {
			return Provider{}, err
		}
	}
	testErr := s.probe(ctx, item.ProviderType, raw, blob)
	result, category := "ok", ""
	if testErr != nil {
		result, category = "failed", string(categoryOf(testErr))
	}
	_, _ = s.Pool.Exec(ctx, `UPDATE secret_providers SET last_test_at = $2, last_test_result = $3, last_test_category = $4 WHERE id = $1`, id, s.now(), result, category)
	_ = s.audit(ctx, actor, "secret_provider.test", item.OrganizationID.String()+"/"+id.String(), requestID)
	if testErr != nil {
		return Provider{}, testErr
	}
	return s.Get(ctx, actor, id)
}

func (s *Store) probe(ctx context.Context, kind string, raw, blob []byte) error {
	var cfg PublicConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return ErrInvalid
	}
	creds, err := s.openCreds(blob)
	if err != nil {
		return err
	}
	policy, err := s.Policy(ctx)
	if err != nil {
		return err
	}
	adapter, err := s.registry().Adapter(kind)
	if err != nil {
		return err
	}
	if err := s.acquire(ctx); err != nil {
		return err
	}
	defer s.release()
	ctx, cancel := context.WithTimeout(ctx, defaultTimeout)
	defer cancel()
	session, _, err := adapter.Authenticate(ctx, cfg, creds, policy)
	if err != nil {
		return err
	}
	return session.Ping(ctx)
}

func (s *Store) audit(ctx context.Context, actor uuid.UUID, action, target, requestID string) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO audit_events (id, actor_id, action, target, result, request_id, created_at)
		VALUES ($1,$2,$3,$4,'ok',$5,$6)`, uuid.New(), actor, action, target, requestID, s.now())
	return err
}

func deliveryDigest(key []byte, attemptID uuid.UUID, name, value string) string {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte("aflow-external-delivery/v1"))
	_, _ = mac.Write(attemptID[:])
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(name))
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}
