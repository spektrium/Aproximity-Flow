package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"gopkg.in/yaml.v3"

	"aproximity.dev/flow/internal/artifacts"
	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/deploy"
	"aproximity.dev/flow/internal/distribution"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/git"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/logs"
	"aproximity.dev/flow/internal/secretprovider"
	"aproximity.dev/flow/internal/tfstate"
	"aproximity.dev/flow/internal/variables"
	"aproximity.dev/flow/schemas"
)

// A relative path without the API prefix can reach the SPA instead of the API.
// Check documented operations against the actual router, including subrouters.
func TestOpenAPIOperationsAreMounted(t *testing.T) {
	var spec struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(schemas.OpenAPI, &spec); err != nil {
		t.Fatal(err)
	}
	api := NewHandler(Options{
		Identity: &identity.Handler{}, Compiler: &compiler.Handler{}, Engine: &engine.Handler{},
		Logs: &logs.Handler{}, Git: &git.Handler{}, Variables: &variables.Handler{}, Providers: &secretprovider.Handler{},
		Artifacts: &artifacts.Handler{}, Distribution: &distribution.Handler{},
		Deployments: &deploy.Handler{}, States: &tfstate.Handler{Store: &tfstate.Store{}},
	})
	routes := make(map[string]bool)
	err := chi.Walk(api.(chi.Routes), func(method, path string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routes[method+" "+strings.TrimSuffix(path, "/")] = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for key := range routes {
		method, path, _ := strings.Cut(key, " ")
		if strings.Contains(path, "/integrations") || strings.Contains(path, "/source-switch") || strings.HasPrefix(path, "/hooks/") {
			if spec.Paths[path][strings.ToLower(method)] == nil {
				t.Errorf("undocumented Git operation %s", key)
			}
		}
	}
	count := 0
	for path, methods := range spec.Paths {
		for method := range methods {
			switch method {
			case "get", "post", "delete", "patch", "put", "head", "options", "trace":
				count++
				key := strings.ToUpper(method) + " " + strings.TrimSuffix(path, "/")
				if !routes[key] {
					t.Errorf("unmounted OpenAPI operation %s", key)
				}
			}
		}
	}
	if count == 0 {
		t.Fatal("empty OpenAPI document")
	}
	t.Logf("%d documented operations, %d registered method/path pairs", count, len(routes))
}
