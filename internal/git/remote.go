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
	"time"
)

// Repo is a repository returned by a provider. It is not stored until imported.
type Repo struct {
	ExternalID    string `json:"external_id"`
	Owner         string `json:"owner"`
	Name          string `json:"name"`
	FullName      string `json:"full_name,omitempty"`
	CloneURL      string `json:"clone_url"`
	DefaultBranch string `json:"default_branch"`
	Private       bool   `json:"private,omitempty"`
	Archived      bool   `json:"archived,omitempty"`
	HTMLURL       string `json:"html_url,omitempty"`
	Imported      bool   `json:"imported,omitempty"`
	CanAdmin      bool   `json:"can_admin,omitempty"`
}

func probe(ctx context.Context, client *http.Client, base *url.URL, token string) ([]string, error) {
	info, err := probeLocal(ctx, client, base, token)
	return info.Capabilities, err
}

func probeLocal(ctx context.Context, client *http.Client, base *url.URL, token string) (remoteInfo, error) {
	if err := call(ctx, client, http.MethodGet, base, token, "/api/v1/version", nil, nil); err != nil {
		return remoteInfo{}, err
	}
	if err := call(ctx, client, http.MethodGet, base, token, "/api/v1/user", nil, nil); err != nil {
		return remoteInfo{}, err
	}
	info := remoteInfo{Capabilities: []string{"version", "user"}}
	info.Repos, info.CatalogError = listRepos(ctx, client, base, token)
	if info.CatalogError == nil {
		info.Capabilities = append(info.Capabilities, "repos")
	}
	return info, nil
}

func listRepos(ctx context.Context, client *http.Client, base *url.URL, token string) ([]Repo, error) {
	return listGiteaRepos(ctx, client, base, token)
}

type catalogRepo struct {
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

func listGiteaRepos(ctx context.Context, client *http.Client, base *url.URL, token string) ([]Repo, error) {
	return catalogRepos(ctx, client, base, token, false)
}

func catalogRepos(ctx context.Context, client *http.Client, base *url.URL, token string, github bool) ([]Repo, error) {
	return catalog(ctx, client, base, token, github, "repos", func(item catalogRepo) (Repo, string) {
		repo, _ := toRepo(item)
		return repo, repo.ExternalID
	})
}

type catalogOrg struct {
	Username string `json:"username"`
	Login    string `json:"login"`
}

func catalogOrgs(ctx context.Context, client *http.Client, base *url.URL, token string, github bool) ([]string, error) {
	return catalog(ctx, client, base, token, github, "orgs", func(item catalogOrg) (string, string) {
		name := item.Login
		if name == "" {
			name = item.Username
		}
		return name, name
	})
}

// A repeated ID can indicate a moving page boundary. Never treat that as EOF.
func catalog[T, R any](ctx context.Context, client *http.Client, base *url.URL, token string, github bool, kind string, decode func(T) (R, string)) ([]R, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	fetch, limit, path := call, 50, "/api/v1/user/"+kind+"?limit=50"
	if github {
		fetch, limit, path = callBearer, 100, "/user/"+kind+"?per_page=100"
		if kind == "repos" {
			path += "&sort=full_name"
		}
	}
	seen := map[string]bool{}
	out := []R{}
	for page := 1; page <= 1000; page++ {
		var batch []T
		if err := fetch(ctx, client, http.MethodGet, base, token, path+"&page="+strconv.Itoa(page), nil, &batch); err != nil {
			return nil, err
		}
		if batch == nil {
			return nil, ErrUnavailable
		}
		for _, item := range batch {
			value, id := decode(item)
			if id == "" || seen[id] {
				return nil, ErrUnavailable
			}
			seen[id] = true
			out = append(out, value)
		}
		if len(batch) < limit {
			return out, nil
		}
	}
	return nil, ErrUnavailable
}

func toRepo(item catalogRepo) (Repo, bool) {
	if item.ID == 0 || item.Owner.Login == "" || item.Name == "" || item.CloneURL == "" {
		return Repo{}, false
	}
	full := item.FullName
	if full == "" {
		full = item.Owner.Login + "/" + item.Name
	}
	return Repo{
		ExternalID:    strconv.FormatInt(item.ID, 10),
		Owner:         item.Owner.Login,
		Name:          item.Name,
		FullName:      full,
		CloneURL:      item.CloneURL,
		DefaultBranch: item.DefaultBranch,
		Private:       item.Private,
		Archived:      item.Archived,
		HTMLURL:       item.HTMLURL,
		CanAdmin:      item.Permissions.Admin,
	}, true
}

func postStatus(ctx context.Context, client *http.Client, base *url.URL, token, owner, name, sha, state, target, description, label string) error {
	body := map[string]string{
		"context":     label,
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
	return callAuth(ctx, client, method, base, "token "+token, path, body, dest)
}

func callBearer(ctx context.Context, client *http.Client, method string, base *url.URL, token, path string, body any, dest any) error {
	return callAuth(ctx, client, method, base, "Bearer "+token, path, body, dest)
}

func callAuth(ctx context.Context, client *http.Client, method string, base *url.URL, auth, path string, body any, dest any) error {
	var encoded []byte
	if body != nil {
		var err error
		encoded, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	var last error
	for attempt := 0; attempt < 2; attempt++ {
		var reader io.Reader
		if encoded != nil {
			reader = bytes.NewReader(encoded)
		}
		req, err := http.NewRequestWithContext(ctx, method, base.String()+path, reader)
		if err != nil {
			return ErrInvalid
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", auth)
		if encoded != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := client.Do(req)
		if err != nil {
			return ErrInvalid
		}
		payload, readErr := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		res.Body.Close()
		if readErr != nil {
			return ErrInvalid
		}
		if (res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusServiceUnavailable) && method == http.MethodGet && attempt == 0 {
			last = ErrInvalid
			continue
		}
		switch res.StatusCode {
		case http.StatusOK, http.StatusCreated, http.StatusNoContent:
		case http.StatusUnauthorized:
			return ErrUnauthenticated
		case http.StatusForbidden:
			return ErrForbidden
		case http.StatusNotFound:
			return ErrNotFound
		default:
			return ErrInvalid
		}
		if dest == nil || res.StatusCode == http.StatusNoContent {
			return nil
		}
		if err := json.Unmarshal(payload, dest); err != nil {
			return ErrInvalid
		}
		return nil
	}
	if last != nil {
		return last
	}
	return ErrInvalid
}

func providerOK(provider string) bool {
	switch provider {
	case "gitea", "forgejo", "github":
		return true
	default:
		return false
	}
}

func authTypeOK(value string) bool {
	switch value {
	case "", "personal_access_token", "service_account":
		return true
	default:
		return false
	}
}

func normalizeAuth(value string) string {
	if value == "" {
		return "personal_access_token"
	}
	return value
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
