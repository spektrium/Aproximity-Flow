package git

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/identity"
)

// RepoQuery filters a provider catalog. The provider list is already limited to the integration credential.
type RepoQuery struct {
	Q          string
	Page       int
	PerPage    int
	Org        string
	Visibility string
	Archived   string
}

// RepoPage is one page of a provider catalog.
type RepoPage struct {
	Items   []Repo `json:"items"`
	Page    int    `json:"page"`
	PerPage int    `json:"per_page"`
	Total   int    `json:"total"`
}

// Binding is an imported or manually connected repository.
type Binding struct {
	epoch             string
	Reserved          bool       `json:"reserved,omitempty"`
	ReturnIntegration string     `json:"return_integration_id,omitempty"`
	ReturnExternal    string     `json:"return_external_id,omitempty"`
	WebhookURL        string     `json:"webhook_url,omitempty"`
	ID                uuid.UUID  `json:"id"`
	ProjectID         *uuid.UUID `json:"project_id,omitempty"`
	ExternalID        string     `json:"external_id"`
	Owner             string     `json:"owner"`
	Name              string     `json:"name"`
	FullName          string     `json:"full_name,omitempty"`
	CloneURL          string     `json:"clone_url"`
	DefaultBranch     string     `json:"default_branch"`
	Private           bool       `json:"private"`
	Archived          bool       `json:"archived"`
	Binding           string     `json:"binding"`
	PipelinePath      string     `json:"pipeline_path,omitempty"`
	HookStatus        string     `json:"hook_status,omitempty"`
	HookError         string     `json:"hook_error,omitempty"`
	RemovedAt         *time.Time `json:"removed_at,omitempty"`
}

// ManualResult describes a repository connected without a provider integration.
type ManualResult struct {
	Binding     Binding  `json:"binding"`
	Limitations []string `json:"limitations"`
}

