package secretprovider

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

// Infisical is the first external adapter. It uses documented Universal Auth and v4 secret APIs.
type Infisical struct{}

func (Infisical) Type() string { return TypeInfisical }

func (Infisical) Capabilities() Capabilities {
	return Capabilities{BatchResolve: false, ListMetadata: true, VersionPinning: true, CustomCA: true, PrivateEndpoints: true}
}

func (Infisical) ValidateConfiguration(cfg PublicConfig, creds Credentials) error {
	switch cfg.Deployment {
	case DeployCloudUS:
		if cfg.BaseURL == "" {
			cfg.BaseURL = CloudUSURL
		}
		if strings.TrimRight(cfg.BaseURL, "/") != CloudUSURL {
			return fail(CategoryInvalidConfig, false)
		}
	case DeployCloudEU:
		if cfg.BaseURL == "" {
			cfg.BaseURL = CloudEUURL
		}
		if strings.TrimRight(cfg.BaseURL, "/") != CloudEUURL {
			return fail(CategoryInvalidConfig, false)
		}
	case DeploySelfHosted:
		if strings.TrimSpace(cfg.BaseURL) == "" {
			return fail(CategoryInvalidConfig, false)
		}
	default:
		return fail(CategoryInvalidConfig, false)
	}
	if cfg.AuthMethod == "" {
		cfg.AuthMethod = AuthUniversal
	}
	if cfg.AuthMethod != AuthUniversal {
		return fail(CategoryUnsupported, false)
	}
	if strings.TrimSpace(cfg.ClientID) == "" || strings.TrimSpace(creds.ClientSecret) == "" {
		return fail(CategoryInvalidConfig, false)
	}
	if len(cfg.ClientID) > 256 || len(creds.ClientSecret) > 4096 || len(cfg.CAPEM) > 64<<10 {
		return fail(CategoryInvalidConfig, false)
	}
	if cfg.OrganizationSlug != "" && (len(cfg.OrganizationSlug) < 1 || len(cfg.OrganizationSlug) > 64) {
		return fail(CategoryInvalidConfig, false)
	}
	return nil
}

func (a Infisical) Authenticate(ctx context.Context, cfg PublicConfig, creds Credentials, policy NetworkPolicy) (Session, Token, error) {
	if err := a.ValidateConfiguration(cfg, creds); err != nil {
		return nil, Token{}, err
	}
	base := cfg.BaseURL
	if cfg.Deployment == DeployCloudUS && base == "" {
		base = CloudUSURL
	}
	if cfg.Deployment == DeployCloudEU && base == "" {
		base = CloudEUURL
	}
	parsed, err := authorizeURL(ctx, base, policy)
	if err != nil {
		return nil, Token{}, err
	}
	client, err := newHTTPClient(policy, cfg.CAPEM)
	if err != nil {
		return nil, Token{}, err
	}
	session := &infisicalSession{base: parsed, client: client, policy: policy}
	token, err := session.login(ctx, cfg, creds)
	if err != nil {
		return nil, Token{}, err
	}
	session.token = token.AccessToken
	return session, token, nil
}

type infisicalSession struct {
	base   *url.URL
	client *http.Client
	policy NetworkPolicy
	token  string
}

func (s *infisicalSession) CloseIdleConnections() {
	if s != nil && s.client != nil {
		s.client.CloseIdleConnections()
	}
}

