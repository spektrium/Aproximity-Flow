package secretprovider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestInfisicalLoginAndResolve(t *testing.T) {
	var logins atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/universal-auth/login":
			logins.Add(1)
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["clientSecret"] == "" {
				http.Error(w, "bad", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"accessToken": "token-1", "expiresIn": 3600, "accessTokenMaxTTL": 3600, "tokenType": "Bearer"})
		case "/api/v4/secrets/DEPLOY_PRIVATE_KEY":
			if r.Header.Get("Authorization") != "Bearer token-1" || r.URL.Query().Get("viewSecretValue") != "true" || r.URL.Query().Get("expandSecretReferences") != "false" || r.URL.Query().Get("includeImports") != "false" {
				http.Error(w, "denied", http.StatusForbidden)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"secret": map[string]any{"secretKey": "DEPLOY_PRIVATE_KEY", "secretValue": "line1\nline2\n", "version": 3}})
		case "/api/v4/secrets":
			if r.URL.Query().Get("viewSecretValue") != "false" {
				http.Error(w, "values", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"secrets": []map[string]any{{"secretKey": "DEPLOY_PRIVATE_KEY", "secretPath": "/infrastructure/ssh"}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	adapter := Infisical{}
	cfg := PublicConfig{Deployment: DeploySelfHosted, BaseURL: server.URL, AuthMethod: AuthUniversal, ClientID: "client"}
	session, token, err := adapter.Authenticate(context.Background(), cfg, Credentials{ClientSecret: "secret-value"}, NetworkPolicy{AllowHTTP: true, AllowLoopback: true})
	if err != nil || token.AccessToken == "" {
		t.Fatal(err)
	}
	resolved, err := session.ResolveSecret(context.Background(), Reference{Project: "project", Environment: "prod", Path: "/infrastructure/ssh", Key: "DEPLOY_PRIVATE_KEY"})
	if err != nil || resolved.Value != "line1\nline2\n" || resolved.Version != 3 {
		t.Fatalf("%q %v", resolved.Value, err)
	}
	items, err := session.ListSecretMetadata(context.Background(), "project", "prod", "/infrastructure/ssh")
	if err != nil || len(items) != 1 || items[0].Key != "DEPLOY_PRIVATE_KEY" {
		t.Fatal(err, items)
	}
	if logins.Load() != 1 {
		t.Fatal(logins.Load())
	}
}

func TestCredentialsDoNotStringify(t *testing.T) {
	if got := (Credentials{ClientSecret: "hidden"}).String(); got != "credentials{redacted}" {
		t.Fatal(got)
	}
	if got := (Token{AccessToken: "hidden"}).String(); got != "token{redacted}" {
		t.Fatal(got)
	}
}
