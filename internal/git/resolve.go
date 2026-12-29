package git

import (
	"aproximity.dev/flow/internal/engine"
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

// ResolveRef asks the linked Git host which commit the ref currently names.
// The returned repository is the clone URL stored for the project. A caller
// cannot supply the SHA.
func (s *Store) ResolveRef(ctx context.Context, projectID uuid.UUID, ref string) (string, string, error) {
	remote, owner, name, clone, token, err := s.projectRemote(ctx, projectID)
	if err != nil {
		return "", "", err
	}
	sha, err := resolveTip(ctx, remote.client, remote.provider, remote.base, token, owner, name, ref)
	if err != nil {
		return "", "", err
	}
	if !exactSHA(sha) {
		return "", "", ErrInvalid
	}
	return sha, clone, nil
}

// ContainsCommit reports whether sha is the tip of ref or an ancestor of that tip.
// A transport failure is an error. A missing ref or a commit the host does not
// contain is false.
func (s *Store) ContainsCommit(ctx context.Context, projectID uuid.UUID, ref, sha string) (bool, error) {
	if !exactSHA(sha) {
		return false, nil
	}
	remote, owner, name, _, token, err := s.projectRemote(ctx, projectID)
	if err != nil {
		return false, err
	}
	tip, err := resolveTip(ctx, remote.client, remote.provider, remote.base, token, owner, name, ref)
	if err == ErrNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if tip == sha {
		return true, nil
	}
	return commitContained(ctx, remote.client, remote.provider, remote.base, token, owner, name, tip, sha)
}

type projectRemote struct {
	provider string
	base     *url.URL
	client   *http.Client
}

func (s *Store) projectRemote(ctx context.Context, projectID uuid.UUID) (projectRemote, string, string, string, string, error) {
	var owner, name, clone, binding, provider, baseURL, status, caPEM string
	var integrationID uuid.UUID
	var external string
	err := s.Pool.QueryRow(ctx, `
		SELECT r.owner, r.name, r.clone_url, r.binding,r.external_id,
		       coalesce(i.id, '00000000-0000-0000-0000-000000000000'),
		       coalesce(i.provider, ''), coalesce(i.base_url, ''), coalesce(i.status, ''), coalesce(i.ca_pem, '')
		FROM repositories r
		LEFT JOIN git_integrations i ON i.id = r.integration_id
		WHERE r.project_id = $1 AND r.removed_at IS NULL AND NOT r.archived
 AND ($2='' OR `+engine.SourceSQL+`=$2)`, projectID, engine.GitSource(ctx)).
		Scan(&owner, &name, &clone, &binding, &external, &integrationID, &provider, &baseURL, &status, &caPEM)
	if err != nil {
		return projectRemote{}, "", "", "", "", err
	}
	if binding != "integration" || status != "active" || !providerOK(provider) || integrationID == uuid.Nil {
		return projectRemote{}, "", "", "", "", ErrUnavailable
	}
	raw, err := s.token(ctx, integrationID)
	if err != nil {
		return projectRemote{}, "", "", "", "", err
	}
	base, client, err := s.remote(ctx, connection{Integration: Integration{Provider: provider, BaseURL: baseURL}, CAPEM: caPEM})
	if err != nil {
		return projectRemote{}, "", "", "", "", err
	}
	defer clear(raw)
	if err := verifyRepo(ctx, client, base, provider, string(raw), owner, name, external, clone); err != nil {
		return projectRemote{}, "", "", "", "", err
	}
	return projectRemote{provider: provider, base: base, client: client}, owner, name, clone, string(raw), nil
}

func resolveTip(ctx context.Context, client *http.Client, provider string, base *url.URL, token, owner, name, ref string) (string, error) {
	kind, leaf, ok := splitGitRef(ref)
	if !ok {
		return "", ErrInvalid
	}
	owner, name = pathRef(owner), pathRef(name)
	leafPath := pathRef(leaf)
	if provider == "github" {
		if kind == "heads" {
			var body struct {
				Commit struct {
					SHA string `json:"sha"`
				} `json:"commit"`
			}
			path := "/repos/" + owner + "/" + name + "/branches/" + leafPath
			if err := callBearer(ctx, client, http.MethodGet, base, token, path, nil, &body); err != nil {
				return "", err
			}
			return strings.ToLower(body.Commit.SHA), nil
		}
		return githubTagCommit(ctx, client, base, token, owner, name, leafPath)
	}
	if kind == "heads" {
		var body struct {
			Commit struct {
				ID  string `json:"id"`
				SHA string `json:"sha"`
			} `json:"commit"`
		}
		path := "/api/v1/repos/" + owner + "/" + name + "/branches/" + leafPath
		if err := call(ctx, client, http.MethodGet, base, token, path, nil, &body); err != nil {
			return "", err
		}
		if body.Commit.ID != "" {
			return strings.ToLower(body.Commit.ID), nil
		}
		return strings.ToLower(body.Commit.SHA), nil
	}
	var body struct {
		Commit struct {
			ID  string `json:"id"`
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	path := "/api/v1/repos/" + owner + "/" + name + "/tags/" + leafPath
	if err := call(ctx, client, http.MethodGet, base, token, path, nil, &body); err != nil {
		return "", err
	}
	if body.Commit.SHA != "" {
		return strings.ToLower(body.Commit.SHA), nil
	}
	return strings.ToLower(body.Commit.ID), nil
}

func githubTagCommit(ctx context.Context, client *http.Client, base *url.URL, token, owner, name, leaf string) (string, error) {
	var body struct {
		Object struct {
			SHA  string `json:"sha"`
			Type string `json:"type"`
		} `json:"object"`
	}
	path := "/repos/" + owner + "/" + name + "/git/ref/tags/" + leaf
	if err := callBearer(ctx, client, http.MethodGet, base, token, path, nil, &body); err != nil {
		return "", err
	}
	if body.Object.Type == "commit" {
		return strings.ToLower(body.Object.SHA), nil
	}
	var tag struct {
		Object struct {
			SHA  string `json:"sha"`
			Type string `json:"type"`
		} `json:"object"`
	}
	if err := callBearer(ctx, client, http.MethodGet, base, token, "/repos/"+owner+"/"+name+"/git/tags/"+body.Object.SHA, nil, &tag); err != nil {
		return "", err
	}
	if tag.Object.Type != "commit" {
		return "", ErrInvalid
	}
	return strings.ToLower(tag.Object.SHA), nil
}

func commitContained(ctx context.Context, client *http.Client, provider string, base *url.URL, token, owner, name, tip, sha string) (bool, error) {
	var body struct {
		Status       string `json:"status"`
		AheadBy      int    `json:"ahead_by"`
		TotalCommits int    `json:"total_commits"`
		Commits      []any  `json:"commits"`
	}
	path := "/repos/" + owner + "/" + name + "/compare/" + tip + "..." + sha
	var err error
	if provider == "github" {
		err = callBearer(ctx, client, http.MethodGet, base, token, path, nil, &body)
	} else {
		path = "/api/v1/repos/" + owner + "/" + name + "/compare/" + tip + "..." + sha
		err = call(ctx, client, http.MethodGet, base, token, path, nil, &body)
	}
	if err == ErrNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if body.Status != "" {
		return (body.Status == "identical" || body.Status == "behind") && body.AheadBy == 0, nil
	}
	if body.Commits != nil {
		return body.TotalCommits == 0, nil
	}
	return false, ErrInvalid
}

func splitGitRef(ref string) (string, string, bool) {
	kind, leaf, ok := strings.Cut(ref, "/")
	if !ok {
		return "", "", false
	}
	// refs/heads/name or refs/tags/name. The leaf may itself contain slashes.
	if kind != "refs" {
		return "", "", false
	}
	class, name, ok := strings.Cut(leaf, "/")
	if !ok || name == "" || strings.Contains(name, "..") || strings.Contains(name, "\\") || strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") {
		return "", "", false
	}
	switch class {
	case "heads", "tags":
		return class, name, true
	default:
		return "", "", false
	}
}

func pathRef(value string) string {
	parts := strings.Split(value, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

// A name may have been reused at the provider since the last sync.
func verifyRepo(ctx context.Context, client *http.Client, base *url.URL, provider, token, owner, name, external, clone string) error {
	fetch, prefix := call, "/api/v1/repos/"
	if provider == "github" {
		fetch, prefix = callBearer, "/repos/"
	}
	var repo catalogRepo
	if err := fetch(ctx, client, http.MethodGet, base, token, prefix+url.PathEscape(owner)+"/"+url.PathEscape(name), nil, &repo); err != nil {
		return err
	}
	if repo.Archived || repo.ID <= 0 || strconv.FormatInt(repo.ID, 10) != external || repo.CloneURL != clone {
		return ErrConflict
	}
	return nil
}
