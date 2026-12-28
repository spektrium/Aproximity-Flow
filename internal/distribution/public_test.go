package distribution

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func syncOnce() sync.Once { return sync.Once{} }

type fixtureTransport struct {
	handler http.Handler
}

func (f fixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec.Result(), nil
}

func fixtureClient(t *testing.T, mutate func(http.ResponseWriter, *http.Request) bool) *http.Client {
	t.Helper()
	manifest, err := os.ReadFile("testdata/release-manifest-0.4.0.json")
	if err != nil {
		t.Fatal(err)
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if mutate != nil && mutate(w, r) {
			return
		}
		if strings.Contains(r.URL.Path, "/releases") && r.URL.Host == officialGitHubAPIHost {
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"tag_name": "v0.4.0", "draft": false, "prerelease": false, "assets": []map[string]any{
					{"name": "release-manifest.json", "size": len(manifest)},
					{"name": "aproximity-runner_0.4.0_amd64.deb", "size": 10},
					{"name": "aproximity-runner_0.4.0_arm64.deb", "size": 10},
					{"name": "aproximity-runner_0.4.0_linux_amd64.tar.gz", "size": 10},
					{"name": "aproximity-runner_0.4.0_linux_arm64.tar.gz", "size": 10},
					{"name": "compose.runner.yml", "size": 10},
					{"name": "SHA256SUMS", "size": 10},
				}},
				{"tag_name": "v0.3.6", "draft": false, "prerelease": false, "assets": []any{}},
				{"tag_name": "v0.4.1", "draft": false, "prerelease": true, "assets": []map[string]any{{"name": "release-manifest.json", "size": 10}}},
				{"tag_name": "v0.5.0", "draft": true, "prerelease": false, "assets": []map[string]any{{"name": "release-manifest.json", "size": 10}}},
			})
			return
		}
		if strings.HasSuffix(r.URL.Path, "/release-manifest.json") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(manifest)
			return
		}
		http.NotFound(w, r)
	})
	return &http.Client{Transport: fixtureTransport{handler: handler}}
}

