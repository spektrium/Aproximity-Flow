package git

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/identity"
)

// Store owns Git connections, imported repositories, and webhook deliveries.
type Store struct {
	publication [32]sync.Mutex
	hooks       [32]sync.Mutex
	Pool        *pgxpool.Pool
	Accounts    *identity.Service
	Engine      *engine.Store
	Documents   *compiler.Store
	// ManagedOnly explicitly disables Git document discovery for legacy installations.
	ManagedOnly bool
	Key         []byte
	Allow       []string
	PublicURL   string
	Now         func() time.Time
}

// Integration is a public connection. The token is never included.
type Integration struct {
	ID              uuid.UUID  `json:"id"`
	OrganizationID  uuid.UUID  `json:"organization_id"`
	Provider        string     `json:"provider"`
	Name            string     `json:"name"`
	BaseURL         string     `json:"base_url"`
	Status          string     `json:"status"`
	AuthType        string     `json:"auth_type"`
	Capabilities    []string   `json:"capabilities"`
	RepoCount       int        `json:"repo_count"`
	CreatedAt       time.Time  `json:"created_at"`
	LastSyncAt      *time.Time `json:"last_sync_at,omitempty"`
	LastSuccessAt   *time.Time `json:"last_success_at,omitempty"`
	LastError       string     `json:"last_error,omitempty"`
	ProviderVersion string     `json:"provider_version,omitempty"`
	Identity        string     `json:"identity,omitempty"`
	WebhookURL      string     `json:"webhook_url,omitempty"`
	WebhookSecret   string     `json:"webhook_secret,omitempty"`
}

