//go:build integration

package integration

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/git"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/platform/health"
	"aproximity.dev/flow/internal/server"
	"aproximity.dev/flow/internal/variables"
)

func TestGitDefinitionLaunchUsesTheCommit(t *testing.T) {
	const shaA = "0123456789abcdef0123456789abcdef01234567"
	const shaB = "abcdef0123456789abcdef0123456789abcdef01"
	const shaDocs = "3333333333333333333333333333333333333333"
	const shaBackend = "4444444444444444444444444444444444444444"
	commitYAML := `version: 2
name: from-commit
on:
  push:
    branches: [main]
inputs:
  publish:
    type: boolean
    default: false
  image_tag:
    type: string
    default: dev
  replicas:
    type: integer
    default: 1
  ratio:
    type: number
    default: 1.5
  channel:
    type: choice
    options: [stable, edge]
    default: stable
  flags:
    type: multi_choice
    options: [a, b]
    default: [a]
jobs:
  build:
    image: alpine:3.22
    runner:
      tags: [linux]
    run: echo from-commit
`
	releaseYAML := `version: 2
name: release
on:
  manual: true
jobs:
  publish:
    image: alpine:3.22
    run: echo release
`
	newerYAML := `version: 2
name: newer
on:
  manual: true
jobs:
  build:
    image: alpine:3.22
    run: echo newer-commit
`
	filteredYAML := strings.Replace(commitYAML, "    branches: [main]", "    branches: [main]\n    paths: {include: [backend/**]}", 1)
	files := map[string]string{
		shaDocs + ":.flow.yaml":                filteredYAML,
		shaBackend + ":.flow.yaml":             filteredYAML,
		shaA + ":.flow.yaml":                   commitYAML,
		shaA + ":.flow/pipelines/release.yaml": releaseYAML,
		shaB + ":.flow/pipelines/release.yaml": releaseYAML,
		shaB + ":.flow.yaml":                   newerYAML,
	}
	var failRead atomic.Int32
	var tip atomic.Value
	var onSecondTip atomic.Pointer[func()]
	var tipReads atomic.Int32
	tip.Store(shaA)
	var gitServer *httptest.Server
	gitServer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token gitea-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/version":
			_, _ = w.Write([]byte(`{"version":"test"}`))
		case "/api/v1/user":
			_, _ = w.Write([]byte(`{"login":"ada"}`))
		case "/api/v1/repos/ada/flow":
			_, _ = w.Write([]byte(`{"id":1,"clone_url":"` + gitServer.URL + `/ada/flow.git"}`))
		case "/api/v1/user/repos":
			_, _ = w.Write([]byte(`[{"id":1,"name":"flow","owner":{"login":"ada"},"clone_url":"` + gitServer.URL + `/ada/flow.git","default_branch":"main"}]`))
		case "/api/v1/repos/ada/flow/branches/main":
			if onSecondTip.Load() != nil && tipReads.Add(1)%2 == 0 {
				fn := onSecondTip.Swap(nil)
				(*fn)()
			}
			_, _ = w.Write([]byte(`{"commit":{"id":"` + tip.Load().(string) + `"}}`))
		case "/api/v1/repos/ada/flow/branches/other":
			_, _ = w.Write([]byte(`{"commit":{"id":"` + shaB + `"}}`))
		default:
			const repo = "/api/v1/repos/ada/flow/"
			blob := func(source string) string {
				return fmt.Sprintf("%x", sha1.Sum([]byte(fmt.Sprintf("blob %d\x00%s", len(source), source))))
			}
			switch {
			case strings.HasPrefix(r.URL.Path, repo+"git/commits/"):
				sha := strings.TrimPrefix(r.URL.Path, repo+"git/commits/")
				_, _ = fmt.Fprintf(w, `{"sha":"%s","commit":{"tree":{"sha":"%s"}}}`, sha, sha)
			case strings.HasPrefix(r.URL.Path, repo+"git/trees/"):
				sha := strings.TrimPrefix(r.URL.Path, repo+"git/trees/")
				entries := []map[string]string{}
				add := func(path, source string) {
					entries = append(entries, map[string]string{"type": "blob", "mode": "100644", "path": path, "sha": blob(source)})
				}
				for key, source := range files {
					if path, ok := strings.CutPrefix(key, sha+":"); ok {
						add(path, source)
					}
				}
				if sha == shaDocs {
					add("docs/notes.md", "docs")
				}
				if sha == shaBackend {
					add("backend/service.go", "go")
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"sha": sha, "tree": entries, "total_count": len(entries), "truncated": false})
			case strings.HasPrefix(r.URL.Path, repo+"contents/"):
				if status := failRead.Load(); status != 0 {
					w.WriteHeader(int(status))
					return
				}
				path := strings.TrimPrefix(r.URL.Path, repo+"contents/")
				source, ok := files[r.URL.Query().Get("ref")+":"+path]
				if !ok {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"type": "file", "encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte(source)), "size": len(source), "path": path, "sha": blob(source)})
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}
	}))
	defer gitServer.Close()

	dsn := disposableDatabase(t)
	ctx := context.Background()
	migrations, err := db.MigrationFS("")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Up(ctx, dsn, migrations); err != nil {
		t.Fatal(err)
	}
	pool, err := db.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	accounts, err := identity.NewService(pool, "local-bootstrap-token-1", time.Hour, 2*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	key := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32}
	projectVariables := &variables.Store{Pool: pool, Accounts: accounts, Key: key}
	queue := &engine.Store{Pool: pool, Accounts: accounts, Environment: projectVariables.ForJob}
	connections := &git.Store{Pool: pool, Accounts: accounts, Engine: queue, Key: key, Allow: []string{"127.0.0.1"}}
	documents := &compiler.Store{Pool: pool, Accounts: accounts}
	connections.Documents = documents
	queue.Documents = documents
	queue.Resolve = connections.ResolveRef
	queue.ReadFile = connections.ReadPipelineFile
	handler := server.NewHandler(server.Options{
		Config:    config.Config{Environment: config.EnvDevelopment, ReadyTimeout: time.Second},
		Logger:    log,
		Store:     health.NewPGStore(pool),
		Identity:  &identity.Handler{Service: accounts, Log: log},
		Compiler:  &compiler.Handler{Store: documents, Log: log, Git: definitionFiles{connections}},
		Engine:    &engine.Handler{Store: queue, Log: log},
		Git:       &git.Handler{Store: connections, Log: log},
		Variables: &variables.Handler{Store: projectVariables, Log: log},
	})
	csrf, csrfCookie := csrfToken(t, handler)
	session := bootstrapAdmin(t, handler, csrf, csrfCookie)
	cookies := []http.Cookie{session, csrfCookie}
	org := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations", map[string]string{"name": "Platform"}, cookies, csrf))
	project := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/projects", map[string]string{"name": "flow"}, cookies, csrf))
	created := call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/integrations", map[string]string{
		"provider": "gitea", "name": "origin", "base_url": gitServer.URL, "token": "gitea-token",
	}, cookies, csrf)
	if created.Code != http.StatusCreated {
		t.Fatalf("integration %d %s", created.Code, created.Body.String())
	}
	var conn struct {
		ID            string `json:"id"`
		WebhookSecret string `json:"webhook_secret"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &conn); err != nil {
		t.Fatal(err)
	}
	if imported := call(t, handler, http.MethodPost, "/api/v1/integrations/"+conn.ID+"/import", map[string]string{"external_id": "1", "project_id": project}, cookies, csrf); imported.Code != http.StatusNoContent {
		t.Fatalf("import %d %s", imported.Code, imported.Body.String())
	}
	if set := call(t, handler, http.MethodPut, "/api/v1/projects/"+project+"/protected-refs", map[string]any{"refs": []string{"refs/heads/main"}}, cookies, csrf); set.Code != http.StatusOK {
		t.Fatalf("refs %d %s", set.Code, set.Body.String())
	}
	if secret := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/variables", map[string]any{"name": "TOKEN", "value": "supersecretvalue", "protected": true}, cookies, csrf); secret.Code != http.StatusCreated {
		t.Fatalf("secret %d %s", secret.Code, secret.Body.String())
	}

	found := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/definitions/discover", map[string]string{"ref": "refs/heads/main"}, cookies, csrf)
	if found.Code != http.StatusOK {
		t.Fatalf("discover %d %s", found.Code, found.Body.String())
	}
	var discovery struct {
		SHA         string                `json:"sha"`
		Definitions []compiler.Definition `json:"definitions"`
	}
	if err := json.Unmarshal(found.Body.Bytes(), &discovery); err != nil || discovery.SHA != shaA || len(discovery.Definitions) != 2 {
		t.Fatalf("discovery %+v %s", discovery, found.Body.String())
	}
	var runs int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_runs WHERE project_id = $1`, project).Scan(&runs); err != nil || runs != 0 {
		t.Fatalf("discover started %d runs", runs)
	}
	var gitID string
	for _, item := range discovery.Definitions {
		if item.Path == ".flow.yaml" && item.Source == "git" {
			gitID = item.ID.String()
		}
	}
	if gitID == "" {
		t.Fatal("git definition missing")
	}
	files[shaA+":.flow/pipelines/release.yaml"] = "version: 2\nname: release\njobs:\n  configure_after_apply:\n    image: alpine:3.22\n    run: echo bad\n"
	broken := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/definitions/discover", map[string]string{"ref": "refs/heads/main"}, cookies, csrf)
	if broken.Code != http.StatusOK || !strings.Contains(broken.Body.String(), "configure_after_apply") {
		t.Fatalf("partial discovery %d %s", broken.Code, broken.Body.String())
	}
	listedBroken := call(t, handler, http.MethodGet, "/api/v1/projects/"+project+"/definitions", nil, cookies)
	if listedBroken.Code != http.StatusOK || strings.Contains(listedBroken.Body.String(), `"path":".flow/pipelines/release.yaml","name":"release.yaml"`) {
		t.Fatalf("invalid document renamed or missing from list %d %s", listedBroken.Code, listedBroken.Body.String())
	}
	var releaseMissing bool
	if err := pool.QueryRow(ctx, `SELECT missing FROM pipeline_definitions WHERE project_id = $1 AND path = '.flow/pipelines/release.yaml'`, project).Scan(&releaseMissing); err != nil || releaseMissing {
		t.Fatalf("invalid document marked missing: %v %v", releaseMissing, err)
	}
	var releaseID string
	if err := pool.QueryRow(ctx, `SELECT id FROM pipeline_definitions WHERE project_id = $1 AND path = '.flow/pipelines/release.yaml'`, project).Scan(&releaseID); err != nil {
		t.Fatal(err)
	}
	badPreview := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/launch-preview", map[string]string{"definition_id": releaseID, "ref": "refs/heads/main"}, cookies, csrf)
	if badPreview.Code == http.StatusOK || !strings.Contains(badPreview.Body.String(), "configure_after_apply") || !strings.Contains(badPreview.Body.String(), ".flow/pipelines/release.yaml") {
		t.Fatalf("invalid launch preview %d %s", badPreview.Code, badPreview.Body.String())
	}
	files[shaA+":.flow/pipelines/release.yaml"] = releaseYAML
	if restored := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/definitions/discover", map[string]string{"ref": "refs/heads/main"}, cookies, csrf); restored.Code != http.StatusOK {
		t.Fatalf("restore discovery %d %s", restored.Code, restored.Body.String())
	}
	admin := userFrom(t, handler, session)
	reader, _, err := accounts.CreateUser(ctx, admin, "reader", "reader@example.com", "Reader", "member", "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := accounts.AddMember(ctx, admin, uuid.MustParse(org), "reader", "member", "test"); err != nil {
		t.Fatal(err)
	}
	if err := accounts.GrantProject(ctx, admin, uuid.MustParse(project), "reader", "read", "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := documents.ApplyGitFiles(ctx, reader.ID, uuid.MustParse(project), shaA, nil, "test"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("read-only discovery returned %v", err)
	}
	managed := "version: 2\nname: managed\non:\n  manual: true\njobs:\n  build:\n    image: alpine:3.22\n    run: echo managed\n"
	if saved := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipeline", map[string]string{"source": managed}, cookies, csrf); saved.Code != http.StatusCreated {
		t.Fatalf("managed %d %s", saved.Code, saved.Body.String())
	}

	preview := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/launch-preview", map[string]string{"definition_id": gitID, "ref": "refs/heads/main"}, cookies, csrf)
	if preview.Code != http.StatusOK || !strings.Contains(preview.Body.String(), "echo from-commit") || strings.Contains(preview.Body.String(), "echo managed") || strings.Contains(preview.Body.String(), "supersecretvalue") {
		t.Fatalf("preview %d %s", preview.Code, preview.Body.String())
	}
	if !strings.Contains(preview.Body.String(), `"protected":true`) || !strings.Contains(preview.Body.String(), `"name":"TOKEN"`) {
		t.Fatalf("trust preview %s", preview.Body.String())
	}
	if bare := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipelines", map[string]any{"definition_id": gitID}, cookies, csrf); bare.Code != http.StatusConflict {
		t.Fatalf("git without ref %d %s", bare.Code, bare.Body.String())
	}
	if stale := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipelines", map[string]any{"definition_id": gitID, "ref": "refs/heads/other", "expected_sha": shaA}, cookies, csrf); stale.Code != http.StatusConflict || !strings.Contains(stale.Body.String(), `"launch_changed"`) {
		t.Fatalf("stale preview %d %s", stale.Code, stale.Body.String())
	}
	launched := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipelines", map[string]any{
		"definition_id": gitID,
		"ref":           "refs/heads/main",
		"expected_sha":  shaA,
		"inputs": map[string]any{
			"publish": true, "image_tag": "rc", "replicas": 3, "ratio": 2.5, "channel": "edge", "flags": []string{"b"},
		},
	}, cookies, csrf)
	if launched.Code != http.StatusCreated {
		t.Fatalf("launch %d %s", launched.Code, launched.Body.String())
	}
	var run engine.Run
	if err := json.Unmarshal(launched.Body.Bytes(), &run); err != nil || run.SHA != shaA || !run.Protected || run.TrustReason != "manual_protected_ref" {
		t.Fatalf("run %+v %v", run, err)
	}
	var source string
	var compiled []byte
	if err := pool.QueryRow(ctx, `
		SELECT s.source_yaml, s.compiled
		FROM pipeline_runs r JOIN pipeline_snapshots s ON s.id = r.snapshot_id
		WHERE r.id = $1`, run.ID).Scan(&source, &compiled); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(source, "echo from-commit") || strings.Contains(source, "echo managed") || strings.Contains(string(compiled), "supersecretvalue") {
		t.Fatalf("snapshot used the wrong document: %s", source)
	}
	if !strings.Contains(string(compiled), `"value": "rc"`) || !strings.Contains(string(compiled), `"value": true`) || !strings.Contains(string(compiled), `"value": 3`) {
		t.Fatalf("inputs %s", compiled)
	}
	var latest string
	if err := pool.QueryRow(ctx, `SELECT source_yaml FROM pipeline_snapshots WHERE project_id = $1 AND role = 'configuration' ORDER BY created_at DESC LIMIT 1`, project).Scan(&latest); err != nil || !strings.Contains(latest, "echo managed") {
		t.Fatalf("latest configuration changed: %s %v", latest, err)
	}

	body := []byte(`{"after":"` + shaA + `","ref":"refs/heads/main","sender":{"login":"maintainer"},"repository":{"id":1}}`)
	if hooked := postHook(t, handler, conn.ID, conn.WebhookSecret, "delivery-defs", body); hooked.Code != http.StatusAccepted {
		t.Fatalf("hook %d %s", hooked.Code, hooked.Body.String())
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_runs WHERE project_id = $1`, project).Scan(&runs); err != nil || runs != 2 {
		t.Fatalf("webhook runs %d %v", runs, err)
	}
	if again := postHook(t, handler, conn.ID, conn.WebhookSecret, "delivery-defs", body); again.Code != http.StatusOK {
		t.Fatalf("replay %d %s", again.Code, again.Body.String())
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_runs WHERE project_id = $1`, project).Scan(&runs); err != nil || runs != 2 {
		t.Fatalf("replay runs %d", runs)
	}

	delete(files, shaB+":.flow.yaml")
	if other := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/definitions/discover", map[string]string{"ref": "refs/heads/other"}, cookies, csrf); other.Code != http.StatusConflict {
		t.Fatalf("noncanonical discovery: %d", other.Code)
	}
	tip.Store(shaB)
	discover := func() *httptest.ResponseRecorder {
		return call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/definitions/discover", map[string]string{"ref": "refs/heads/main"}, cookies, csrf)
	}
	removed := discover()
	if removed.Code != http.StatusOK {
		t.Fatalf("rediscover %d %s", removed.Code, removed.Body.String())
	}
	listed := call(t, handler, http.MethodGet, "/api/v1/projects/"+project+"/definitions", nil, cookies)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), `"missing":true`) {
		t.Fatalf("missing %d %s", listed.Code, listed.Body.String())
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_runs WHERE project_id = $1`, project).Scan(&runs); err != nil || runs != 2 {
		t.Fatalf("history %d", runs)
	}
	if gone := call(t, handler, http.MethodPost, "/api/v1/projects/"+project+"/pipelines", map[string]any{"definition_id": gitID, "ref": "refs/heads/other"}, cookies, csrf); gone.Code != http.StatusConflict {
		t.Fatalf("missing launch %d %s", gone.Code, gone.Body.String())
	}
	for _, push := range []struct {
		id, head, detail string
		wantRuns         int
	}{
		{id: "paths-docs", head: shaDocs, detail: "path_filtered", wantRuns: 2},
		{id: "paths-backend", head: shaBackend, detail: "started", wantRuns: 3},
	} {
		body := []byte(`{"before":"` + shaA + `","after":"` + push.head + `","forced":true,"size":100,"commits":[],"ref":"refs/heads/main","repository":{"id":1}}`)
		if hooked := postHook(t, handler, conn.ID, conn.WebhookSecret, push.id, body); hooked.Code != http.StatusAccepted {
			t.Fatalf("%s hook %d %s", push.id, hooked.Code, hooked.Body.String())
		}
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_runs WHERE project_id = $1`, project).Scan(&runs); err != nil || runs != push.wantRuns {
			t.Fatalf("%s has %d runs: %v", push.id, runs, err)
		}
		var detail string
		if err := pool.QueryRow(ctx, `SELECT detail FROM webhook_deliveries WHERE integration_id = $1 AND delivery_id = $2`, conn.ID, push.id).Scan(&detail); err != nil || detail != push.detail {
			t.Fatalf("%s detail %q: %v", push.id, detail, err)
		}
	}

	t.Run("invalid revision cannot reuse the previous plan", func(t *testing.T) {
		const good = "5555555555555555555555555555555555555555"
		const bad = "6666666666666666666666666666666666666666"
		const mixed = "7777777777777777777777777777777777777777"
		const fixed = "8888888888888888888888888888888888888888"
		scheduled := strings.Replace(commitYAML, "  push:", "  schedule:\n    - cron: \"30 2 * * *\"\n  push:", 1)
		files[good+":.flow.yaml"] = scheduled
		files[bad+":.flow.yaml"] = "version: ["
		files[bad+":.flow/pipelines/release.yaml"] = releaseYAML
		files[mixed+":.flow.yaml"] = "version: ["
		files[mixed+":.flow/pipelines/release.yaml"] = strings.Replace(releaseYAML, "manual: true", "push: {branches: [main]}", 1)
		files[fixed+":.flow.yaml"] = scheduled

		deliver := func(sha, id, wantDetail string, wantRuns int, wantActive bool) {
			t.Helper()
			body := []byte(`{"after":"` + sha + `","ref":"refs/heads/main","repository":{"id":1}}`)
			if w := postHook(t, handler, conn.ID, conn.WebhookSecret, id, body); w.Code != http.StatusAccepted {
				t.Fatalf("%s hook %d %s", id, w.Code, w.Body.String())
			}
			var detail string
			var count int
			if err := pool.QueryRow(ctx, `
				SELECT detail, (SELECT count(*) FROM pipeline_runs WHERE project_id = $1 AND sha = $2)
				FROM webhook_deliveries WHERE integration_id = $3 AND delivery_id = $4`,
				project, sha, conn.ID, id).Scan(&detail, &count); err != nil {
				t.Fatal(err)
			}
			if detail != wantDetail || count != wantRuns {
				t.Errorf("%s detail=%s runs=%d, want %s and %d", id, detail, count, wantDetail, wantRuns)
			}
			// Webhook admission above must work even before catalog reconciliation.
			tip.Store(sha)
			if w := discover(); w.Code != http.StatusOK {
				t.Fatalf("canonical discovery: %d %s", w.Code, w.Body.String())
			}
			var linked, active bool
			if err := pool.QueryRow(ctx, `
				SELECT snapshot_id IS NOT NULL,
				       EXISTS (SELECT FROM pipeline_schedules WHERE definition_id = d.id AND active)
				FROM pipeline_definitions d
				WHERE id = $1 AND commit_sha = $2 AND NOT missing AND name = 'from-commit'`,
				gitID, sha).Scan(&linked, &active); err != nil {
				t.Fatal(err)
			}
			if linked != wantActive || active != wantActive {
				t.Errorf("%s snapshot linked=%t schedule active=%t, want both %t", id, linked, active, wantActive)
			}
		}
		deliver(good, "scheduled", "started", 1, true)
		deliver(bad, "invalid", "invalid_document", 0, false)
		deliver(mixed, "mixed", "started", 1, false)
		var launchedID string
		if err := pool.QueryRow(ctx, `SELECT definition_id FROM pipeline_runs WHERE project_id = $1 AND sha = $2`, project, mixed).Scan(&launchedID); err != nil || launchedID != releaseID {
			t.Fatalf("expected only the valid sibling, got %s: %v", launchedID, err)
		}
		deliver(fixed, "repaired", "started", 1, true)
		var historical string
		if err := pool.QueryRow(ctx, `
			SELECT s.source_yaml FROM pipeline_runs r JOIN pipeline_snapshots s ON s.id = r.snapshot_id
			WHERE r.project_id = $1 AND r.sha = $2`, project, good).Scan(&historical); err != nil || historical != scheduled {
			t.Fatalf("previous run lost its original source: %v", err)
		}
	})
	t.Run("events cannot replace the canonical document or cron", func(t *testing.T) {
		const feature = "9999999999999999999999999999999999999999"
		const invalid = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		const absent = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		const older = "cccccccccccccccccccccccccccccccccccccccc"
		branch := strings.ReplaceAll(strings.Replace(commitYAML, "  push:", "  schedule:\n    - cron: \"15 4 * * *\"\n  push:", 1), "[main]", "[topic]")
		files[feature+":.flow.yaml"] = strings.ReplaceAll(branch, "from-commit", "feature")
		files[invalid+":.flow.yaml"] = "version: ["
		files[older+":.flow.yaml"] = commitYAML
		state := func() string {
			t.Helper()
			var result string
			err := pool.QueryRow(ctx, `SELECT jsonb_build_array(
				(SELECT jsonb_agg(to_jsonb(d) ORDER BY id) FROM pipeline_definitions d WHERE project_id=$1),
				(SELECT jsonb_agg(to_jsonb(s) ORDER BY id) FROM pipeline_schedules s WHERE project_id=$1),
				(SELECT jsonb_agg(id ORDER BY id) FROM pipeline_snapshots WHERE project_id=$1 AND role='configuration'))::text`, project).Scan(&result)
			if err != nil {
				t.Fatal(err)
			}
			return result
		}
		before := state()
		failRead.Store(http.StatusNotFound)
		incomplete := discover()
		failRead.Store(0)
		if incomplete.Code != http.StatusConflict || !strings.Contains(incomplete.Body.String(), "files_unavailable") || state() != before {
			t.Fatal("missing listed blob must abort discovery without changing catalog or schedules")
		}
		for _, tc := range []struct {
			id, ref, sha string
			runs         int
		}{
			{"topic-invalid", "topic", invalid, 0}, {"topic-valid", "topic", feature, 1},
			{"topic-empty", "topic", absent, 0}, {"late-main", "main", older, 1},
		} {
			body := []byte(`{"after":"` + tc.sha + `","ref":"refs/heads/` + tc.ref + `","repository":{"id":1,"default_branch":"topic"}}`)
			for _, want := range []int{http.StatusAccepted, http.StatusOK} {
				if w := postHook(t, handler, conn.ID, conn.WebhookSecret, tc.id, body); w.Code != want {
					t.Fatalf("%s: %d %s", tc.id, w.Code, w.Body.String())
				}
				if state() != before {
					t.Errorf("%s changed definitions, schedules or configuration snapshots", tc.id)
				}
			}
			var got int
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_runs WHERE project_id=$1 AND sha=$2`, project, tc.sha).Scan(&got); err != nil || got != tc.runs {
				t.Errorf("%s: %d runs, want %d: %v", tc.id, got, tc.runs, err)
			}
		}
		var sha, digest, source string
		if err := pool.QueryRow(ctx, `SELECT r.sha,s.digest,s.source_yaml FROM pipeline_runs r JOIN pipeline_snapshots s ON r.snapshot_id=s.id WHERE r.project_id=$1 AND r.git_ref='refs/heads/topic'`, project).Scan(&sha, &digest, &source); err != nil {
			t.Fatal(err)
		}
		want, err := compiler.Compile([]byte(files[feature+":.flow.yaml"]))
		if err != nil || sha != feature || digest != want.Digest || source != files[feature+":.flow.yaml"] {
			t.Fatalf("wrong event snapshot: %s %s %v", sha, digest, err)
		}
	})
	t.Run("durable delivery retries a whole document set", func(t *testing.T) {
		const sha = "dddddddddddddddddddddddddddddddddddddddd"
		files[sha+":.flow.yaml"] = commitYAML
		files[sha+":.flow/pipelines/second.yaml"] = strings.ReplaceAll(commitYAML, "from-commit", "second")
		files[sha+":.flow/pipelines/invalid.yaml"] = ""
		connections.AsyncDeliveries = true
		defer func() { connections.AsyncDeliveries = false }()
		body := []byte(`{"after":"` + sha + `","ref":"refs/heads/main","repository":{"id":1},"discard":"must-not-persist"}`)
		post := func(id string, b []byte) int { return postHook(t, handler, conn.ID, conn.WebhookSecret, id, b).Code }
		query := func(query string, args ...any) int {
			t.Helper()
			var count int
			if err := pool.QueryRow(ctx, query, args...).Scan(&count); err != nil {
				t.Fatal(err)
			}
			return count
		}
		exec := func(query string) {
			t.Helper()
			if _, err := pool.Exec(ctx, query); err != nil {
				t.Fatal(err)
			}
		}
		if code := post("batch", body); code != 202 {
			t.Fatalf("accept %d", code)
		}
		if query(`SELECT count(*) FROM webhook_deliveries WHERE delivery_id='batch' AND detail='queued' AND facts::text NOT LIKE '%must-not-persist%' AND attempts=0`) != 1 {
			t.Fatal("ACK without durable sanitized receipt")
		}
		if code := post("batch", append(body, ' ')); code != 409 || query(`SELECT count(*) FROM audit_events WHERE action='git.delivery.conflict' AND project_id=$1`, project) != 1 {
			t.Fatalf("conflict %d", code)
		}
		var replays sync.WaitGroup
		for range 50 {
			replays.Go(func() {
				if code := post("batch", body); code != 200 {
					t.Errorf("duplicate %d", code)
				}
			})
		}
		replays.Wait()
		newWorker := func() *git.Store {
			return &git.Store{Pool: pool, Accounts: accounts, Key: key, Engine: &engine.Store{Pool: pool, Accounts: accounts}, Documents: documents, Allow: []string{"127.0.0.1"}}
		}
		work := func(worker *git.Store) {
			t.Helper()
			if ok, err := worker.ProcessDelivery(ctx); err != nil || !ok {
				t.Fatalf("worker %v %v", ok, err)
			}
		}
		// Lose the first worker after claim, then fail provider reads.
		exec(`UPDATE webhook_deliveries SET next_try=now()-interval '1 second',lease_id=gen_random_uuid(),detail='processing' WHERE delivery_id='batch'`)
		for _, status := range []int32{429, 503, 404} {
			failRead.Store(status)
			work(newWorker())
			if query(`SELECT count(*) FROM webhook_deliveries WHERE detail='retrying' AND diagnostic='files_unavailable' AND next_try IS NOT NULL AND delivery_id='batch'`) != 1 {
				t.Fatalf("status %d was not retryable", status)
			}
			exec(`UPDATE webhook_deliveries SET next_try=now() WHERE delivery_id='batch'`)
		}
		failRead.Store(0)
		// Inject a database failure only after the primary run has been inserted.
		exec(`CREATE FUNCTION fail_sibling() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
 IF NEW.system_context->>'document_path'='.flow/pipelines/second.yaml' THEN
  RAISE EXCEPTION 'reject sibling';
 END IF;
 RETURN NEW;
 END $$;
 CREATE TRIGGER stop_sibling BEFORE INSERT ON pipeline_runs FOR EACH ROW EXECUTE FUNCTION fail_sibling()`)
		work(newWorker())
		if query("SELECT count(*) FROM pipeline_runs WHERE sha=$1", sha) != 0 || query(`SELECT count(*) FROM webhook_deliveries WHERE delivery_id='batch' AND detail='retrying' AND diagnostic='dispatch_failed'`) != 1 {
			t.Fatal("partial commit after sibling failure")
		}
		exec("DROP TRIGGER stop_sibling ON pipeline_runs")
		exec(`UPDATE webhook_deliveries SET next_try=now() WHERE delivery_id='batch'`)
		var workers sync.WaitGroup
		var claimed atomic.Int32
		for range 20 {
			workers.Go(func() {
				ok, err := newWorker().ProcessDelivery(ctx)
				if err != nil {
					t.Error(err)
				}
				if ok {
					claimed.Add(1)
				}
			})
		}
		workers.Wait()
		if claimed.Load() != 1 || query(`SELECT count(*) FROM pipeline_runs WHERE sha=$1 AND system_context->>'plan_digest'=(SELECT digest FROM pipeline_snapshots WHERE id=snapshot_id) AND system_context->>'git_source' IS NOT NULL`, sha) != 2 {
			t.Fatalf("claims=%d expected two pinned runs", claimed.Load())
		}
		if query(`SELECT count(*) FROM webhook_deliveries w JOIN git_delivery_documents d ON d.receipt_id=w.id WHERE delivery_id='batch' AND detail='started' AND facts IS NULL AND next_try IS NULL AND ((outcome='started' AND d.pipeline_id IS NOT NULL) OR (outcome='invalid_document' AND d.pipeline_id IS NULL))`) != 3 {
			t.Fatal("incomplete outcome history")
		}
		history := call(t, handler, http.MethodGet, "/api/v1/integrations/"+conn.ID+"/deliveries", nil, cookies)
		var page struct {
			Items []struct {
				ID        string `json:"delivery_id"`
				SHA       string `json:"sha"`
				Attempts  int    `json:"attempts"`
				Documents []struct {
					Outcome string     `json:"outcome"`
					Run     *uuid.UUID `json:"pipeline_id"`
				} `json:"documents"`
			} `json:"items"`
		}
		if history.Code != 200 || json.Unmarshal(history.Body.Bytes(), &page) != nil || strings.Contains(history.Body.String(), "must-not-persist") {
			t.Fatalf("unsafe or unreadable delivery history, status %d", history.Code)
		}
		var started, invalid int
		for _, item := range page.Items {
			if item.ID == "batch" && item.SHA == sha && item.Attempts == 5 {
				for _, doc := range item.Documents {
					if doc.Outcome == "started" && doc.Run != nil {
						started++
					}
					if doc.Outcome == "invalid_document" && doc.Run == nil {
						invalid++
					}
				}
			}
		}
		if started != 2 || invalid != 1 {
			t.Fatalf("missing per-document decisions in API: %d started, %d invalid", started, invalid)
		}
		if query(`SELECT count(*) FROM pipeline_definitions WHERE project_id=$1 AND path='.flow/pipelines/second.yaml'`, project) != 0 {
			t.Fatal("branch-only document leaked into catalog")
		}
		if post("batch", body) != 200 || post("batch-2", body) != 202 {
			t.Fatal("delivery identity conflates SHA with id")
		}
		work(newWorker())
		if query("SELECT count(*) FROM pipeline_runs WHERE sha=$1", sha) != 4 {
			t.Fatal("second event on the same commit lost")
		}
	})
	t.Run("disabled survives rediscovery and activation changes fence writes", func(t *testing.T) {
		pid, id := uuid.MustParse(project), uuid.MustParse(gitID)
		if _, err := documents.SetDefinitionEnabled(ctx, admin, pid, id, false, "disable"); err != nil {
			t.Fatal(err)
		}
		if w := discover(); w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		var disabled bool
		if err := pool.QueryRow(ctx, `SELECT NOT enabled AND NOT EXISTS (SELECT FROM pipeline_schedules WHERE definition_id=$1 AND active) FROM pipeline_definitions WHERE id=$1`, id).Scan(&disabled); err != nil || !disabled {
			t.Fatalf("schedule rearmed: %v", err)
		}
		// Force a change after the final tip read but before the write.
		mutate := func(query string) {
			if _, err := pool.Exec(ctx, query, pid); err != nil {
				t.Error(err)
			}
		}
		for _, change := range []string{"UPDATE repositories SET updated_at=now() WHERE project_id=$1", "UPDATE repositories SET source_epoch=gen_random_uuid() WHERE project_id=$1"} {
			fn := func() { mutate(change) }
			onSecondTip.Store(&fn)
			if w := discover(); w.Code != 409 || !strings.Contains(w.Body.String(), "source_changed") {
				t.Fatalf("stale discovery: %d %s", w.Code, w.Body.String())
			}
		}
	})
}

type definitionFiles struct{ *git.Store }

func (f definitionFiles) Resolve(ctx context.Context, projectID uuid.UUID, ref string) (string, string, error) {
	return f.ResolveRef(ctx, projectID, ref)
}

func (f definitionFiles) Files(ctx context.Context, projectID uuid.UUID, sha string) ([]compiler.PipelineFile, error) {
	files, err := f.ListPipelineFiles(ctx, projectID, sha)
	if err != nil {
		return nil, err
	}
	out := make([]compiler.PipelineFile, len(files))
	for i, file := range files {
		out[i] = compiler.PipelineFile{Path: file.Path, Source: file.Source}
	}
	return out, nil
}

func (f definitionFiles) File(ctx context.Context, projectID uuid.UUID, sha, path string) (string, error) {
	return f.ReadPipelineFile(ctx, projectID, sha, path)
}
