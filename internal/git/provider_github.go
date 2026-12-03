package git

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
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
	info := remoteInfo{Login: user.Login, Capabilities: []string{"user", "statuses", "webhooks"}}
	if _, err := listGitHubRepos(ctx, client, base, token); err == nil {
		info.Capabilities = append(info.Capabilities, "repos")
	}
	if _, err := listGitHubOrgs(ctx, client, base, token); err == nil {
		info.Capabilities = append(info.Capabilities, "orgs")
	}
	return info, nil
}

func listGitHubRepos(ctx context.Context, client *http.Client, base *url.URL, token string) ([]Repo, error) {
	const limit = 100
	seen := map[string]struct{}{}
	out := []Repo{}
	for page := 1; page <= 10; page++ {
		var batch []struct {
			ID       int64  `json:"id"`
			Name     string `json:"name"`
			FullName string `json:"full_name"`
			Private  bool   `json:"private"`
			Archived bool   `json:"archived"`
			HTMLURL  string `json:"html_url"`
			Owner    struct {
				Login string `json:"login"`
			} `json:"owner"`
			CloneURL      string `json:"clone_url"`
			DefaultBranch string `json:"default_branch"`
			Permissions   struct {
				Admin bool `json:"admin"`
			} `json:"permissions"`
		}
		path := "/user/repos?per_page=" + strconv.Itoa(limit) + "&page=" + strconv.Itoa(page) + "&sort=full_name"
		if err := callBearer(ctx, client, http.MethodGet, base, token, path, nil, &batch); err != nil {
			return nil, err
		}
		added := 0
		for _, item := range batch {
			if item.ID == 0 || item.Owner.Login == "" || item.Name == "" || item.CloneURL == "" {
				continue
			}
			id := strconv.FormatInt(item.ID, 10)
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			full := item.FullName
			if full == "" {
				full = item.Owner.Login + "/" + item.Name
			}
			out = append(out, Repo{
				ExternalID: id, Owner: item.Owner.Login, Name: item.Name, FullName: full,
				CloneURL: item.CloneURL, DefaultBranch: item.DefaultBranch, Private: item.Private,
				Archived: item.Archived, HTMLURL: item.HTMLURL, CanAdmin: item.Permissions.Admin,
			})
			added++
		}
		if added == 0 || len(batch) < limit {
			break
		}
	}
	return out, nil
}

func listGitHubOrgs(ctx context.Context, client *http.Client, base *url.URL, token string) ([]string, error) {
	var page []struct {
		Login string `json:"login"`
	}
	if err := callBearer(ctx, client, http.MethodGet, base, token, "/user/orgs?per_page=100", nil, &page); err != nil {
		return nil, err
	}
	out := []string{}
	for _, item := range page {
		if item.Login != "" {
			out = append(out, item.Login)
		}
	}
	return out, nil
}

func postGitHubStatus(ctx context.Context, client *http.Client, base *url.URL, token, owner, name, sha, state, target, description string) error {
	mapped := state
	if mapped == "pending" {
		mapped = "pending"
	}
	body := map[string]string{"context": "aproximity/pipeline", "description": description, "state": mapped}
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