// Connect is the secret material for a new connection.
type Connect struct {
	Provider string
	AuthType string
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
	if !providerOK(in.Provider) || !authTypeOK(in.AuthType) || !nameOK(in.Name) || in.Token == "" || len(in.CAPEM) > 16<<10 {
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
	info, err := probeProvider(ctx, client, in.Provider, base, in.Token)
	if err != nil {
		return Integration{}, err
	}
	caps := info.Capabilities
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
	now := s.now()
	item := Integration{
		ID: uuid.New(), OrganizationID: orgID, Provider: in.Provider, Name: in.Name,
		BaseURL: base.String(), Status: "active", AuthType: normalizeAuth(in.AuthType), Capabilities: caps, WebhookSecret: secret,
		ProviderVersion: info.Version, Identity: info.Login, LastSuccessAt: &now,
	}
	item.CreatedAt = now
	err = s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO git_integrations (id, organization_id, created_by, provider, name, base_url, ca_pem, status, capabilities, webhook_secret, key_id, created_at, updated_at, auth_type, provider_version, identity_login, last_success_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, 'active', $8::jsonb, $9, $10, $11, $11, $12, $13, $14, $11)`,
			item.ID, orgID, actor, in.Provider, in.Name, item.BaseURL, in.CAPEM, string(encoded), sealedSecret, keyID(s.Key), now, item.AuthType, info.Version, info.Login); err != nil {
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
		       (SELECT count(*) FROM repositories r WHERE r.integration_id = i.id AND r.project_id IS NOT NULL),
		       i.auth_type, i.last_sync_at, i.last_success_at, i.last_error, i.provider_version, i.identity_login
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
		if tag, err := tx.Exec(ctx, `UPDATE git_integrations SET updated_at=$2 WHERE id=$1 AND status='active'`, id, now); err != nil {
			return err
		} else if tag.RowsAffected() != 1 {
			return ErrConflict
		}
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
// The catalog uses the integration credential, so only an organization admin can read it.
func (s *Store) Repos(ctx context.Context, actor, id uuid.UUID) ([]Repo, error) {
	conn, token, err := s.credential(ctx, actor, id, true)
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
	repos, err := listProviderRepos(ctx, client, conn.Provider, base, string(token))
	if err != nil {
		return nil, err
	}
	return s.markImported(ctx, id, repos)
}

// A catalog is scoped to a single integration version. xmin is only compared
// across this bounded request, never persisted or used for ordering.
type repoCatalog struct {
	conn    connection
	version string
	repos   []Repo
	byID    map[string]Repo
}

func (s *Store) catalog(ctx context.Context, actor, id uuid.UUID) (*repoCatalog, error) {
	conn, err := s.visible(ctx, actor, id, true)
	if err != nil {
		return nil, err
	}
	if conn.Status != "active" {
		return nil, ErrUnauthenticated
	}
	c := &repoCatalog{conn: conn, byID: map[string]Repo{}}
	if err = s.Pool.QueryRow(ctx, `SELECT xmin::text FROM git_integrations WHERE id=$1 AND status='active'`, id).Scan(&c.version); err != nil {
		return nil, err
	}
	c.repos, err = s.Repos(ctx, actor, id)
	if err != nil {
		_, noteErr := s.Pool.Exec(ctx, `UPDATE git_integrations SET last_error='repository_list',updated_at=$2 WHERE id=$1 AND xmin::text=$3 AND status='active'`, id, s.now(), c.version)
		return nil, errors.Join(err, noteErr)
	}
	for _, repo := range c.repos {
		c.byID[repo.ExternalID] = repo
	}
	return c, nil
}

func (c *repoCatalog) lock(ctx context.Context, tx pgx.Tx) error {
	var version string
	err := tx.QueryRow(ctx, `SELECT xmin::text FROM git_integrations WHERE id=$1 AND status='active' FOR UPDATE`, c.conn.ID).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && version != c.version {
		return ErrConflict
	}
	return err
}

// Sync updates only known bindings. Visibility loss is not evidence of deletion.
func (s *Store) Sync(ctx context.Context, actor, id uuid.UUID) ([]Repo, error) {
	c, err := s.catalog(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	now := s.now()
	err = s.tx(ctx, func(tx pgx.Tx) error {
		if err := c.lock(ctx, tx); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT external_id FROM repositories WHERE integration_id=$1 AND project_id IS NOT NULL AND removed_at IS NULL FOR UPDATE`, id)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, external := range ids {
			if _, ok := c.byID[external]; !ok {
				return ErrUnavailable
			}
		}
		for _, repo := range c.repos {
			if !repo.Imported {
				continue
			}
			if _, err := tx.Exec(ctx, `
 UPDATE repositories SET clone_url=$3,default_branch=$4,owner=$5,name=$6,full_name=$7,private=$8,archived=$9,html_url=$10,removed_at=NULL,updated_at=$11
 WHERE integration_id=$1 AND external_id=$2`, id, repo.ExternalID, repo.CloneURL, repo.DefaultBranch, repo.Owner, repo.Name, repo.FullName, repo.Private, repo.Archived, repo.HTMLURL, now); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE git_integrations SET last_sync_at=$2,last_error='',updated_at=$2 WHERE id=$1`, id, now)
		return err
	})
	if err != nil {
		if !errors.Is(err, ErrConflict) {
			_, noteErr := s.Pool.Exec(ctx, `UPDATE git_integrations SET last_error='sync_incomplete',updated_at=$2 WHERE id=$1 AND xmin::text=$3 AND status='active'`, id, now, c.version)
			if noteErr != nil {
				return nil, errors.Join(err, noteErr)
			}
		}
		return nil, err
	}
	return c.repos, nil
}

// Import binds one remote repository to a project. Repeating the same pair updates metadata and does not create a second row.
func (s *Store) Import(ctx context.Context, actor, id, projectID uuid.UUID, externalID, requestID string, createProject bool) error {
	c, err := s.catalog(ctx, actor, id)
	if err != nil {
		return err
	}
	return s.importRepo(ctx, actor, c, projectID, externalID, requestID, createProject)
}

func (s *Store) importRepo(ctx context.Context, actor uuid.UUID, c *repoCatalog, projectID uuid.UUID, externalID, requestID string, createProject bool) error {
	id := c.conn.ID
	match, ok := c.byID[externalID]
	if !ok {
		return ErrNotFound
	}
	if _, err := authorizeURL(ctx, match.CloneURL, s.Allow); err != nil {
		return err
	}
	if !createProject {
		project, err := s.Accounts.GetProject(ctx, actor, projectID)
		if err != nil {
			return err
		}
		if project.OrganizationID != c.conn.OrganizationID {
			return ErrNotFound
		}
		if !project.Allows(identity.PermPipelineWrite) {
			return identity.ErrForbidden
		}
	}
	var changed bool
	var next string
	now := s.now()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := c.lock(ctx, tx); err != nil {
			return err
		}
		var existing, reserved *uuid.UUID
		err := tx.QueryRow(ctx, `SELECT project_id,reserved_project_id FROM repositories WHERE integration_id=$1 AND external_id=$2 FOR UPDATE`, id, externalID).Scan(&existing, &reserved)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if reserved != nil {
			return ErrConflict
		}
		if existing != nil {
			if !createProject && *existing != projectID {
				return ErrConflict
			}
			projectID = *existing
		} else if createProject {
			project, err := s.Accounts.CreateProjectTx(ctx, tx, actor, c.conn.OrganizationID, match.Name, requestID)
			if errors.Is(err, identity.ErrConflict) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
			projectID = project.ID
		}
		changed = existing == nil
		_, err = tx.Exec(ctx, `
 INSERT INTO repositories (id,integration_id,project_id,external_id,owner,name,clone_url,default_branch,created_at,private,archived,html_url,full_name,binding,updated_at)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,'integration',$9)
 ON CONFLICT (integration_id,external_id) DO UPDATE SET project_id=excluded.project_id,owner=excluded.owner,name=excluded.name,clone_url=excluded.clone_url,
 default_branch=excluded.default_branch,private=excluded.private,archived=excluded.archived,html_url=excluded.html_url,full_name=excluded.full_name,removed_at=NULL,updated_at=excluded.updated_at`,
			uuid.New(), id, projectID, match.ExternalID, match.Owner, match.Name, match.CloneURL, match.DefaultBranch, now, match.Private, match.Archived, match.HTMLURL, match.FullName)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return ErrConflict
			}
			return err
		}
		if err := tx.QueryRow(ctx, `UPDATE git_integrations SET updated_at=$2 WHERE id=$1 RETURNING xmin::text`, id, now).Scan(&next); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "git.repository.import", projectID.String(), requestID, now)
	})
	if err != nil {
		return err
	}
	c.version = next
	if changed {
		s.notePipeline(ctx, actor, id, &match)
		s.ensureHook(ctx, id, &match)
	}
	return nil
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
	return s.receive(ctx, id, nil, event, deliveryID, signature, body)
}

func (s *Store) receive(ctx context.Context, id uuid.UUID, epoch *uuid.UUID, event, deliveryID, signature string, body []byte) error {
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
	if epoch != nil {
		secret = epochSecret(secret, *epoch)
	}
	if !validSignature(body, secret, signature) {
		return ErrUnauthenticated
	}
	detail := "ignored"
	var projectID *uuid.UUID
	var meta engine.RunMeta
	if event == "push" {
		detail, projectID, meta, err = s.plan(ctx, conn, body, epoch)
		if err != nil {
			return err
		}
	}
	if projectID == nil {
		inserted, err := s.record(ctx, id, deliveryID, event, detail, nil)
		if err == nil && !inserted {
			return ErrDuplicate
		}
		return err
	}
	err = s.dispatchPush(ctx, conn, *projectID, deliveryID, meta)
	if errors.Is(err, engine.ErrDeliverySeen) {
		return ErrDuplicate
	}
	return err
}

func (s *Store) dispatchPush(ctx context.Context, conn connection, projectID uuid.UUID, deliveryID string, meta engine.RunMeta) error {
	if !exactSHA(meta.SHA) || (s.Documents == nil && !s.ManagedOnly) {
		return ErrInvalid
	}
	ctx = engine.WithGitSource(ctx, meta.GitSource)
	var files []PipelineFile
	var err error
	if !s.ManagedOnly {
		files, err = s.ListPipelineFiles(ctx, projectID, meta.SHA)
		if err != nil {
			return err
		}
	}
	var diff compiler.Diff
	if len(meta.Diff) > 0 {
		if err := json.Unmarshal(meta.Diff, &diff); err != nil {
			return err
		}
	}
	if len(files) == 0 {
		// Only the explicitly saved managed root may run in a managed-only
		// project. Missing Git paths are never permission to switch plans.
		err = s.Pool.QueryRow(ctx, `SELECT d.id,d.snapshot_id FROM pipeline_definitions d WHERE d.project_id=$1
 AND d.source_kind='managed' AND d.path='.flow.yaml' AND d.enabled AND NOT d.missing AND d.snapshot_id IS NOT NULL
 AND NOT EXISTS (SELECT FROM pipeline_definitions WHERE project_id=$1 AND source_kind='git')`, projectID).Scan(&meta.DefinitionID, &meta.SnapshotID)
		if err == nil {
			_, err = s.Engine.CreateWebhookRun(ctx, conn.CreatedBy, projectID, conn.ID, deliveryID, meta)
			return err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		inserted, err := s.record(ctx, conn.ID, deliveryID, "push", "no_document", nil)
		if err == nil && !inserted {
			return engine.ErrDeliverySeen
		}
		return err
	}
	var starts []engine.RunMeta
	filtered := ""
	invalidDocument := false
	for _, file := range files {
		var id uuid.UUID
		var enabled bool
		err := s.Pool.QueryRow(ctx, "SELECT id,enabled FROM pipeline_definitions WHERE project_id=$1 AND source_kind='git' AND path=$2", projectID, file.Path).Scan(&id, &enabled)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err == nil && !enabled {
			filtered = "disabled"
			continue
		}
		doc, err := s.Documents.CompileExecution(ctx, conn.CreatedBy, projectID, file.Path, file.Source)
		if err != nil {
			var invalid *compiler.Invalid
			if !errors.As(err, &invalid) {
				return err
			}
			invalidDocument = true
			continue
		}
		snapshot := doc.Snapshot
		if reason := compiler.AdmitDelivery(snapshot, meta.Ref, diff).Reason; reason != "" {
			if filtered == "" || reason == "path_filter_unavailable" || (reason == "path_filtered" && filtered != "path_filter_unavailable") {
				filtered = reason
			}
			continue
		}
		next := meta
		next.Document = doc
		next.DefinitionID = id
		starts = append(starts, next)
	}
	if len(starts) == 0 {
		detail := "manual_only"
		if invalidDocument {
			detail = "invalid_document"
		} else if filtered != "" {
			detail = filtered
		}
		inserted, err := s.record(ctx, conn.ID, deliveryID, "push", detail, nil)
		if err == nil && !inserted {
			return engine.ErrDeliverySeen
		}
		return err
	}
	_, err = s.Engine.CreateWebhookRun(ctx, conn.CreatedBy, projectID, conn.ID, deliveryID, starts[0])
	seen := errors.Is(err, engine.ErrDeliverySeen)
	if err != nil && !seen {
		return err
	}
	if seen && len(starts) > 1 {
		// If discovery or the path decision changed since the first delivery,
		// do not create additional runs off a different primary document.
		var primaryMatches bool
		err := s.Pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM webhook_deliveries w JOIN pipeline_runs r ON r.id = w.pipeline_id
				WHERE w.integration_id = $1 AND w.delivery_id = $2 AND r.project_id = $3
				  AND r.definition_id = $4 AND r.sha = $5
			)`, conn.ID, deliveryID, projectID, starts[0].DefinitionID, meta.SHA).Scan(&primaryMatches)
		if err != nil {
			return err
		}
		if !primaryMatches {
			return engine.ErrDeliverySeen
		}
	}
	createdExtra := false
	for _, extra := range starts[1:] {
		created, err := s.Engine.CreateWebhookDocumentRun(ctx, conn.CreatedBy, projectID, conn.ID, deliveryID, extra)
		if err != nil {
			return err
		}
		createdExtra = createdExtra || created
	}
	if seen && !createdExtra {
		return engine.ErrDeliverySeen
	}
	return nil
}