func TestPublicManifestFixtureIsReadable(t *testing.T) {
	payload, err := os.ReadFile("testdata/release-manifest-0.4.0.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest PublicManifest
	if err := json.Unmarshal(payload, &manifest); err != nil {
		t.Fatal(err)
	}
	if err := manifest.Valid(); err != nil {
		t.Fatal(err)
	}
	if !manifest.Compatible(2, 3) {
		t.Fatal("0.4.0 should match protocol 2 and ABI 1-3")
	}
	if manifest.Compatible(1, 3) {
		t.Fatal("protocol mismatch accepted")
	}
}

func TestPublicCatalogRecommendsTheServerRelease(t *testing.T) {
	service := &Service{ServerVersion: "0.4.0", Protocol: 2, ModuleABIMax: 3, PublicHTTP: fixtureClient(t, nil)}
	view, err := service.InstallCatalog(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if !view.Available || view.Source != SourceGitHub || view.RecommendedVersion != "0.4.0" || view.Trust != TrustPublicChecksum {
		t.Fatalf("%+v", view)
	}
	doc := service.Instructions(Resolved{Channel: Field{Value: "stable"}}, view, "amd64")
	if !doc.Methods["deb"].Available || doc.Methods["apt"].Available || doc.Methods["deb"].NeedsGrant {
		t.Fatalf("%+v", doc.Methods)
	}
	if !strings.Contains(doc.Methods["deb"].Text, "sha256sum -c") || !strings.Contains(doc.Methods["deb"].Text, "set -eu") {
		t.Fatal(doc.Methods["deb"].Text)
	}
	if strings.Contains(doc.Methods["compose"].Env, ":latest") || !strings.Contains(doc.Methods["compose"].Env, "@sha256:") || !strings.Contains(doc.Methods["compose"].Text, "compose.runner.yml") {
		t.Fatal(doc.Methods["compose"].Env + doc.Methods["compose"].Text)
	}
	if !strings.Contains(doc.Methods["binary"].Text, "tar -tzf") {
		t.Fatal(doc.Methods["binary"].Text)
	}
}

func TestDevBuildDoesNotInventAPublishedRunner(t *testing.T) {
	service := &Service{ServerVersion: "dev", Protocol: 2, ModuleABIMax: 3, PublicHTTP: fixtureClient(t, nil)}
	view, err := service.InstallCatalog(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if view.Available || view.Detail != "dev_build" {
		t.Fatalf("%+v", view)
	}
	if view.DistributionURL != "" || view.ManifestURL != "" {
		t.Fatalf("public catalog wrote default URLs into settings: %+v", view)
	}
	if len(view.CompatibleVersions) != 1 || view.CompatibleVersions[0] != "0.4.0" {
		t.Fatalf("compatible %#v", view.CompatibleVersions)
	}
	chosen, err := service.InstallCatalog(context.Background(), "0.4.0")
	if err != nil || !chosen.Available || chosen.RecommendedVersion != "0.4.0" {
		t.Fatalf("%+v %v", chosen, err)
	}
	if chosen.DistributionURL != "" || chosen.ManifestURL != "" {
		t.Fatalf("selected public release wrote default URLs into settings: %+v", chosen)
	}
	if _, err := service.InstallCatalog(context.Background(), "0.4.5"); err != nil {
		t.Fatal(err)
	}
	missing, err := service.InstallCatalog(context.Background(), "0.4.5")
	if err != nil || missing.Available {
		t.Fatalf("unpublished version offered: %+v", missing)
	}
}

func TestCustomSourceDoesNotFallBackToGitHub(t *testing.T) {
	service := &Service{
		ServerVersion: "0.4.0", Protocol: 2, PublicHTTP: fixtureClient(t, nil),
		Env: Env{DistributionURL: "https://artifacts.example/flow"},
	}
	view, err := service.InstallCatalog(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if view.Source != SourceCustom || view.Available || view.Detail != "signing_key_required" {
		t.Fatalf("%+v", view)
	}
}

func TestPublicCatalogRejectsHTMLAndTamperedManifest(t *testing.T) {
	html := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasSuffix(r.URL.Path, "/release-manifest.json") {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>nope</html>"))
			return true
		}
		return false
	})
	service := &Service{ServerVersion: "0.4.0", Protocol: 2, ModuleABIMax: 3, PublicHTTP: html}
	view, err := service.InstallCatalog(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if view.Available {
		t.Fatal("html accepted")
	}

	tampered := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasSuffix(r.URL.Path, "/release-manifest.json") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"manifest_schema":2,"version":"0.4.0","channel":"stable","repository":"evil/repo","tag":"v0.4.0","runner_protocol":2,"module_abi":[1,2,3],"database_schema":35,"artifacts":{},"images":{}}`))
			return true
		}
		return false
	})
	service.PublicHTTP = tampered
	service.catalog = nil
	service.catalogOnce = syncOnce()
	view, err = service.InstallCatalog(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if view.Available {
		t.Fatal("tampered manifest accepted")
	}
}

func TestPublicCatalogDeduplicatesConcurrentReleaseLoads(t *testing.T) {
	var hits int
	var mu sync.Mutex
	client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) bool {
		if strings.Contains(r.URL.Path, "/releases") && r.URL.Host == officialGitHubAPIHost {
			mu.Lock()
			hits++
			mu.Unlock()
			time.Sleep(40 * time.Millisecond)
		}
		return false
	})
	service := &Service{ServerVersion: "0.4.0", Protocol: 2, ModuleABIMax: 3, PublicHTTP: client}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := service.InstallCatalog(context.Background(), ""); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	if hits != 1 {
		t.Fatalf("release catalog fetched %d times", hits)
	}
}

func TestPublicClientRejectsPrivateRedirects(t *testing.T) {
	if allowedPublicHost("127.0.0.1") || allowedPublicHost("169.254.169.254") || allowedPublicHost("evil.example") {
		t.Fatal("private host allowed")
	}
	if !allowedPublicHost("github.com") || !allowedPublicHost("release-assets.githubusercontent.com") {
		t.Fatal("official host rejected")
	}
}

func TestFailClosedDebStopsBeforeInstall(t *testing.T) {
	command, err := publicDebCommand("0.4.0", "amd64", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(command, "set -eu") || strings.Contains(command, "curl | bash") {
		t.Fatal(command)
	}
}
