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
}

func probeProvider(ctx context.Context, client *http.Client, provider string, base *url.URL, token string) (remoteInfo, error) {
	if provider == "github" {
		return probeGitHub(ctx, client, base, token)
	}
	caps, err := probe(ctx, client, base, token)
	if err != nil {
		return remoteInfo{}, err
	}
	info := remoteInfo{Capabilities: caps}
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

func postProviderStatus(ctx context.Context, client *http.Client, provider string, base *url.URL, token, owner, name, sha, state, target, description string) error {
	if provider == "github" {
		return postGitHubStatus(ctx, client, base, token, owner, name, sha, state, target, description)
	}
	return postStatus(ctx, client, base, token, owner, name, sha, state, target, description)
}

func listProviderOrgs(ctx context.Context, client *http.Client, provider string, base *url.URL, token string) ([]string, error) {
	if provider == "github" {
		return listGitHubOrgs(ctx, client, base, token)
	}
	var page []struct {
		Username string `json:"username"`
		Login    string `json:"login"`
	}
	if err := call(ctx, client, http.MethodGet, base, token, "/api/v1/user/orgs?limit=50", nil, &page); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(page))
	for _, item := range page {
		name := item.Username
		if name == "" {
			name = item.Login
		}
		if name != "" {
			out = append(out, name)
		}
	}
	return out, nil
}