// Publish posts the pipeline state to the linked commit. A missing link is ignored.
func (s *Store) Publish(ctx context.Context, pipelineID uuid.UUID) {
	if err := s.ready(); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	// Read the current state after serialization, including for a late callback.
	lock := &s.publication[pipelineID[0]%32]
	lock.Lock()
	defer lock.Unlock()
	var sha, status, definition string
	if err := s.Pool.QueryRow(ctx, `SELECT sha,status,coalesce(definition_id::text,'') FROM pipeline_runs WHERE id=$1`, pipelineID).Scan(&sha, &status, &definition); err != nil || !exactSHA(sha) {
		return
	}
	remote, owner, name, token, _, err := s.runRemote(ctx, pipelineID)
	if err != nil {
		slog.Warn("git status skipped", "pipeline_id", pipelineID, "reason", "source_unavailable")
		return
	}
	target := ""
	if s.PublicURL != "" {
		target = strings.TrimRight(s.PublicURL, "/") + "/pipelines/" + pipelineID.String()
	}
	label := "aproximity/pipeline"
	if definition != "" {
		label += "/" + definition
	}
	if err := postProviderStatus(ctx, remote.client, remote.provider, remote.base, token, owner, name, sha, statusState(status), target, "pipeline "+status, label); err != nil {
		slog.Warn("git status failed", "pipeline_id", pipelineID, "reason", importCode(err))
	}
}