func (s *Store) markImported(ctx context.Context, id uuid.UUID, repos []Repo) ([]Repo, error) {
	rows, err := s.Pool.Query(ctx, `SELECT external_id FROM repositories WHERE integration_id = $1 AND project_id IS NOT NULL`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	known := map[string]struct{}{}
	for rows.Next() {
		var external string
		if err := rows.Scan(&external); err != nil {
			return nil, err
		}
		known[external] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range repos {
		_, repos[i].Imported = known[repos[i].ExternalID]
	}
	if repos == nil {
		repos = []Repo{}
	}
	return repos, nil
}

// Search filters the provider catalog. It does not grant access beyond the integration admin.
func (s *Store) Search(ctx context.Context, actor, id uuid.UUID, query RepoQuery) (RepoPage, error) {
	repos, err := s.Repos(ctx, actor, id)
	if err != nil {
		return RepoPage{}, err
	}
	if query.PerPage <= 0 || query.PerPage > 100 {
		query.PerPage = 50
	}
	if query.Page <= 0 {
		query.Page = 1
	}
	needle := strings.ToLower(strings.TrimSpace(query.Q))
	filtered := make([]Repo, 0, len(repos))
	for _, repo := range repos {
		if query.Org != "" && !strings.EqualFold(repo.Owner, query.Org) {
			continue
		}
		switch query.Visibility {
		case "private":
			if !repo.Private {
				continue
			}
		case "public":
			if repo.Private {
				continue
			}
		case "":
		default:
			return RepoPage{}, ErrInvalid
		}
		switch query.Archived {
		case "true":
			if !repo.Archived {
				continue
			}
		case "false":
			if repo.Archived {
				continue
			}
		case "":
		default:
			return RepoPage{}, ErrInvalid
		}
		if needle != "" && !strings.Contains(strings.ToLower(repo.FullName+" "+repo.Name), needle) {
			continue
		}
		filtered = append(filtered, repo)
	}
	start := (query.Page - 1) * query.PerPage
	if start > len(filtered) {
		start = len(filtered)
	}
	end := start + query.PerPage
	if end > len(filtered) {
		end = len(filtered)
	}
	items := filtered[start:end]
	if items == nil {
		items = []Repo{}
	}
	return RepoPage{Items: items, Page: query.Page, PerPage: query.PerPage, Total: len(filtered)}, nil
}

// Get returns one connection without its token.
func (s *Store) Get(ctx context.Context, actor, id uuid.UUID) (Integration, error) {
	conn, err := s.visible(ctx, actor, id, false)
	if err != nil {
		return Integration{}, err
	}
	row := s.Pool.QueryRow(ctx, `
		SELECT i.id, i.organization_id, i.provider, i.name, i.base_url, i.status, i.capabilities, i.created_at,
		       (SELECT count(*) FROM repositories r WHERE r.integration_id = i.id AND r.project_id IS NOT NULL),
		       i.auth_type, i.last_sync_at, i.last_success_at, i.last_error, i.provider_version, i.identity_login
		FROM git_integrations i WHERE i.id = $1`, id)
	item, err := scanIntegration(row)
	if err != nil {
		return Integration{}, err
	}
	item.OrganizationID = conn.OrganizationID
	return item, nil
}

// Bindings lists repositories already stored for one integration.
func (s *Store) Bindings(ctx context.Context, actor, id uuid.UUID) ([]Binding, error) {
	if _, err := s.visible(ctx, actor, id, false); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT r.id, r.project_id, r.external_id, r.owner, r.name, r.full_name, r.clone_url, r.default_branch,
		       r.private, r.archived, r.binding, r.pipeline_path, r.removed_at,
		       coalesce(w.status, ''), coalesce(w.last_error, ''),
 r.reserved_project_id IS NOT NULL,coalesce(b.integration_id::text,''),coalesce(b.external_id,''),coalesce(r.source_epoch::text,'')
		FROM repositories r
		LEFT JOIN webhook_registrations w ON w.repository_id = r.id
 LEFT JOIN repositories b ON b.reserved_project_id=r.project_id
		WHERE r.integration_id = $1
		ORDER BY r.created_at`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items, err := scanBindings(rows)
	if err != nil {
		return nil, err
	}
	for i := range items {
		epoch := items[i].epoch
		if epoch != "" && items[i].ProjectID != nil && s.PublicURL != "" {
			items[i].WebhookURL = strings.TrimRight(s.PublicURL, "/") + "/hooks/" + id.String() + "/" + epoch
		}
	}
	return items, nil
}

// Orgs lists organizations the integration credential can see.
func (s *Store) Orgs(ctx context.Context, actor, id uuid.UUID) ([]string, error) {
	conn, token, err := s.credential(ctx, actor, id, true)
	if err != nil {
		return nil, err
	}
	defer clear(token)
	base, client, err := s.remote(ctx, conn)
	if err != nil {
		return nil, err
	}
	return listProviderOrgs(ctx, client, conn.Provider, base, string(token))
}

// Delete removes the Flow connection. Remote hooks created by Flow are removed when requested. The Git repository is not.
func (s *Store) Delete(ctx context.Context, actor, id uuid.UUID, webhooks bool, requestID string) error {
	conn, err := s.visible(ctx, actor, id, true)
	if err != nil {
		return err
	}
	if webhooks {
		if err := s.deleteHooks(ctx, conn); err != nil {
			return err
		}
	}
	now := s.now()
	return s.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM git_integrations WHERE id = $1`, conn.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrNotFound
		}
		return s.audit(ctx, tx, actor, "git.integration.delete", conn.ID.String(), requestID, now)
	})
}

// RotateWebhook replaces the integration webhook secret and updates hooks Flow created.
func (s *Store) RotateWebhook(ctx context.Context, actor, id uuid.UUID, requestID string) (string, error) {
	if _, err := s.visible(ctx, actor, id, true); err != nil {
		return "", err
	}
	if err := s.ready(); err != nil {
		return "", err
	}
	secret, err := randomSecret()
	if err != nil {
		return "", err
	}
	sealed, err := seal(s.Key, []byte(secret))
	if err != nil {
		return "", err
	}
	now := s.now()
	if err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE git_integrations SET webhook_secret = $2, key_id = $3, updated_at = $4 WHERE id = $1`, id, sealed, keyID(s.Key), now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE webhook_registrations SET status='error',last_error='rotation_pending',updated_at=$2 WHERE integration_id=$1`, id, now); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "git.webhook.rotate", id.String(), requestID, now)
	}); err != nil {
		return "", err
	}
	return secret, s.repairHooks(ctx, id, true)
}