func (s *infisicalSession) login(ctx context.Context, cfg PublicConfig, creds Credentials) (Token, error) {
	body := map[string]string{"clientId": cfg.ClientID, "clientSecret": creds.ClientSecret}
	if cfg.OrganizationSlug != "" {
		body["organizationSlug"] = cfg.OrganizationSlug
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return Token{}, fail(CategoryInvalidConfig, false)
	}
	var response struct {
		AccessToken       string `json:"accessToken"`
		ExpiresIn         int    `json:"expiresIn"`
		AccessTokenMaxTTL int    `json:"accessTokenMaxTTL"`
		TokenType         string `json:"tokenType"`
	}
	if err := s.do(ctx, http.MethodPost, "/api/v1/auth/universal-auth/login", nil, payload, false, &response); err != nil {
		return Token{}, err
	}
	if response.AccessToken == "" || response.ExpiresIn <= 0 {
		return Token{}, fail(CategoryAuthFailed, false)
	}
	if response.TokenType != "" && !strings.EqualFold(response.TokenType, "Bearer") {
		return Token{}, fail(CategoryAuthFailed, false)
	}
	return Token{
		AccessToken: response.AccessToken,
		ExpiresAt:   time.Now().UTC().Add(time.Duration(response.ExpiresIn) * time.Second),
		MaxTTL:      time.Duration(response.AccessTokenMaxTTL) * time.Second,
	}, nil
}

func (s *infisicalSession) Ping(ctx context.Context) error {
	var response map[string]any
	return s.do(ctx, http.MethodGet, "/api/v1/identities/details", nil, nil, true, &response)
}

func (s *infisicalSession) ResolveSecret(ctx context.Context, ref Reference) (Resolved, error) {
	pathValue, err := NormalizePath(ref.Path)
	if err != nil {
		return Resolved{}, err
	}
	if !validExternalID(ref.Project) || !validSecretKey(ref.Key) || strings.TrimSpace(ref.Environment) == "" {
		return Resolved{}, fail(CategoryMapping, false)
	}
	query := url.Values{}
	query.Set("projectId", ref.Project)
	query.Set("environment", ref.Environment)
	query.Set("secretPath", pathValue)
	query.Set("type", "shared")
	query.Set("viewSecretValue", "true")
	query.Set("expandSecretReferences", "false")
	query.Set("includeImports", "false")
	if ref.Version != nil {
		query.Set("version", strconv.Itoa(*ref.Version))
	}
	var response struct {
		Secret struct {
			SecretKey   string  `json:"secretKey"`
			SecretValue *string `json:"secretValue"`
			Version     int     `json:"version"`
			SecretPath  string  `json:"secretPath"`
		} `json:"secret"`
	}
	if err := s.do(ctx, http.MethodGet, "/api/v4/secrets/"+url.PathEscape(ref.Key), query, nil, true, &response); err != nil {
		return Resolved{}, err
	}
	if response.Secret.SecretKey != ref.Key || response.Secret.SecretValue == nil {
		return Resolved{}, fail(CategoryNotFound, false)
	}
	if response.Secret.SecretPath != "" {
		got, err := NormalizePath(response.Secret.SecretPath)
		if err != nil || got != pathValue {
			return Resolved{}, fail(CategoryNotFound, false)
		}
	}
	return Resolved{Value: *response.Secret.SecretValue, Version: response.Secret.Version}, nil
}

func (s *infisicalSession) ListSecretMetadata(ctx context.Context, project, environment, secretPath string) ([]Metadata, error) {
	pathValue, err := NormalizePath(secretPath)
	if err != nil {
		return nil, err
	}
	query := url.Values{}
	query.Set("projectId", project)
	query.Set("environment", environment)
	query.Set("secretPath", pathValue)
	query.Set("viewSecretValue", "false")
	query.Set("expandSecretReferences", "false")
	query.Set("recursive", "false")
	query.Set("includeImports", "false")
	query.Set("includePersonalOverrides", "false")
	var response struct {
		Secrets []struct {
			SecretKey  string `json:"secretKey"`
			SecretPath string `json:"secretPath"`
			Version    int    `json:"version"`
		} `json:"secrets"`
	}
	if err := s.do(ctx, http.MethodGet, "/api/v4/secrets", query, nil, true, &response); err != nil {
		return nil, err
	}
	out := make([]Metadata, 0, len(response.Secrets))
	for _, item := range response.Secrets {
		itemPath := item.SecretPath
		if itemPath == "" {
			itemPath = pathValue
		}
		normalized, err := NormalizePath(itemPath)
		if err != nil {
			continue
		}
		out = append(out, Metadata{Key: item.SecretKey, Path: normalized, Environment: environment, Version: item.Version})
	}
	return out, nil
}