func (s *Store) plan(ctx context.Context, conn connection, body []byte, epoch *uuid.UUID) (string, *uuid.UUID, engine.RunMeta, error) {
	var payload struct {
		After      string `json:"after"`
		Before     string `json:"before"`
		Ref        string `json:"ref"`
		HeadCommit *struct {
			ID string `json:"id"`
		} `json:"head_commit"`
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
	// A deleted ref has a zero after SHA. It is recorded and does not start a release.
	if zeroSHA(payload.After) {
		return "deleted", nil, engine.RunMeta{}, nil
	}
	if !exactSHA(payload.After) {
		return "", nil, engine.RunMeta{}, ErrInvalid
	}
	var projectID uuid.UUID
	var cloneURL, owner, name, source, branch string
	var archived bool
	var removed *time.Time
	err := s.Pool.QueryRow(ctx, `
		SELECT project_id, clone_url, owner, name, archived, removed_at, default_branch, `+engine.SourceSQL+` FROM repositories r
		WHERE integration_id = $1 AND external_id = $2 AND project_id IS NOT NULL AND source_epoch IS NOT DISTINCT FROM $3::uuid`,
		conn.ID, strconv.FormatInt(payload.Repository.ID, 10), epoch).Scan(&projectID, &cloneURL, &owner, &name, &archived, &removed, &branch, &source)
	if err == nil && (archived || removed != nil) {
		detail := "archived"
		if removed != nil {
			detail = "removed"
		}
		return detail, nil, engine.RunMeta{}, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "unlinked", nil, engine.RunMeta{}, nil
	}
	if err != nil {
		return "", nil, engine.RunMeta{}, err
	}
	meta := engine.RunMeta{
		GitSource: source, SHA: payload.After, Repository: cloneURL, Trigger: "webhook", Verified: true,
		Provider: conn.Provider, RepositoryName: owner + "/" + name, DefaultBranch: branch,
	}
	if exactSHA(payload.Before) {
		meta.BeforeSHA = strings.ToLower(payload.Before)
	}
	if _, _, ok := splitGitRef(payload.Ref); !ok || len(payload.Ref) > 1024 {
		return "", nil, engine.RunMeta{}, ErrInvalid
	}
	meta.Ref = payload.Ref
	if strings.HasPrefix(meta.Ref, "refs/tags/") {
		// A non-zero before means the tag already pointed somewhere else. Production stays closed.
		if meta.BeforeSHA != "" {
			meta.TagMoved = true
		}
		resolved := ""
		if sha, err := s.commitForTag(ctx, conn, owner, name, meta.Ref); err == nil {
			resolved = sha
		}
		head, headPresent := "", false
		if payload.HeadCommit != nil {
			head, headPresent = payload.HeadCommit.ID, true
		}
		pin := pinTagCommit(payload.After, head, resolved, headPresent)
		if pin.Unresolved {
			return "tag_unresolved", nil, engine.RunMeta{}, nil
		}
		meta.SHA = pin.SHA
		if pin.Raced {
			meta.TagMoved = true
		}
	}
	if len(payload.Sender.Login) <= 128 {
		meta.Initiator = payload.Sender.Login
	}
	if strings.HasPrefix(meta.Ref, "refs/heads/") {
		diffCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		meta.Diff = encodeDiff(s.compareDiff(diffCtx, conn, owner, name, payload.Before, payload.After))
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
		_ = s.noteError(ctx, conn.ID, "connection")
		return Integration{}, err
	}
	info, err := probeProvider(ctx, client, conn.Provider, base, token)
	if err != nil {
		_ = s.noteError(ctx, conn.ID, "authentication")
		return Integration{}, err
	}
	encoded, _ := json.Marshal(info.Capabilities)
	now := s.now()
	if _, err := s.Pool.Exec(ctx, `
		UPDATE git_integrations
		SET capabilities = $2::jsonb, provider_version = $3, identity_login = $4, last_success_at = $5, last_error = '', updated_at = $5
		WHERE id = $1`, conn.ID, string(encoded), info.Version, info.Login, now); err != nil {
		return Integration{}, err
	}
	conn.Capabilities = info.Capabilities
	conn.ProviderVersion = info.Version
	conn.Identity = info.Login
	conn.LastSuccessAt = &now
	conn.LastError = ""
	return conn.Integration, nil
}

func (s *Store) noteError(ctx context.Context, id uuid.UUID, detail string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE git_integrations SET last_error = $2, updated_at = $3 WHERE id = $1`, id, detail, s.now())
	return err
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
	err := row.Scan(&item.ID, &item.OrganizationID, &item.Provider, &item.Name, &item.BaseURL, &item.Status, &capabilities, &item.CreatedAt, &item.RepoCount,
		&item.AuthType, &item.LastSyncAt, &item.LastSuccessAt, &item.LastError, &item.ProviderVersion, &item.Identity)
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
