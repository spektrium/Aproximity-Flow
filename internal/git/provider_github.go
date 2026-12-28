package git

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

func probeGitHub(ctx context.Context, client *http.Client, base *url.URL, token string) (remoteInfo, error) {
	var user struct {
		Login string `json:"login"`
	}
	if err := callBearer(ctx, client, http.MethodGet, base, token, "/user", nil, &user); err != nil {
		return remoteInfo{}, err
	}
	if user.Login == "" {
		return remoteInfo{}, ErrInvalid
	}
	info := remoteInfo{Login: user.Login, Capabilities: []string{"user"}}
	info.Repos, info.CatalogError = listGitHubRepos(ctx, client, base, token)
	if info.CatalogError == nil {
		info.Capabilities = append(info.Capabilities, "repos")
	}
	if _, err := listGitHubOrgs(ctx, client, base, token); err == nil {
		info.Capabilities = append(info.Capabilities, "orgs")
	}
	return info, nil
}

func listGitHubRepos(ctx context.Context, client *http.Client, base *url.URL, token string) ([]Repo, error) {
	return catalogRepos(ctx, client, base, token, true)
}

func listGitHubOrgs(ctx context.Context, client *http.Client, base *url.URL, token string) ([]string, error) {
	return catalogOrgs(ctx, client, base, token, true)
}

func postGitHubStatus(ctx context.Context, client *http.Client, base *url.URL, token, owner, name, sha, state, target, description, label string) error {
	mapped := state
	if mapped == "pending" {
		mapped = "pending"
	}
	body := map[string]string{"context": label, "description": description, "state": mapped}
	if target != "" {
		body["target_url"] = target
	}
	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name) + "/statuses/" + url.PathEscape(sha)
	return callBearer(ctx, client, http.MethodPost, base, token, path, body, nil)
}

func githubContents(ctx context.Context, client *http.Client, base *url.URL, token string, repo Repo, path string) error {
	ref := repo.DefaultBranch
	if ref == "" {
		ref = "HEAD"
	}
	endpoint := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/contents/" + path + "?ref=" + url.QueryEscape(ref)
	return callBearer(ctx, client, http.MethodGet, base, token, endpoint, nil, nil)
}

func findPipelineFile(ctx context.Context, client *http.Client, provider string, base *url.URL, token string, repo Repo) string {
	candidates := []string{"pipeline.yaml", ".aproximity-flow.yaml", ".flow/pipeline.yaml"}
	for _, path := range candidates {
		var err error
		if provider == "github" {
			err = githubContents(ctx, client, base, token, repo, path)
		} else {
			ref := repo.DefaultBranch
			if ref == "" {
				ref = "HEAD"
			}
			endpoint := "/api/v1/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/contents/" + path + "?ref=" + url.QueryEscape(ref)
			err = call(ctx, client, http.MethodGet, base, token, endpoint, nil, nil)
		}
		if err == nil {
			return path
		}
	}
	return ""
}

func trimSignaturePrefix(value string) string {
	return strings.TrimPrefix(strings.TrimSpace(value), "sha256=")
}