// RepairHooks recreates missing webhooks for imported repositories.
func (s *Store) RepairHooks(ctx context.Context, actor, id uuid.UUID) error {
	if _, err := s.visible(ctx, actor, id, true); err != nil {
		return err
	}
	return s.repairHooks(ctx, id, false)
}

// ConnectManual stores one clone URL without a provider integration.
func (s *Store) ConnectManual(ctx context.Context, actor, orgID, projectID uuid.UUID, cloneURL, name, requestID string) (ManualResult, error) {
	if err := s.requireAdmin(ctx, actor, orgID); err != nil {
		return ManualResult{}, err
	}
	cloneURL = strings.TrimSpace(cloneURL)
	name = strings.TrimSpace(name)
	if !nameOK(name) {
		return ManualResult{}, ErrInvalid
	}
	kind, err := classifyManualURL(ctx, cloneURL, s.Allow)
	if err != nil {
		return ManualResult{}, err
	}
	project, err := s.Accounts.GetProject(ctx, actor, projectID)
	if err != nil {
		return ManualResult{}, err
	}
	if project.OrganizationID != orgID || !project.Allows(identity.PermPipelineWrite) {
		if project.OrganizationID != orgID {
			return ManualResult{}, ErrNotFound
		}
		return ManualResult{}, identity.ErrForbidden
	}
	external := manualExternalID(cloneURL)
	now := s.now()
	var binding Binding
	err = s.tx(ctx, func(tx pgx.Tx) error {
		var existing uuid.UUID
		var existingExternal string
		err := tx.QueryRow(ctx, `SELECT id, external_id FROM repositories WHERE project_id = $1`, projectID).Scan(&existing, &existingExternal)
		if errors.Is(err, pgx.ErrNoRows) {
			binding.ID = uuid.New()
			_, err = tx.Exec(ctx, `
				INSERT INTO repositories (id, integration_id, project_id, external_id, owner, name, clone_url, default_branch, created_at, binding, full_name, updated_at)
				VALUES ($1, NULL, $2, $3, '', $4, $5, '', $6, 'manual', $4, $6)`,
				binding.ID, projectID, external, name, cloneURL, now)
		} else if err != nil {
			return err
		} else if existingExternal != external {
			return ErrConflict
		} else {
			binding.ID = existing
			_, err = tx.Exec(ctx, `UPDATE repositories SET name = $2, clone_url = $3, full_name = $2, updated_at = $4 WHERE id = $1`, existing, name, cloneURL, now)
		}
		if err != nil {
			if strings.Contains(err.Error(), "unique") {
				return ErrConflict
			}
			return err
		}
		return s.audit(ctx, tx, actor, "git.repository.manual", projectID.String(), requestID, now)
	})
	if err != nil {
		return ManualResult{}, err
	}
	binding.ProjectID = &projectID
	binding.ExternalID = external
	binding.Name = name
	binding.FullName = name
	binding.CloneURL = cloneURL
	binding.Binding = "manual"
	limits := []string{
		"webhook_creation_unavailable",
		"commit_status_unavailable",
		"repository_discovery_unavailable",
	}
	if kind == "ssh" {
		limits = append(limits, "ssh_checkout_unavailable")
	}
	return ManualResult{Binding: binding, Limitations: limits}, nil
}

func (s *Store) runRemote(ctx context.Context, pipelineID uuid.UUID) (projectRemote, string, string, string, bool, error) {
	var project uuid.UUID
	var source string
	var private bool
	err := s.Pool.QueryRow(ctx, `SELECT p.project_id,p.system_context->>'git_source',r.private
 FROM pipeline_runs p JOIN repositories r ON r.project_id=p.project_id
 WHERE p.id=$1 AND `+engine.SourceSQL+`=p.system_context->>'git_source' AND r.clone_url=p.repository`, pipelineID).Scan(&project, &source, &private)
	if err != nil {
		return projectRemote{}, "", "", "", false, err
	}
	remote, owner, name, _, token, err := s.projectRemote(engine.WithGitSource(ctx, source), project)
	return remote, owner, name, token, private, err
}

