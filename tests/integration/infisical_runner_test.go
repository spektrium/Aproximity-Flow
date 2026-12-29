//go:build integration && infisical

package integration

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/logs"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/secretbridge"
	"aproximity.dev/flow/internal/secretprovider"
	"aproximity.dev/flow/internal/server"
	"aproximity.dev/flow/internal/variables"
)

// Use the same disposable, high-entropy marker and identity as TestInfisicalLiveContract.
// Only the marker digest appears in the pipeline source. Never use production secrets.
func TestInfisicalRunner(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	env := func(name string) string {
		value := os.Getenv("AFLOW_INFISICAL_" + name)
		if value == "" {
			t.Fatalf("missing AFLOW_INFISICAL_%s", name)
		}
		return value
	}
	first, accounts, csrf, cookie := identityFixture(t)
	session := bootstrapAdmin(t, first, csrf, cookie)
	actor := userFrom(t, first, session)
	cookies := []http.Cookie{session, cookie}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	pool := accounts.Pool
	providers := &secretprovider.Store{Pool: pool, Accounts: accounts, Key: key, Metrics: &secretprovider.Metrics{}}
	vars := &variables.Store{Pool: pool, Accounts: accounts, Key: key, External: secretbridge.Resolver{Store: providers}}
	queue := &engine.Store{Pool: pool, Accounts: accounts, AttemptEnvironment: vars.ForAttempt}
	handler := server.NewHandler(server.Options{
		Config: config.Config{Environment: config.EnvDevelopment, RunnerAllowHTTP: true}, Logger: log,
		Identity:  &identity.Handler{Service: accounts, Log: log},
		Compiler:  &compiler.Handler{Store: &compiler.Store{Pool: pool, Accounts: accounts}, Log: log},
		Providers: &secretprovider.Handler{Store: providers, Log: log}, Variables: &variables.Handler{Store: vars, Log: log},
		Engine: &engine.Handler{Store: queue, Log: log}, Logs: &logs.Handler{Store: &logs.Store{Pool: pool, Accounts: accounts}, Log: log},
	})
	request := func(method, path string, body map[string]any, want int) string {
		t.Helper()
		response := call(t, handler, method, "/api/v1/"+path, body, cookies, csrf)
		if response.Code != want {
			t.Fatalf("%s %s HTTP %d", method, path, response.Code)
		}
		var result struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal("invalid response")
		}
		return result.ID
	}
	org := request("POST", "organizations", map[string]any{"name": "Lab"}, 201)
	project := request("POST", "organizations/"+org+"/projects", map[string]any{"name": "Probe"}, 201)
	request("PUT", "admin/secret-provider-network-policy", map[string]any{"allow_http": true, "allow_loopback": true, "allowed_hosts": []string{"127.0.0.1"}}, 200)
	provider := request("POST", "organizations/"+org+"/secret-providers", map[string]any{
		"name": "Lab", "provider_type": "infisical", "client_secret": env("CLIENT_SECRET"),
		"public_config": map[string]string{"deployment": "self_hosted", "base_url": env("URL"), "auth_method": "universal_auth", "client_id": env("CLIENT_ID")},
	}, 201)
	request("POST", "secret-providers/"+provider+"/test", map[string]any{}, 200)
	mapping := request("PUT", "secret-providers/"+provider+"/mappings", map[string]any{
		"project_id": project, "external_project_id": env("PROJECT_ID"), "allowed_environments": []string{"dev"}, "allowed_path_prefixes": []string{"/"},
	}, 200)
	request("POST", "projects/"+project+"/variables", map[string]any{
		"name": "USED", "kind": "secret", "source": "external", "delivery": "env", "provider_id": provider, "mapping_id": mapping, "external_environment": "dev", "external_path": "/", "external_key": "USED",
	}, 201)
	source := fmt.Sprintf(`version: 3
jobs:
  verify:
    image: alpine:3.22
    secrets: [USED]
    steps:
      - run: |
          test "$(printf '%%s' "$USED" | sha256sum | cut -d' ' -f1)" = "%x"
  isolated:
    image: alpine:3.22
    needs: [verify]
    steps:
      - run: test -z "$USED"
`, sha256.Sum256([]byte(env("SECRET_VALUE"))))
	request("POST", "projects/"+project+"/pipeline", map[string]any{"source": source}, 201)
	endpoint := httptest.NewServer(handler)
	defer endpoint.Close()
	dir := t.TempDir()
	buildRunnerAndServer(t, ctx, dir)
	id := mustParse(t, project)
	cfg := provisionRunner(t, ctx, queue, actor, id, "lab", endpoint.URL, dir, true)
	runner := exec.CommandContext(ctx, filepath.Join(dir, "runner"), "run", "--config", cfg)
	defer launchTestProcess(t, runner, filepath.Join(dir, "runner.log"))()
	run, _, err := queue.CreateRun(ctx, actor, id, "", "test", engine.RunMeta{Protected: true})
	if err != nil {
		t.Fatal(err)
	}
	awaitRunner(t, ctx, time.Minute, func() bool {
		got, err := queue.GetRun(ctx, actor, run.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status == "failed" || got.Status == "unknown" {
			t.Fatal(got.Status)
		}
		return got.Status == "succeeded"
	})
	awaitAttemptCleanup(t, ctx, queue)
}
