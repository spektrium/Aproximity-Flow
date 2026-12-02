package git

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/identity"
)

// Store owns Git connections, imported repositories, and webhook deliveries.
type Store struct {
	Pool      *pgxpool.Pool
	Accounts  *identity.Service
	Engine    *engine.Store
	Key       []byte
	Allow     []string
	PublicURL string
	Now       func() time.Time
}

// Integration is a public connection. The token is never included.
type Integration struct {
	ID             uuid.UUID `json:"id"`
	OrganizationID uuid.UUID `json:"organization_id"`
	Provider       string    `json:"provider"`
	Name           string    `json:"name"`
	BaseURL        string    `json:"base_url"`
	Status         string    `json:"status"`
	Capabilities   []string  `json:"capabilities"`
	RepoCount      int       `json:"repo_count"`
	CreatedAt      time.Time `json:"created_at"`
	WebhookURL     string    `json:"webhook_url,omitempty"`
	WebhookSecret  string    `json:"webhook_secret,omitempty"`
}

// Connect is the secret material for a new connection.
type Connect struct {
	Provider string
	Name     string
	BaseURL  string
	Token    string
	CAPEM    string
}

// Delivery is one accepted webhook. The body is not stored.
type Delivery struct {
	ID         uuid.UUID  `json:"id"`
	DeliveryID string     `json:"delivery_id"`
	Event      string     `json:"event"`
	Detail     string     `json:"detail"`
	PipelineID *uuid.UUID `json:"pipeline_id,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type connection struct {
	Integration
	CreatedBy uuid.UUID
	CAPEM     string
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Store) ready() error {
	if len(s.Key) != 32 {
		return ErrUnavailable
	}
	return nil
}

// Create tests a token, stores it encrypted, and returns the webhook secret once.
func (s *Store) Create(ctx context.Context, actor, orgID uuid.UUID, in Connect, requestID string) (Integration, error) {
	if err := s.ready(); err != nil {
		return Integration{}, err
	}
	if err := s.requireAdmin(ctx, actor, orgID); err != nil {
		return Integration{}, err
	}
	if !providerOK(in.Provider) || !nameOK(in.Name) || in.Token == "" || len(in.CAPEM) > 16<<10 {
		return Integration{}, ErrInvalid
	}
	base, err := authorizeURL(ctx, in.BaseURL, s.Allow)
	if err != nil {
		return Integration{}, err
	}
	client, err := newClient(s.Allow, in.CAPEM)
	if err != nil {
		return Integration{}, err
	}
	caps, err := probe(ctx, client, base, in.Token)
	if err != nil {
		return Integration{}, err
	}
	secret, err := randomSecret()
	if err != nil {
		return Integration{}, err
	}
	sealedToken, err := seal(s.Key, []byte(in.Token))
	if err != nil {
		return Integration{}, err
	}
	sealedSecret, err := seal(s.Key, []byte(secret))
	if err != nil {
		return Integration{}, err
	}
	encoded, _ := json.Marshal(caps)
	item := Integration{
		ID: uuid.New(), OrganizationID: orgID, Provider: in.Provider, Name: in.Name,
		BaseURL: base.String(), Status: "active", Capabilities: caps, WebhookSecret: secret,
	}
	now := s.now()
	item.CreatedAt = now
	err = s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO git_integrations (id, organization_id, created_by, provider, name, base_url, ca_pem, status, capabilities, webhook_secret, key_id, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, 'active', $8::jsonb, $9, $10, $11, $11)`,
			item.ID, orgID, actor, in.Provider, in.Name, item.BaseURL, in.CAPEM, string(encoded), sealedSecret, keyID(s.Key), now); err != nil {
			if strings.Contains(err.Error(), "unique") {
				return ErrConflict
			}
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO git_credentials (integration_id, ciphertext, key_id, updated_at) VALUES ($1, $2, $3, $4)`, item.ID, sealedToken, keyID(s.Key), now); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "git.integration.create", item.ID.String(), requestID, now)
	})
	return item, err
}

// List returns connections in one organization. Tokens stay in the database.
func (s *Store) List(ctx context.Context, actor, orgID uuid.UUID) ([]Integration, error) {
	if err := s.requireReader(ctx, actor, orgID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT i.id, i.organization_id, i.provider, i.name, i.base_url, i.status, i.capabilities, i.created_at,
		       (SELECT count(*) FROM repositories r WHERE r.integration_id = i.id)
		FROM git_integrations i
		WHERE i.organization_id = $1
		ORDER BY i.created_at`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Integration{}
	for rows.Next() {
		item, err := scanIntegration(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// Test checks the stored token and refreshes capabilities. A removed token is unauthenticated.
func (s *Store) Test(ctx context.Context, actor, id uuid.UUID) (Integration, error) {
	conn, token, err := s.credential(ctx, actor, id, true)
	if err != nil {
		return Integration{}, err
	}
	defer clear(token)
	item, err := s.refresh(ctx, conn, string(token))
	return item, err
}

// Rotate replaces the token after the new one is accepted.
func (s *Store) Rotate(ctx context.Context, actor, id uuid.UUID, token, requestID string) error {
	if token == "" {
		return ErrInvalid
	}
	conn, _, err := s.credential(ctx, actor, id, true)
	if err != nil {
		return err
	}
	if conn.Status != "active" {
		return ErrConflict
	}
	if _, err := s.refresh(ctx, conn, token); err != nil {
		return err
	}
	sealed, err := seal(s.Key, []byte(token))
	if err != nil {
		return err
	}
	now := s.now()
	return s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE git_credentials SET ciphertext = $2, key_id = $3, updated_at = $4 WHERE integration_id = $1`, id, sealed, keyID(s.Key), now); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "git.integration.rotate", id.String(), requestID, now)
	})
}

// Disable revokes the stored token. Later provider calls fail.
func (s *Store) Disable(ctx context.Context, actor, id uuid.UUID, requestID string) error {
	conn, err := s.visible(ctx, actor, id, true)
	if err != nil {
		return err
	}
	now := s.now()
	return s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE git_integrations SET status = 'disabled', updated_at = $2 WHERE id = $1`, conn.ID, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM git_credentials WHERE integration_id = $1`, conn.ID); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "git.integration.disable", conn.ID.String(), requestID, now)
	})
}

// Repos lists the provider's repositories without importing them.
func (s *Store) Repos(ctx context.Context, actor, id uuid.UUID) ([]Repo, error) {
	conn, token, err := s.credential(ctx, actor, id, false)
	if err != nil {
		return nil, err
	}
	defer clear(token)
	if conn.Status != "active" {
		return nil, ErrUnauthenticated
	}
	base, client, err := s.remote(ctx, conn)
	if err != nil {
		return nil, err
	}
	return listRepos(ctx, client, base, string(token))
}

// Sync updates clone addresses of repositories that are already imported.
func (s *Store) Sync(ctx context.Context, actor, id uuid.UUID) ([]Repo, error) {
	repos, err := s.Repos(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	for _, repo := range repos {
		_, _ = s.Pool.Exec(ctx, `
			UPDATE repositories SET clone_url = $3, default_branch = $4
			WHERE integration_id = $1 AND external_id = $2`, id, repo.ExternalID, repo.CloneURL, repo.DefaultBranch)
	}
	return repos, nil
}

// Import attaches one remote repository to a project in the same organization.
func (s *Store) Import(ctx context.Context, actor, id, projectID uuid.UUID, externalID, requestID string) error {
	conn, err := s.visible(ctx, actor, id, false)
	if err != nil {
		return err
	}
	if conn.Status != "active" {
		return ErrUnauthenticated
	}
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if project.OrganizationID != conn.OrganizationID || !identity.CanWriteProject(project.Role, project.Role) {
		if project.OrganizationID != conn.OrganizationID {
			return ErrNotFound
		}
		return identity.ErrForbidden
	}
	repos, err := s.Repos(ctx, actor, id)
	if err != nil {
		return err
	}
	var match *Repo
	for i := range repos {
		if repos[i].ExternalID == externalID {
			match = &repos[i]
			break
		}
	}
	if match == nil {
		return ErrNotFound
	}
	if _, err := authorizeURL(ctx, match.CloneURL, s.Allow); err != nil {
		return err
	}
	now := s.now()
	return s.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO repositories (id, integration_id, project_id, external_id, owner, name, clone_url, default_branch, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			uuid.New(), id, projectID, match.ExternalID, match.Owner, match.Name, match.CloneURL, match.DefaultBranch, now)
		if err != nil {
			if strings.Contains(err.Error(), "unique") {
				return ErrConflict
			}
			return err
		}
		return s.audit(ctx, tx, actor, "git.repository.import", projectID.String(), requestID, now)
	})
}

// Deliveries lists accepted webhook receipts for one connection.
func (s *Store) Deliveries(ctx context.Context, actor, id uuid.UUID) ([]Delivery, error) {
	if _, err := s.visible(ctx, actor, id, false); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, delivery_id, event, detail, pipeline_id, created_at
		FROM webhook_deliveries WHERE integration_id = $1 ORDER BY created_at DESC LIMIT 100`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Delivery{}
	for rows.Next() {
		var item Delivery
		if err := rows.Scan(&item.ID, &item.DeliveryID, &item.Event, &item.Detail, &item.PipelineID, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// Receive verifies a provider signature and starts at most one pipeline for a delivery.
func (s *Store) Receive(ctx context.Context, id uuid.UUID, event, deliveryID, signature string, body []byte) error {
	if err := s.ready(); err != nil {
		return err
	}
	if s.Engine == nil || event == "" || len(event) > 64 || !deliveryOK(deliveryID) || len(body) == 0 || len(body) > maxBody {
		return ErrInvalid
	}
	conn, secret, err := s.webhookSecret(ctx, id)
	if err != nil {
		return err
	}
	if conn.Status != "active" {
		return ErrConflict
	}
	if !validSignature(body, secret, signature) {
		return ErrUnauthenticated
	}
	detail := "ignored"
	var projectID *uuid.UUID
	var meta engine.RunMeta
	if event == "push" {
		detail, projectID, meta, err = s.plan(ctx, conn, body)
		if err != nil {
			return err
		}
	}
	inserted, err := s.record(ctx, id, deliveryID, event, detail, nil)
	if err != nil || !inserted {
		if err == nil {
			return ErrDuplicate
		}
		return err
	}
	if projectID == nil {
		return nil
	}
	run, _, err := s.Engine.CreateRun(ctx, conn.CreatedBy, *projectID, deliveryID, "webhook", meta)
	if err != nil {
		_, _ = s.Pool.Exec(ctx, `DELETE FROM webhook_deliveries WHERE integration_id = $1 AND delivery_id = $2`, id, deliveryID)
		return err
	}
	_, err = s.Pool.Exec(ctx, `UPDATE webhook_deliveries SET detail = 'started', pipeline_id = $3 WHERE integration_id = $1 AND delivery_id = $2`, id, deliveryID, run.ID)
	return err
}

// Publish posts the pipeline state to the linked commit. A missing link is ignored.
func (s *Store) Publish(ctx context.Context, pipelineID uuid.UUID) {
	if err := s.ready(); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	var projectID uuid.UUID
	var sha, status string
	if err := s.Pool.QueryRow(ctx, `SELECT project_id, sha, status FROM pipeline_runs WHERE id = $1`, pipelineID).Scan(&projectID, &sha, &status); err != nil || !exactSHA(sha) {
		return
	}
	var owner, name, base, ca string
	var ciphertext []byte
	err := s.Pool.QueryRow(ctx, `
		SELECT r.owner, r.name, i.base_url, i.ca_pem, c.ciphertext
		FROM repositories r
		JOIN git_integrations i ON i.id = r.integration_id
		JOIN git_credentials c ON c.integration_id = i.id
		WHERE r.project_id = $1 AND i.status = 'active'`, projectID).Scan(&owner, &name, &base, &ca, &ciphertext)
	if err != nil {
		return
	}
	token, err := open(s.Key, ciphertext)
	if err != nil {
		return
	}
	defer clear(token)
	parsed, err := authorizeURL(ctx, base, s.Allow)
	if err != nil {
		return
	}
	client, err := newClient(s.Allow, ca)
	if err != nil {
		return
	}
	target := ""
	if s.PublicURL != "" {
		target = strings.TrimRight(s.PublicURL, "/") + "/pipelines/" + pipelineID.String()
	}
	_ = postStatus(ctx, client, parsed, string(token), owner, name, sha, statusState(status), target, "pipeline "+status)
}

func (s *Store) plan(ctx context.Context, conn connection, body []byte) (string, *uuid.UUID, engine.RunMeta, error) {
	var payload struct {
		After  string `json:"after"`
		Ref    string `json:"ref"`
		Sender struct {
			Login string `json:"login"`
		} `json:"sender"`
		Repository struct {
			ID int64 `json:"id"`
		} `json:"repository"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || payload.Repository.ID == 0 {
		return "", nil, engine.RunMeta{}, ErrInvalid
	}
	if strings.Trim(payload.After, "0") == "" && len(payload.After) == 40 {
		return "deleted", nil, engine.RunMeta{}, nil
	}
	if !exactSHA(payload.After) {
		return "", nil, engine.RunMeta{}, ErrInvalid
	}
	var projectID uuid.UUID
	var cloneURL string
	err := s.Pool.QueryRow(ctx, `
		SELECT project_id, clone_url FROM repositories
		WHERE integration_id = $1 AND external_id = $2 AND project_id IS NOT NULL`,
		conn.ID, strconv.FormatInt(payload.Repository.ID, 10)).Scan(&projectID, &cloneURL)
	if errors.Is(err, pgx.ErrNoRows) {
		return "unlinked", nil, engine.RunMeta{}, nil
	}
	if err != nil {
		return "", nil, engine.RunMeta{}, err
	}
	meta := engine.RunMeta{SHA: payload.After, Repository: cloneURL, Trigger: "webhook"}
	if (strings.HasPrefix(payload.Ref, "refs/heads/") || strings.HasPrefix(payload.Ref, "refs/tags/")) && len(payload.Ref) <= 1024 {
		meta.Ref = payload.Ref
	}
	if len(payload.Sender.Login) <= 128 {
		meta.Initiator = payload.Sender.Login
	}
	return "accepted", &projectID, meta, nil
}

func (s *Store) record(ctx context.Context, id uuid.UUID, deliveryID, event, detail string, pipeline *uuid.UUID) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `
		INSERT INTO webhook_deliveries (id, integration_id, delivery_id, event, detail, pipeline_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (integration_id, delivery_id) DO NOTHING`,
		uuid.New(), id, deliveryID, event, detail, pipeline, s.now())
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func validSignature(body []byte, secret, header string) bool {
	got, err := hex.DecodeString(strings.TrimSpace(header))
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}

func deliveryOK(id string) bool {
	if len(id) < 1 || len(id) > 128 {
		return false
	}
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.' || r == '_' || r == '-':
		default:
			return false
		}
	}
	return true
}

func (s *Store) refresh(ctx context.Context, conn connection, token string) (Integration, error) {
	base, client, err := s.remote(ctx, conn)
	if err != nil {
		return Integration{}, err
	}
	caps, err := probe(ctx, client, base, token)
	if err != nil {
		return Integration{}, err
	}
	encoded, _ := json.Marshal(caps)
	if _, err := s.Pool.Exec(ctx, `UPDATE git_integrations SET capabilities = $2::jsonb, updated_at = $3 WHERE id = $1`, conn.ID, string(encoded), s.now()); err != nil {
		return Integration{}, err
	}
	conn.Capabilities = caps
	return conn.Integration, nil
}

func (s *Store) remote(ctx context.Context, conn connection) (*url.URL, *http.Client, error) {
	base, err := authorizeURL(ctx, conn.BaseURL, s.Allow)
	if err != nil {
		return nil, nil, err
	}
	client, err := newClient(s.Allow, conn.CAPEM)
	if err != nil {
		return nil, nil, err
	}
	return base, client, nil
}

func (s *Store) credential(ctx context.Context, actor, id uuid.UUID, admin bool) (connection, []byte, error) {
	if err := s.ready(); err != nil {
		return connection{}, nil, err
	}
	conn, err := s.visible(ctx, actor, id, admin)
	if err != nil {
		return connection{}, nil, err
	}
	var ciphertext []byte
	err = s.Pool.QueryRow(ctx, `SELECT ciphertext FROM git_credentials WHERE integration_id = $1`, id).Scan(&ciphertext)
	if errors.Is(err, pgx.ErrNoRows) {
		return connection{}, nil, ErrUnauthenticated
	}
	if err != nil {
		return connection{}, nil, err
	}
	token, err := open(s.Key, ciphertext)
	if err != nil {
		return connection{}, nil, err
	}
	return conn, token, nil
}

func (s *Store) webhookSecret(ctx context.Context, id uuid.UUID) (connection, string, error) {
	var conn connection
	var capabilities []byte
	var sealed []byte
	err := s.Pool.QueryRow(ctx, `
		SELECT id, organization_id, created_by, provider, name, base_url, ca_pem, status, capabilities, webhook_secret, created_at
		FROM git_integrations WHERE id = $1`, id).Scan(
		&conn.ID, &conn.OrganizationID, &conn.CreatedBy, &conn.Provider, &conn.Name, &conn.BaseURL, &conn.CAPEM, &conn.Status, &capabilities, &sealed, &conn.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return connection{}, "", ErrNotFound
	}
	if err != nil {
		return connection{}, "", err
	}
	conn.Capabilities = decodeCaps(capabilities)
	plain, err := open(s.Key, sealed)
	if err != nil {
		return connection{}, "", err
	}
	return conn, string(plain), nil
}

func (s *Store) visible(ctx context.Context, actor, id uuid.UUID, admin bool) (connection, error) {
	var conn connection
	var capabilities []byte
	err := s.Pool.QueryRow(ctx, `
		SELECT id, organization_id, created_by, provider, name, base_url, ca_pem, status, capabilities, created_at
		FROM git_integrations WHERE id = $1`, id).Scan(
		&conn.ID, &conn.OrganizationID, &conn.CreatedBy, &conn.Provider, &conn.Name, &conn.BaseURL, &conn.CAPEM, &conn.Status, &capabilities, &conn.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return connection{}, ErrNotFound
	}
	if err != nil {
		return connection{}, err
	}
	conn.Capabilities = decodeCaps(capabilities)
	if admin {
		if err := s.requireAdmin(ctx, actor, conn.OrganizationID); err != nil {
			return connection{}, err
		}
	} else if err := s.requireReader(ctx, actor, conn.OrganizationID); err != nil {
		return connection{}, err
	}
	return conn, nil
}

func (s *Store) requireAdmin(ctx context.Context, actor, orgID uuid.UUID) error {
	role, err := s.role(ctx, actor, orgID)
	if err != nil {
		return err
	}
	if !identity.CanManageOrgMembers(role) {
		return identity.ErrForbidden
	}
	return nil
}

func (s *Store) requireReader(ctx context.Context, actor, orgID uuid.UUID) error {
	if _, err := s.role(ctx, actor, orgID); err != nil {
		return err
	}
	return nil
}

func (s *Store) role(ctx context.Context, actor, orgID uuid.UUID) (string, error) {
	var role string
	err := s.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE organization_id = $1 AND user_id = $2`, orgID, actor).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return role, err
}

func scanIntegration(row pgx.Row) (Integration, error) {
	var item Integration
	var capabilities []byte
	err := row.Scan(&item.ID, &item.OrganizationID, &item.Provider, &item.Name, &item.BaseURL, &item.Status, &capabilities, &item.CreatedAt, &item.RepoCount)
	item.Capabilities = decodeCaps(capabilities)
	return item, err
}

func decodeCaps(raw []byte) []string {
	caps := []string{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &caps)
	}
	if caps == nil {
		caps = []string{}
	}
	return caps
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

func (s *Store) audit(ctx context.Context, tx pgx.Tx, actor uuid.UUID, action, target, requestID string, now time.Time) error {
	_, err := tx.Exec(ctx, `INSERT INTO audit_events (id, actor_id, action, target, result, request_id, created_at) VALUES ($1, $2, $3, $4, 'ok', $5, $6)`, uuid.New(), actor, action, target, requestID, now)
	return err
}
