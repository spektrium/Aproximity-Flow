//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/platform/health"
	"aproximity.dev/flow/internal/secretbridge"
	"aproximity.dev/flow/internal/secretprovider"
	"aproximity.dev/flow/internal/server"
	"aproximity.dev/flow/internal/variables"
)

func TestExternalSecretACLMatrix(t *testing.T) {
	dsn := disposableDatabase(t)
	ctx := context.Background()
	files, err := db.MigrationFS("")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Up(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	pool, err := db.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v1/auth/universal-auth/login":
			_ = json.NewEncoder(w).Encode(map[string]any{"accessToken": "issued-token", "expiresIn": 3600, "accessTokenMaxTTL": 3600, "tokenType": "Bearer"})
		case r.URL.Path == "/api/v1/identities/details":
			_ = json.NewEncoder(w).Encode(map[string]any{"identity": map[string]any{"id": "machine"}})
		case strings.HasPrefix(r.URL.Path, "/api/v4/secrets/"):
			_ = json.NewEncoder(w).Encode(map[string]any{"secret": map[string]any{"secretKey": "USED", "secretValue": "acl-canary-secret", "version": 1}})
		case r.URL.Path == "/api/v4/secrets":
			_ = json.NewEncoder(w).Encode(map[string]any{"secrets": []map[string]any{{"secretKey": "USED", "secretValue": "acl-canary-secret"}}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(upstream.Close)
	key := bytesRepeat()
	accounts, err := identity.NewService(pool, "local-bootstrap-token-1", time.Hour, 2*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	providers := &secretprovider.Store{Pool: pool, Accounts: accounts, Key: key, Metrics: &secretprovider.Metrics{}}
	projectVariables := &variables.Store{Pool: pool, Accounts: accounts, Key: key, External: secretbridge.Resolver{Store: providers}}
	handler := server.NewHandler(server.Options{
		Config: config.Config{Environment: config.EnvDevelopment, ReadyTimeout: time.Second},
		Logger: log, Store: health.NewPGStore(pool),
		Identity:  &identity.Handler{Service: accounts, Log: log},
		Variables: &variables.Handler{Store: projectVariables, Log: log},
		Providers: &secretprovider.Handler{Store: providers, Log: log},
	})
	csrf, csrfCookie := csrfToken(t, handler)
	adminSession := bootstrapAdmin(t, handler, csrf, csrfCookie)
	adminCookies := []http.Cookie{adminSession, csrfCookie}
	orgA := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations", map[string]string{"name": "Org A"}, adminCookies, csrf))
	orgB := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations", map[string]string{"name": "Org B"}, adminCookies, csrf))
	projectA := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations/"+orgA+"/projects", map[string]string{"name": "alpha"}, adminCookies, csrf))
	policy := call(t, handler, http.MethodPut, "/api/v1/admin/secret-provider-network-policy", map[string]any{
		"allow_private": false, "allow_http": true, "allow_loopback": true, "allowed_hosts": []string{},
	}, adminCookies, csrf)
	if policy.Code != http.StatusOK {
		t.Fatalf("policy %d %s", policy.Code, policy.Body.String())
	}
	created := call(t, handler, http.MethodPost, "/api/v1/organizations/"+orgA+"/secret-providers", map[string]any{
		"name": "A Infisical", "provider_type": "infisical", "client_secret": "client-secret-value",
		"public_config": map[string]string{"deployment": "self_hosted", "base_url": upstream.URL, "auth_method": "universal_auth", "client_id": "client"},
	}, adminCookies, csrf)
	if created.Code != http.StatusCreated || strings.Contains(created.Body.String(), "client-secret-value") || strings.Contains(created.Body.String(), "acl-canary-secret") {
		t.Fatalf("create %d %s", created.Code, created.Body.String())
	}
	var provider struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &provider); err != nil {
		t.Fatal(err)
	}
	mapped := call(t, handler, http.MethodPut, "/api/v1/secret-providers/"+provider.ID+"/mappings", map[string]any{
		"project_id": projectA, "external_project_id": "proj", "allowed_environments": []string{"prod"}, "allowed_path_prefixes": []string{"/"},
	}, adminCookies, csrf)
	if mapped.Code != http.StatusOK {
		t.Fatalf("mapping %d %s", mapped.Code, mapped.Body.String())
	}
	var mapping struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(mapped.Body.Bytes(), &mapping); err != nil {
		t.Fatal(err)
	}
	binding := call(t, handler, http.MethodPost, "/api/v1/projects/"+projectA+"/variables", map[string]any{
		"name": "USED", "kind": "secret", "source": "external", "delivery": "env",
		"provider_id": provider.ID, "mapping_id": mapping.ID, "external_environment": "prod",
		"external_path": "/", "external_key": "USED",
	}, adminCookies, csrf)
	if binding.Code != http.StatusCreated || strings.Contains(binding.Body.String(), "acl-canary-secret") {
		t.Fatalf("binding %d %s", binding.Code, binding.Body.String())
	}

	type actor struct {
		name     string
		username string
		session  http.Cookie
		manage   bool
		readMeta bool
	}
	makeUser := func(username, org, orgRole, projectRole string) actor {
		t.Helper()
		createdUser := call(t, handler, http.MethodPost, "/api/v1/users", map[string]string{
			"username": username, "email": username + "@example.com", "display_name": username, "platform_role": "member",
		}, adminCookies, csrf)
		var body struct {
			TemporaryPassword string `json:"temporary_password"`
		}
		if createdUser.Code != http.StatusCreated || json.Unmarshal(createdUser.Body.Bytes(), &body) != nil {
			t.Fatalf("user %s %d %s", username, createdUser.Code, createdUser.Body.String())
		}
		login := call(t, handler, http.MethodPost, "/api/v1/auth/login", map[string]string{"username": username, "password": body.TemporaryPassword}, []http.Cookie{csrfCookie}, csrf)
		if login.Code != http.StatusOK {
			t.Fatalf("login %s %d %s", username, login.Code, login.Body.String())
		}
		session := cookieNamed(t, login, "aflow_session")
		if org != "" {
			added := call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/members", map[string]string{"username": username, "role": orgRole}, adminCookies, csrf)
			if added.Code != http.StatusNoContent {
				t.Fatalf("member %s %d %s", username, added.Code, added.Body.String())
			}
		}
		if projectRole != "" {
			granted := call(t, handler, http.MethodPost, "/api/v1/projects/"+projectA+"/members", map[string]string{"username": username, "role": projectRole}, adminCookies, csrf)
			if granted.Code != http.StatusNoContent && granted.Code != http.StatusOK && granted.Code != http.StatusCreated {
				t.Fatalf("grant %s %d %s", username, granted.Code, granted.Body.String())
			}
		}
		manage := org == orgA && (orgRole == "owner" || orgRole == "admin")
		readMeta := manage || projectRole == "read" || projectRole == "write" || projectRole == "admin"
		return actor{name: username, username: username, session: session, manage: manage, readMeta: readMeta}
	}
	actors := []actor{
		{name: "platform-owner", session: adminSession, manage: true, readMeta: true},
		makeUser("orga-admin", orgA, "admin", ""),
		makeUser("orga-member", orgA, "member", ""),
		makeUser("proj-reader", orgA, "member", "read"),
		makeUser("proj-writer", orgA, "member", "write"),
		makeUser("orgb-owner", orgB, "owner", ""),
	}
	outsiderAdmin := call(t, handler, http.MethodPost, "/api/v1/users", map[string]string{
		"username": "outsider-admin", "email": "outsider-admin@example.com", "display_name": "Outsider", "platform_role": "admin",
	}, adminCookies, csrf)
	var outsider struct {
		TemporaryPassword string `json:"temporary_password"`
	}
	if outsiderAdmin.Code != http.StatusCreated || json.Unmarshal(outsiderAdmin.Body.Bytes(), &outsider) != nil {
		t.Fatalf("outsider %d %s", outsiderAdmin.Code, outsiderAdmin.Body.String())
	}
	outsiderLogin := call(t, handler, http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "outsider-admin", "password": outsider.TemporaryPassword}, []http.Cookie{csrfCookie}, csrf)
	actors = append(actors, actor{name: "platform-admin-outside-org", session: cookieNamed(t, outsiderLogin, "aflow_session")})

	for _, item := range actors {
		cookies := []http.Cookie{item.session, csrfCookie}
		got := call(t, handler, http.MethodGet, "/api/v1/secret-providers/"+provider.ID, nil, cookies)
		listed := call(t, handler, http.MethodGet, "/api/v1/organizations/"+orgA+"/secret-providers", nil, cookies)
		tested := call(t, handler, http.MethodPost, "/api/v1/secret-providers/"+provider.ID+"/test", map[string]any{}, cookies, csrf)
		rotated := call(t, handler, http.MethodPost, "/api/v1/secret-providers/"+provider.ID+"/rotate", map[string]any{"client_secret": "stolen"}, cookies, csrf)
		browse := call(t, handler, http.MethodGet, "/api/v1/projects/"+projectA+"/secret-provider-mappings/"+mapping.ID+"/browse?environment=prod&path=/", nil, cookies)
		vars := call(t, handler, http.MethodGet, "/api/v1/projects/"+projectA+"/variables", nil, cookies)
		for _, res := range []*httptest.ResponseRecorder{got, listed, tested, rotated, browse, vars} {
			if strings.Contains(res.Body.String(), "client-secret-value") || strings.Contains(res.Body.String(), "acl-canary-secret") || strings.Contains(res.Body.String(), "issued-token") {
				t.Fatalf("%s leaked a secret: %s", item.name, res.Body.String())
			}
		}
		if item.manage {
			if got.Code != http.StatusOK || listed.Code != http.StatusOK {
				t.Fatalf("%s manager denied %d %d", item.name, got.Code, listed.Code)
			}
			continue
		}
		if got.Code == http.StatusOK || listed.Code == http.StatusOK || tested.Code == http.StatusOK || rotated.Code == http.StatusOK {
			t.Fatalf("%s managed a foreign or unauthorized provider: get %d list %d test %d rotate %d", item.name, got.Code, listed.Code, tested.Code, rotated.Code)
		}
		if item.readMeta {
			if browse.Code != http.StatusOK {
				t.Fatalf("%s reader browse %d %s", item.name, browse.Code, browse.Body.String())
			}
			continue
		}
		if browse.Code == http.StatusOK {
			t.Fatalf("%s browsed secret metadata", item.name)
		}
	}
}
