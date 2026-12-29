package git

import (
	"context"
	"net/http"
	"net/url"
)

// remoteInfo is what a live provider confirmed. Missing fields are not invented.
type remoteInfo struct {
	Capabilities []string
	Version      string
	Login        string
	Repos        []Repo
	CatalogError error
}

func probeProvider(ctx context.Context, client *http.Client, provider string, base *url.URL, token string) (remoteInfo, error) {
	if provider == "github" {
		return probeGitHub(ctx, client, base, token)
	}
	info, err := probeLocal(ctx, client, base, token)
	if err != nil {
		return remoteInfo{}, err
	}

	var version struct {
		Version string `json:"version"`
	}
	if err := call(ctx, client, http.MethodGet, base, token, "/api/v1/version", nil, &version); err == nil {
		info.Version = version.Version
	}
	var user struct {
		Login string `json:"login"`
	}
	if err := call(ctx, client, http.MethodGet, base, token, "/api/v1/user", nil, &user); err == nil {
		info.Login = user.Login
	}
	return info, nil
}

func listProviderRepos(ctx context.Context, client *http.Client, provider string, base *url.URL, token string) ([]Repo, error) {
	if provider == "github" {
		return listGitHubRepos(ctx, client, base, token)
	}
	return listRepos(ctx, client, base, token)
}

func postProviderStatus(ctx context.Context, client *http.Client, provider string, base *url.URL, token, owner, name, sha, state, target, description, label string) error {
	if provider == "github" {
		return postGitHubStatus(ctx, client, base, token, owner, name, sha, state, target, description, label)
	}
	return postStatus(ctx, client, base, token, owner, name, sha, state, target, description, label)
}

func listProviderOrgs(ctx context.Context, client *http.Client, provider string, base *url.URL, token string) ([]string, error) {
	if provider == "github" {
		return listGitHubOrgs(ctx, client, base, token)
	}
	return catalogOrgs(ctx, client, base, token, false)
}