func (s *infisicalSession) ListProjects(ctx context.Context) ([]ExternalProject, error) {
	query := url.Values{}
	query.Set("type", "secret-manager")
	query.Set("includeRoles", "false")
	var response struct {
		Projects []struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			Slug         string `json:"slug"`
			Environments []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
				Slug string `json:"slug"`
			} `json:"environments"`
		} `json:"projects"`
	}
	if err := s.do(ctx, http.MethodGet, "/api/v1/projects", query, nil, true, &response); err != nil {
		return nil, err
	}
	out := make([]ExternalProject, 0, len(response.Projects))
	for _, item := range response.Projects {
		project := ExternalProject{ID: item.ID, Name: item.Name, Slug: item.Slug}
		for _, env := range item.Environments {
			project.Environments = append(project.Environments, ExternalEnvironment{ID: env.ID, Name: env.Name, Slug: env.Slug})
		}
		out = append(out, project)
	}
	return out, nil
}

func (s *infisicalSession) ListFolders(ctx context.Context, project, environment, secretPath string) ([]Folder, error) {
	pathValue, err := NormalizePath(secretPath)
	if err != nil {
		return nil, err
	}
	query := url.Values{}
	query.Set("projectId", project)
	query.Set("environment", environment)
	query.Set("path", pathValue)
	var response struct {
		Folders []struct {
			Name         string `json:"name"`
			RelativePath string `json:"relativePath"`
		} `json:"folders"`
	}
	if err := s.do(ctx, http.MethodGet, "/api/v2/folders", query, nil, true, &response); err != nil {
		return nil, err
	}
	out := make([]Folder, 0, len(response.Folders))
	for _, item := range response.Folders {
		child := item.RelativePath
		if child == "" {
			if pathValue == "/" {
				child = "/" + item.Name
			} else {
				child = pathValue + "/" + item.Name
			}
		}
		normalized, err := NormalizePath(child)
		if err != nil {
			continue
		}
		out = append(out, Folder{Name: item.Name, Path: normalized})
	}
	return out, nil
}

func (s *infisicalSession) do(ctx context.Context, method, apiPath string, query url.Values, body []byte, auth bool, dest any) error {
	endpoint := *s.base
	endpoint.Path = strings.TrimRight(s.base.Path, "/") + apiPath
	if query != nil {
		endpoint.RawQuery = query.Encode()
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint.String(), reader)
	if err != nil {
		return fail(CategoryInvalidConfig, false)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return classifyTransport(err)
	}
	defer resp.Body.Close()
	limited := io.LimitReader(resp.Body, maxResponseBytes+1)
	payload, err := io.ReadAll(limited)
	if err != nil {
		return failCause(CategoryUnavailable, true, err)
	}
	if len(payload) > maxResponseBytes {
		return fail(CategoryUnavailable, false)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		retry := &Error{Category: CategoryRateLimited, Retryable: true}
		if raw := resp.Header.Get("Retry-After"); raw != "" {
			if seconds, convErr := strconv.Atoi(raw); convErr == nil {
				retry.RetryAfter = seconds
			}
		}
		return retry
	}
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return fail(CategoryAuthFailed, true)
	case http.StatusForbidden:
		return fail(CategoryPermissionDenied, false)
	case http.StatusNotFound:
		return fail(CategoryNotFound, false)
	case http.StatusBadRequest:
		return fail(CategoryInvalidConfig, false)
	default:
		if resp.StatusCode >= 500 {
			return fail(CategoryUnavailable, true)
		}
		return fail(CategoryUnavailable, false)
	}
	if dest == nil || len(payload) == 0 {
		return nil
	}
	if err := json.Unmarshal(payload, dest); err != nil {
		return fail(CategoryUnavailable, false)
	}
	return nil
}
