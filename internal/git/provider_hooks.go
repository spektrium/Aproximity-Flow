package git

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

func createProviderHook(ctx context.Context, client *http.Client, provider string, base *url.URL, token, owner, name, hookURL, secret string) (string, error) {
	if provider == "github" {
		body := map[string]any{
			"name": "web", "active": true, "events": []string{"push"},
			"config": map[string]string{"url": hookURL, "content_type": "json", "secret": secret, "insecure_ssl": "0"},
		}
		var created struct {
			ID int64 `json:"id"`
		}
		path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name) + "/hooks"
		if err := callBearer(ctx, client, http.MethodPost, base, token, path, body, &created); err != nil {
			return "", err
		}
		if created.ID == 0 {
			return "", ErrInvalid
		}
		return strconv.FormatInt(created.ID, 10), nil
	}
	body := map[string]any{
		"type": "gitea", "active": true, "events": []string{"push"},
		"config": map[string]string{"url": hookURL, "content_type": "json", "secret": secret},
	}
	var created struct {
		ID int64 `json:"id"`
	}
	path := "/api/v1/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name) + "/hooks"
	if err := call(ctx, client, http.MethodPost, base, token, path, body, &created); err != nil {
		return "", err
	}
	if created.ID == 0 {
		return "", ErrInvalid
	}
	return strconv.FormatInt(created.ID, 10), nil
}

func deleteProviderHook(ctx context.Context, client *http.Client, provider string, base *url.URL, token, owner, name, hookID string) error {
	if hookID == "" {
		return ErrInvalid
	}
	if provider == "github" {
		path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name) + "/hooks/" + url.PathEscape(hookID)
		return callBearer(ctx, client, http.MethodDelete, base, token, path, nil, nil)
	}
	path := "/api/v1/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name) + "/hooks/" + url.PathEscape(hookID)
	return call(ctx, client, http.MethodDelete, base, token, path, nil, nil)
}
