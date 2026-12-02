package git

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Repo is a repository returned by a provider. It is not stored until imported.
type Repo struct {
	ExternalID    string `json:"external_id"`
	Owner         string `json:"owner"`
	Name          string `json:"name"`
	CloneURL      string `json:"clone_url"`
	DefaultBranch string `json:"default_branch"`
}

func probe(ctx context.Context, client *http.Client, base *url.URL, token string) ([]string, error) {
	if err := call(ctx, client, http.MethodGet, base, token, "/api/v1/version", nil, nil); err != nil {
		return nil, err
	}
	if err := call(ctx, client, http.MethodGet, base, token, "/api/v1/user", nil, nil); err != nil {
		return nil, err
	}
	caps := []string{"version", "user", "statuses"}
	if _, err := listRepos(ctx, client, base, token); err != nil {
		return caps, nil
	}
	return append(caps, "repos"), nil
}

func listRepos(ctx context.Context, client *http.Client, base *url.URL, token string) ([]Repo, error) {
	var page []struct {
		ID    int64  `json:"id"`
		Name  string `json:"name"`
		Owner struct {
			Login string `json:"login"`
		} `json:"owner"`
		CloneURL      string `json:"clone_url"`
		DefaultBranch string `json:"default_branch"`
	}
	if err := call(ctx, client, http.MethodGet, base, token, "/api/v1/user/repos?limit=50", nil, &page); err != nil {
		return nil, err
	}
	out := make([]Repo, 0, len(page))
	for _, item := range page {
		if item.ID == 0 || item.Owner.Login == "" || item.Name == "" || item.CloneURL == "" {
			continue
		}
		out = append(out, Repo{
			ExternalID:    strconv.FormatInt(item.ID, 10),
			Owner:         item.Owner.Login,
			Name:          item.Name,
			CloneURL:      item.CloneURL,
			DefaultBranch: item.DefaultBranch,
		})
	}
	if out == nil {
		out = []Repo{}
	}
	return out, nil
}

func postStatus(ctx context.Context, client *http.Client, base *url.URL, token, owner, name, sha, state, target, description string) error {
	body := map[string]string{
		"context":     "aproximity/pipeline",
		"description": description,
		"state":       state,
	}
	if target != "" {
		body["target_url"] = target
	}
	path := "/api/v1/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name) + "/statuses/" + url.PathEscape(sha)
	return call(ctx, client, http.MethodPost, base, token, path, body, nil)
}

func call(ctx context.Context, client *http.Client, method string, base *url.URL, token, path string, body any, dest any) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(encoded)
	}
	endpoint := base.String() + path
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return ErrInvalid
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "token "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := client.Do(req)
	if err != nil {
		return ErrInvalid
	}
	defer res.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return ErrInvalid
	}
	switch res.StatusCode {
	case http.StatusOK, http.StatusCreated:
	case http.StatusUnauthorized:
		return ErrUnauthenticated
	case http.StatusForbidden:
		return ErrForbidden
	case http.StatusNotFound:
		return ErrNotFound
	default:
		return ErrInvalid
	}
	if dest == nil {
		return nil
	}
	if err := json.Unmarshal(payload, dest); err != nil {
		return ErrInvalid
	}
	return nil
}

func providerOK(provider string) bool {
	switch provider {
	case "gitea", "forgejo":
		return true
	default:
		return false
	}
}

func nameOK(name string) bool {
	if len(name) < 1 || len(name) > 64 {
		return false
	}
	for i, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case i > 0 && (r == '.' || r == '_' || r == '-'):
		default:
			return false
		}
	}
	return true
}

func exactSHA(sha string) bool {
	if len(sha) != 40 || strings.Trim(sha, "0") == "" {
		return false
	}
	for _, r := range sha {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

func statusState(pipeline string) string {
	switch pipeline {
	case "succeeded":
		return "success"
	case "failed":
		return "failure"
	case "canceled", "unknown":
		return "error"
	default:
		return "pending"
	}
}