// CheckoutMaterial also checks public repositories before authorizing a grant.
func (s *Store) CheckoutMaterial(ctx context.Context, pipelineID uuid.UUID) (string, string, error) {
	remote, _, _, token, private, err := s.runRemote(ctx, pipelineID)
	if err != nil || !private {
		return "", "", err
	}
	if remote.provider == "github" {
		return "x-access-token", token, nil
	}
	return "aflow", token, nil
}

func (s *Store) notePipeline(ctx context.Context, actor, id uuid.UUID, repo *Repo) {
	conn, token, err := s.credential(ctx, actor, id, true)
	if err != nil {
		return
	}
	defer clear(token)
	base, client, err := s.remote(ctx, conn)
	if err != nil {
		return
	}
	path := findPipelineFile(ctx, client, conn.Provider, base, string(token), *repo)
	if path == "" {
		return
	}
	_, _ = s.Pool.Exec(ctx, `UPDATE repositories SET pipeline_path = $3, updated_at = $4 WHERE integration_id = $1 AND external_id = $2`, id, repo.ExternalID, path, s.now())
}

func (s *Store) ensureHook(ctx context.Context, integrationID uuid.UUID, repo *Repo) {
	s.installHook(ctx, integrationID, repo, false)
}

func (s *Store) repairHooks(ctx context.Context, integrationID uuid.UUID, force bool) error {
	rows, err := s.Pool.Query(ctx, `
		SELECT external_id, owner, name, clone_url, default_branch FROM repositories
		WHERE integration_id = $1 AND project_id IS NOT NULL AND removed_at IS NULL AND archived = false`, integrationID)
	if err != nil {
		return err
	}
	repos, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Repo, error) {
		var repo Repo
		err := row.Scan(&repo.ExternalID, &repo.Owner, &repo.Name, &repo.CloneURL, &repo.DefaultBranch)
		return repo, err
	})
	if err != nil {
		return err
	}
	var failed error
	for i := range repos {
		if err := s.installHook(ctx, integrationID, &repos[i], force); err != nil {
			failed = ErrUnavailable
		}
	}
	return failed
}

func (s *Store) installHook(ctx context.Context, integrationID uuid.UUID, repo *Repo, force bool) error {
	lock := &s.hooks[int(integrationID[0])%len(s.hooks)]
	lock.Lock()
	defer lock.Unlock()
	var epoch *uuid.UUID
	var existing, status string
	err := s.Pool.QueryRow(ctx, `
		SELECT coalesce(w.external_hook_id, ''), coalesce(w.status, ''),r.source_epoch
		FROM repositories r
		LEFT JOIN webhook_registrations w ON w.repository_id = r.id
		WHERE r.integration_id = $1 AND r.external_id = $2 AND r.removed_at IS NULL AND r.project_id IS NOT NULL`, integrationID, repo.ExternalID).Scan(&existing, &status, &epoch)
	if err != nil {
		return err
	}
	if status == "active" && existing != "" && !force {
		return nil
	}
	fail := func(reason string) error {
		return errors.Join(ErrUnavailable, s.saveHook(ctx, integrationID, repo, existing, "error", reason))
	}
	if strings.TrimSpace(s.PublicURL) == "" {
		return fail("public_url_required")
	}
	conn, secret, err := s.webhookSecret(ctx, integrationID)
	if err != nil || conn.Status != "active" {
		return fail("connection")
	}
	token, err := s.token(ctx, integrationID)
	if err != nil {
		return fail("credential")
	}
	defer clear(token)
	base, client, err := s.remote(ctx, conn)
	if err != nil {
		return fail("connection")
	}
	if existing != "" {
		if err := deleteProviderHook(ctx, client, conn.Provider, base, string(token), repo.Owner, repo.Name, existing); err != nil && !errors.Is(err, ErrNotFound) {
			return fail("webhook_delete")
		}
		existing = ""
	}
	target := strings.TrimRight(s.PublicURL, "/") + "/hooks/" + integrationID.String()
	if epoch != nil {
		target += "/" + epoch.String()
		secret = epochSecret(secret, *epoch)
	}
	hookID, err := createProviderHook(ctx, client, conn.Provider, base, string(token), repo.Owner, repo.Name, target, secret)
	if errors.Is(err, ErrForbidden) {
		return fail("webhook_permission")
	}
	if err != nil {
		return fail("webhook")
	}
	return s.saveHook(ctx, integrationID, repo, hookID, "active", "")
}

func (s *Store) saveHook(ctx context.Context, integrationID uuid.UUID, repo *Repo, hookID, status, detail string) error {
	now := s.now()
	tag, err := s.Pool.Exec(ctx, `
		INSERT INTO webhook_registrations (id, repository_id, integration_id, external_hook_id, status, last_error, created_at, updated_at)
		SELECT $1, r.id, r.integration_id, $3, $4, $5, $6, $6
		FROM repositories r WHERE r.integration_id = $2 AND r.external_id = $7 AND r.project_id IS NOT NULL
		ON CONFLICT (repository_id) DO UPDATE SET external_hook_id = EXCLUDED.external_hook_id, status = EXCLUDED.status, last_error = EXCLUDED.last_error, updated_at = EXCLUDED.updated_at`,
		uuid.New(), integrationID, hookID, status, detail, now, repo.ExternalID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrConflict
	}
	return nil
}

func (s *Store) deleteHooks(ctx context.Context, conn connection) error {
	token, err := s.token(ctx, conn.ID)
	if err != nil {
		return err
	}
	defer clear(token)
	base, client, err := s.remote(ctx, conn)
	if err != nil {
		return err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT r.owner, r.name, w.external_hook_id
		FROM webhook_registrations w JOIN repositories r ON r.id = w.repository_id
		WHERE w.integration_id = $1 AND w.external_hook_id <> ''`, conn.ID)
	if err != nil {
		return err
	}
	type hook struct{ owner, name, id string }
	hooks, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (hook, error) {
		var h hook
		err := row.Scan(&h.owner, &h.name, &h.id)
		return h, err
	})
	if err != nil {
		return err
	}
	for _, h := range hooks {
		err := deleteProviderHook(ctx, client, conn.Provider, base, string(token), h.owner, h.name, h.id)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	return nil
}

func (s *Store) token(ctx context.Context, id uuid.UUID) ([]byte, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	var ciphertext []byte
	err := s.Pool.QueryRow(ctx, `SELECT ciphertext FROM git_credentials WHERE integration_id = $1`, id).Scan(&ciphertext)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUnauthenticated
	}
	if err != nil {
		return nil, err
	}
	return open(s.Key, ciphertext)
}

func classifyManualURL(ctx context.Context, raw string, allow []string) (string, error) {
	if strings.HasPrefix(raw, "ssh://") || strings.HasPrefix(raw, "git@") {
		if strings.ContainsAny(raw, " \t\r\n'\"`$") {
			return "", ErrInvalid
		}
		if strings.HasPrefix(raw, "git@") {
			host, rest, ok := strings.Cut(strings.TrimPrefix(raw, "git@"), ":")
			if !ok || host == "" || rest == "" || strings.Contains(host, "@") {
				return "", ErrInvalid
			}
			return "ssh", nil
		}
		parsed, err := url.Parse(raw)
		if err != nil || parsed.Hostname() == "" || parsed.User == nil || parsed.User.Username() != "git" || parsed.User.String() != "git" {
			return "", ErrInvalid
		}
		return "ssh", nil
	}
	if _, err := authorizeURL(ctx, raw, allow); err != nil {
		return "", err
	}
	return "https", nil
}

func manualExternalID(cloneURL string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(cloneURL)))
	return "manual:" + hex.EncodeToString(sum[:])
}

func scanBindings(rows pgx.Rows) ([]Binding, error) {
	items := []Binding{}
	for rows.Next() {
		var item Binding
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.ExternalID, &item.Owner, &item.Name, &item.FullName, &item.CloneURL, &item.DefaultBranch,
			&item.Private, &item.Archived, &item.Binding, &item.PipelinePath, &item.RemovedAt, &item.HookStatus, &item.HookError, &item.Reserved, &item.ReturnIntegration, &item.ReturnExternal, &item.epoch); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
