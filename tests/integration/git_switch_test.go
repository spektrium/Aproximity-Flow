//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/git"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/server"
	"github.com/google/uuid"
)

func TestProjectSourceRoundTrip(t *testing.T) {
	ctx := context.Background()
	first, accounts, csrf, cookie := identityFixture(t)
	cookies := []http.Cookie{bootstrapAdmin(t, first, csrf, cookie), cookie}
	org := decodeID(t, call(t, first, "POST", "/api/v1/organizations", map[string]string{"name": "Switch"}, cookies, csrf))
	newProject := func(name string) string {
		return decodeID(t, call(t, first, "POST", "/api/v1/organizations/"+org+"/projects", map[string]string{"name": name}, cookies, csrf))
	}
	project, neighbor := newProject("mirror"), newProject("neighbor")
	pool := accounts.Pool
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	queue := &engine.Store{Pool: pool, Accounts: accounts}
	store := &git.Store{ManagedOnly: true, Pool: pool, Accounts: accounts, Engine: queue, Key: bytesRepeat(), Allow: []string{"127.0.0.1"}, PublicURL: "https://ci.example.org"}
	queue.Checkout = store.CheckoutMaterial
	handler := server.NewHandler(server.Options{Config: config.Config{Environment: config.EnvDevelopment}, Logger: log, Identity: &identity.Handler{Service: accounts, Log: log}, Git: &git.Handler{Store: store, Log: log}, Engine: &engine.Handler{Store: queue, Log: log}, Compiler: &compiler.Handler{Store: &compiler.Store{Pool: pool, Accounts: accounts}, Log: log}})
	post := func(path string, body any, want int) []byte {
		t.Helper()
		result := call(t, handler, "POST", "/api/v1/"+path, body, cookies, csrf)
		if result.Code != want {
			t.Fatalf("%s: status %d, want %d", path, result.Code, want)
		}
		return result.Body.Bytes()
	}
	const sha = "0123456789abcdef0123456789abcdef01234567"
	var diverge, deny, raceQueue atomic.Bool
	var compensated atomic.Int32
	var statuses atomic.Int32
	var mu sync.Mutex
	type hook struct{ URL, Secret, Provider string }
	hooks := map[string]hook{}
	provider := func(kind string) git.Integration {
		token := uuid.NewString()
		var api *httptest.Server
		api = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			auth := "token "
			if kind == "github" {
				auth = "Bearer "
			}
			if r.Header.Get("Authorization") != auth+token {
				w.WriteHeader(403)
				return
			}
			path := strings.TrimPrefix(r.URL.Path, "/api/v1")
			repo := func(id int, name string) any {
				return map[string]any{"id": id, "owner": map[string]string{"login": "lab"}, "name": name, "default_branch": "main", "private": true, "clone_url": api.URL + "/lab/" + name + ".git"}
			}
			var body any
			switch path {
			case "/user":
				body = map[string]string{"login": "lab"}
			case "/version":
				body = map[string]string{"version": "lab"}
			case "/user/orgs":
				body = []string{}
			case "/user/repos":
				body = []any{repo(1, "flow"), repo(2, "other")}
			case "/repos/lab/flow":
				body = repo(1, "flow")
			case "/repos/lab/other":
				body = repo(2, "other")
			case "/repos/lab/flow/branches/main", "/repos/lab/flow/branches/release":
				tip := sha
				if kind == "github" && diverge.Load() && strings.HasSuffix(path, "/release") {
					tip = strings.Repeat("a", 40)
				}
				body = map[string]any{"commit": map[string]string{"sha": tip, "id": tip}}
			case "/repos/lab/flow/hooks", "/repos/lab/other/hooks":
				if kind == "github" && deny.Load() {
					w.WriteHeader(403)
					return
				}
				if kind == "github" && raceQueue.Swap(false) {
					// Simulate an operator admitting work after remote checks but
					// before the database transaction can change the binding.
					if _, err := pool.Exec(ctx, `UPDATE job_runs SET status='queued' WHERE pipeline_id IN (SELECT id FROM pipeline_runs WHERE project_id=$1)`, project); err != nil {
						t.Error(err)
					}
				}
				var payload struct{ Config hook }
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					w.WriteHeader(400)
					return
				}
				mu.Lock()
				if kind == "github" {
					payload.Config.Provider = "GitHub"
				} else {
					payload.Config.Provider = "Forgejo"
				}
				hooks[kind+path] = payload.Config
				mu.Unlock()
				body = map[string]int{"id": 9}
			case "/repos/lab/flow/hooks/9":
				if kind == "github" && r.Method == "DELETE" {
					compensated.Add(1)
				}
				w.WriteHeader(204)
				return
			case "/repos/lab/flow/statuses/" + sha:
				statuses.Add(1)
				body = struct{}{}
			default:
				w.WriteHeader(404)
				return
			}
			_ = json.NewEncoder(w).Encode(body)
		}))
		t.Cleanup(api.Close)
		var conn git.Integration
		if err := json.Unmarshal(post("organizations/"+org+"/integrations", map[string]string{"name": kind, "provider": kind, "base_url": api.URL, "token": token}, 201), &conn); err != nil {
			t.Fatal(err)
		}
		return conn
	}
	local, cloud := provider("forgejo"), provider("github")
	for id, p := range map[string]string{"1": project, "2": neighbor} {
		post("integrations/"+local.ID.String()+"/import", map[string]string{"project_id": p, "external_id": id}, 204)
		post("projects/"+p+"/pipeline", map[string]string{"source": "version: 1\nstages: [build]\ndefaults:\n  image: alpine:3.22\njobs:\n  build:\n    stage: build\n    steps: [{run: echo ok}]\n"}, 201)
	}
	actor, _, err := accounts.LookupSession(ctx, cookies[0].Value)
	if err != nil {
		t.Fatal(err)
	}
	pid := uuid.MustParse(project)
	if err := store.SetProtectedRefs(ctx, actor.ID, pid, []string{"refs/heads/release"}, "policy"); err != nil {
		t.Fatal(err)
	}
	binding := func(p string) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, "SELECT id::text FROM repositories WHERE project_id=$1", p).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	original, other := binding(project), binding(neighbor)
	push := func(h hook, id int, delivery string, want int) {
		t.Helper()
		b := []byte(fmt.Sprintf(`{"after":"%s","ref":"refs/heads/main","repository":{"id":%d}}`, sha, id))
		got := providerHook(t, handler, strings.TrimPrefix(h.URL, store.PublicURL+"/hooks/"), h.Secret, delivery, b, h.Provider)
		if got.Code != want {
			t.Fatalf("push %s: %d, want %d", delivery, got.Code, want)
		}
	}
	current := func(key string) hook { mu.Lock(); defer mu.Unlock(); return hooks[key] }
	mirror := current("forgejo/repos/lab/flow/hooks")
	adjacent := current("forgejo/repos/lab/other/hooks")
	path := "projects/" + project + "/source-switch"
	request := map[string]any{"binding_id": original, "integration_id": cloud.ID, "external_id": "1"}
	preview := func() string {
		t.Helper()
		var out struct{ Confirmation string }
		if err := json.Unmarshal(post(path+"/preview", request, 200), &out); err != nil || out.Confirmation == "" {
			t.Fatal("no preview")
		}
		return out.Confirmation
	}
	diverge.Store(true)
	post(path+"/preview", request, 409)
	diverge.Store(false)
	request["confirmation"] = preview()
	post(path, request, 400)
	request["approve_trust"] = true
	_, runner, err := queue.CreateRunner(ctx, actor.ID, uuid.MustParse(org), "source-switch", nil, 2, "register")
	if err != nil {
		t.Fatal(err)
	}
	start := func(expected string) *engine.Grant {
		t.Helper()
		grant, e := queue.Acquire(ctx, runner)
		if e != nil || grant == nil || grant.Repository != expected || grant.SHA != sha {
			t.Fatalf("unexpected assignment for %s: %v", expected, e)
		}
		if e = queue.Start(ctx, runner, grant.AttemptID, grant.FencingEpoch); e != nil {
			t.Fatal(e)
		}
		return grant
	}
	finish := func(g *engine.Grant, result string) {
		t.Helper()
		if e := queue.Finish(ctx, runner, g.AttemptID, g.FencingEpoch, result); e != nil {
			t.Fatal(e)
		}
	}
	push(mirror, 1, "original", 202)
	push(adjacent, 2, "peer-before", 202)
	var history, job uuid.UUID
	if err := pool.QueryRow(ctx, "SELECT p.id,j.id FROM pipeline_runs p JOIN job_runs j ON j.pipeline_id=p.id WHERE p.project_id=$1", pid).Scan(&history, &job); err != nil {
		t.Fatal(err)
	}
	post(path, request, 409)
	initial := start(local.BaseURL + "/lab/flow.git")
	post(path, request, 409)
	finish(initial, "canceled")
	peer := start(local.BaseURL + "/lab/other.git")
	must := func(stmt string, args ...any) {
		t.Helper()
		if _, e := pool.Exec(ctx, stmt, args...); e != nil {
			t.Fatal(e)
		}
	}
	for _, status := range []string{"running", "awaiting_approval", "manual", "unknown"} {
		must("UPDATE job_runs SET status=$1 WHERE id=$2", status, job)
		post(path+"/preview", request, 409)
	}
	must("UPDATE job_runs SET status='canceled' WHERE id=$1", job)
	must(`INSERT INTO infrastructure_states(id,project_id,name,lineage,serial) VALUES(gen_random_uuid(),$1,'example','lineage',7)`, pid)
	must(`INSERT INTO pipeline_schedules(id,project_id,snapshot_id,schedule_key,cron,timezone,active,version,actor_id,git_ref)
 SELECT gen_random_uuid(),project_id,snapshot_id,'saved','0 1 * * *','UTC',true,1,created_by,'refs/heads/main' FROM pipeline_runs WHERE id=$1`, history)
	must(`WITH provider AS (INSERT INTO secret_providers(id,organization_id,name,provider_type,public_config,credential_ciphertext,credential_key_id,created_by,created_at,updated_at)
 VALUES(gen_random_uuid(),$1,'sandbox','infisical','{}',convert_to(gen_random_uuid()::text,'UTF8'),'test',$2,now(),now()) RETURNING id)
 INSERT INTO secret_provider_mappings(id,provider_id,project_id,external_project_id,created_at,updated_at)
 SELECT gen_random_uuid(),id,$3,'test-project',now(),now() FROM provider`, org, actor.ID, pid)
	must(`WITH a AS(SELECT id FROM job_attempts WHERE job_id=$1)
 INSERT INTO artifacts(id,project_id,job_id,attempt_id,path,bytes,sha256,created_at,expires_at)
 SELECT gen_random_uuid(),$2,$1,id,'marker',4,'abcd',now(),now()+interval '1 day' FROM a`, job, pid)
	inventory := func() string {
		t.Helper()
		var value string
		if err := pool.QueryRow(ctx, `SELECT jsonb_build_array(
 (SELECT to_jsonb(p) FROM projects p WHERE p.id=$1),
 (SELECT jsonb_agg(to_jsonb(m) ORDER BY user_id) FROM memberships m WHERE m.organization_id=$2),
 (SELECT jsonb_agg(to_jsonb(m) ORDER BY user_id) FROM project_memberships m WHERE m.project_id=$1),
 (SELECT to_jsonb(p) FROM pipeline_runs p WHERE p.id=$3),
 (SELECT to_jsonb(s) FROM pipeline_schedules s WHERE project_id=$1),
 (SELECT to_jsonb(a) FROM artifacts a WHERE project_id=$1),
 (SELECT to_jsonb(i) FROM infrastructure_states i WHERE project_id=$1),
 (SELECT to_jsonb(m) FROM secret_provider_mappings m WHERE project_id=$1))::text`, pid, org, history).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	before := inventory()
	files, err := db.MigrationFS("")
	if err != nil {
		t.Fatal(err)
	}
	dsn := pool.Config().ConnString()
	if err = db.Down(ctx, dsn, files); err == nil || !strings.Contains(err.Error(), "Cannot discard delivery history") {
		t.Fatalf("downgrade discarded receipts: %v", err)
	}
	if err = db.Up(ctx, dsn, files); err != nil || inventory() != before {
		t.Fatalf("reopening after refused downgrade: %v", err)
	}
	request["confirmation"] = preview()
	request["confirmation"] = "invalid"
	post(path, request, 409)
	request["confirmation"] = preview()
	if res := call(t, handler, "POST", "/api/v1/"+path, request, cookies); res.Code != 403 {
		t.Fatalf("missing csrf: %d", res.Code)
	}
	raceQueue.Store(true)
	post(path, request, 409)
	if compensated.Load() != 1 || binding(project) != original {
		t.Fatal("queue race left the new hook or changed source")
	}
	must("UPDATE job_runs SET status='canceled' WHERE id=$1", job)
	deny.Store(true)
	post(path, request, 503)
	deny.Store(false)
	if binding(project) != original {
		t.Fatal("changed after hook failure")
	}
	post(path, request, 200)
	if inventory() != before {
		t.Fatal("project inventory changed")
	}
	if err = db.Down(ctx, dsn, files); err == nil || !strings.Contains(err.Error(), "Cannot discard delivery history") {
		t.Fatalf("unsafe downgrade: %v", err)
	}
	restore := disposableDatabase(t)
	dump := t.TempDir() + "/switch.dump"
	if err = backupCommand(t, ctx, "pg_dump", dsn, "-Fc", "--no-owner", "--no-acl", "--file", dump).Run(); err != nil {
		t.Fatal(err)
	}
	if err = backupCommand(t, ctx, "pg_restore", restore, "--exit-on-error", "--no-owner", "--no-acl", dump).Run(); err != nil {
		t.Fatal(err)
	}
	copyDB, err := db.OpenPool(ctx, restore)
	if err != nil {
		t.Fatal(err)
	}
	defer copyDB.Close()
	var kept bool
	if err = copyDB.QueryRow(ctx, `SELECT EXISTS(SELECT FROM repositories r JOIN repositories b ON b.reserved_project_id=r.project_id
 WHERE r.project_id=$1 AND r.integration_id=$2 AND r.source_epoch IS NOT NULL AND b.id=$3)`, pid, cloud.ID, original).Scan(&kept); err != nil || !kept {
		t.Fatal("restore lost return route")
	}
	post(path, request, 409)
	if binding(project) == original || binding(neighbor) != other {
		t.Fatal("scope")
	}
	if err := store.Import(ctx, actor.ID, local.ID, pid, "1", "reserved", false); err == nil {
		t.Fatal("import stole reserved mirror")
	}
	finish(peer, "succeeded")
	push(mirror, 1, "late", 202)
	push(adjacent, 2, "peer-during", 202)
	finish(start(local.BaseURL+"/lab/other.git"), "succeeded")
	gh := current("github/repos/lab/flow/hooks")
	push(gh, 1, "new", 202)
	push(gh, 1, "new", 200)
	var second uuid.UUID
	if err := pool.QueryRow(ctx, "SELECT id FROM pipeline_runs WHERE project_id=$1 AND number=2", pid).Scan(&second); err != nil {
		t.Fatal(err)
	}
	cloudGrant := start(cloud.BaseURL + "/lab/flow.git")
	if cloudGrant.CheckoutUser != "x-access-token" || cloudGrant.CheckoutSecret == "" || cloudGrant.CheckoutSecret == initial.CheckoutSecret {
		t.Fatal("wrong checkout material")
	}
	finish(cloudGrant, "succeeded")
	store.Publish(ctx, second)
	if statuses.Load() != 1 {
		t.Fatal("no cloud status")
	}
	statuses.Store(0)
	request = map[string]any{"binding_id": binding(project), "integration_id": local.ID, "external_id": "2"}
	post(path+"/preview", request, 409)
	request["external_id"] = "1"
	request["confirmation"] = preview()
	request["approve_trust"] = true
	post(path, request, 200)
	if binding(project) != original || binding(neighbor) != other {
		t.Fatal("rollback")
	}
	if inventory() != before {
		t.Fatal("rollback altered project data")
	}
	stale := compiler.WithGitSource(ctx, original+"/"+local.ID.String()+"/1")
	documents := compiler.Store{Pool: pool, Accounts: accounts}
	if _, e := documents.ApplyGitFiles(stale, actor.ID, pid, sha, nil, "late"); e == nil {
		t.Fatal("stale discovery succeeded")
	}
	var events int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM audit_events WHERE action='git.repository.switch' AND project_id=$1 AND organization_id=$2", pid, org).Scan(&events); err != nil || events != 2 {
		t.Fatal("audit scope")
	}
	push(mirror, 1, "late-after-return", 202)
	push(gh, 1, "late-cloud", 202)
	push(current("forgejo/repos/lab/flow/hooks"), 1, "returned", 202)
	finish(start(local.BaseURL+"/lab/flow.git"), "succeeded")
	push(adjacent, 2, "peer-after", 202)
	finish(start(local.BaseURL+"/lab/other.git"), "succeeded")
	if extra, err := queue.Acquire(ctx, runner); err != nil || extra != nil {
		t.Fatal("unexpected queued job")
	}
	if err := queue.Finish(ctx, runner, initial.AttemptID, initial.FencingEpoch, "succeeded"); err == nil {
		t.Fatal("accepted conflicting late finish")
	}
	for _, p := range []string{project, neighbor} {
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM pipeline_runs WHERE project_id=$1", p).Scan(&count); err != nil || count != 3 {
			t.Fatalf("runs=%d %v", count, err)
		}
	}
	for _, run := range []uuid.UUID{history, second} {
		store.Publish(ctx, run)
		if _, _, err := store.CheckoutMaterial(ctx, run); err == nil {
			t.Fatal("stale grant")
		}
		if _, _, err := queue.Rerun(ctx, actor.ID, run, "stale", "stale"); err == nil {
			t.Fatal("stale rerun")
		}
	}
	if err := queue.Retry(ctx, actor.ID, job, "old"); err == nil || statuses.Load() != 0 {
		t.Fatal("stale retry/status")
	}
	refs, err := store.ProtectedRefs(ctx, actor.ID, pid)
	if err != nil || len(refs) != 1 || refs[0] != "refs/heads/release" {
		t.Fatal("policy lost")
	}
}

// Use the real local catalog, branch APIs, registration and hook deletion.
// The opposite endpoint only implements the GitHub HTTP contract. No push
// delivery or public DNS is needed for this isolated provider check.
func checkLocalReturn(t *testing.T, provider, base, token, sha string, external int64) {
	t.Helper()
	ctx := t.Context()
	var meta struct {
		Default string `json:"default_branch"`
	}
	path := base + "/api/v1/repos/flow/flow"
	callProvider(t, "GET", path, token, "", &meta)
	if meta.Default == "" {
		t.Fatal("no default branch")
	}
	var other providerRepo
	callProvider(t, "POST", base+"/api/v1/user/repos", token, `{"name":"neighbor","auto_init":true}`, &other)
	var upstream *httptest.Server
	upstream = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body any
		switch r.URL.Path {
		case "/user":
			body = map[string]string{"login": "flow"}
		case "/user/orgs":
			body = []string{}
		case "/user/repos", "/repos/flow/flow":
			body = map[string]any{"name": "flow", "owner": map[string]string{"login": "flow"}, "id": 1, "clone_url": upstream.URL + "/flow/flow.git", "default_branch": meta.Default}
			if r.URL.Path == "/user/repos" {
				body = []any{body}
			}
		case "/repos/flow/flow/branches/" + meta.Default:
			body = map[string]any{"commit": map[string]string{"sha": sha}}
		case "/repos/flow/flow/hooks":
			body = map[string]int{"id": 42}
		case "/repos/flow/flow/hooks/42":
			w.WriteHeader(204)
			return
		default:
			w.WriteHeader(404)
			return
		}
		_ = json.NewEncoder(w).Encode(body)
	}))
	defer upstream.Close()
	first, accounts, csrf, cookie := identityFixture(t)
	cookies := []http.Cookie{bootstrapAdmin(t, first, csrf, cookie), cookie}
	org := decodeID(t, call(t, first, "POST", "/api/v1/organizations", map[string]string{"name": "Local"}, cookies, csrf))
	actor, _, err := accounts.LookupSession(ctx, cookies[0].Value)
	if err != nil {
		t.Fatal(err)
	}
	store := &git.Store{Pool: accounts.Pool, Accounts: accounts, Allow: []string{"127.0.0.1"}, Key: bytesRepeat(), PublicURL: "https://127.0.0.1:1"}
	connect := func(kind, url, key string) uuid.UUID {
		conn, err := store.Create(ctx, actor.ID, uuid.MustParse(org), git.Connect{Provider: kind, Name: kind, BaseURL: url, Token: key}, "connect")
		if err != nil {
			t.Fatalf("%s connection: %v", kind, err)
		}
		return conn.ID
	}
	local, cloud := connect(provider, base, token), connect("github", upstream.URL, uuid.NewString())
	bind := func(name string, id int64) uuid.UUID {
		project, err := accounts.CreateProject(ctx, actor.ID, uuid.MustParse(org), name, "add")
		if err != nil {
			t.Fatal(err)
		}
		if err = store.Import(ctx, actor.ID, local, project.ID, fmt.Sprint(id), "test", false); err != nil {
			t.Fatalf("import: %v", err)
		}
		return project.ID
	}
	project, peer := bind("primary", external), bind("neighbor", other.ID)
	if files, err := store.ListPipelineFiles(ctx, project, sha); err != nil || len(files) != 0 {
		t.Fatalf("%s exact empty discovery: %v (%d)", provider, err, len(files))
	}
	get := func(integration, id uuid.UUID) git.Binding {
		items, e := store.Bindings(ctx, actor.ID, integration)
		if e != nil {
			t.Fatal(e)
		}
		for _, item := range items {
			if item.ProjectID != nil && *item.ProjectID == id {
				if item.HookStatus != "active" {
					t.Fatalf("%s hook: %s", provider, item.HookError)
				}
				return item
			}
		}
		t.Fatal("missing binding")
		return git.Binding{}
	}
	before, neighbor := get(local, project), get(local, peer)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := server.NewHandler(server.Options{Config: config.Config{Environment: config.EnvDevelopment}, Logger: log, Identity: &identity.Handler{Service: accounts, Log: log}, Git: &git.Handler{Store: store, Log: log}})
	endpoint := "/api/v1/projects/" + project.String() + "/source-switch"
	change := func(from git.Binding, to uuid.UUID, repo string) {
		t.Helper()
		in := map[string]any{"binding_id": from.ID, "integration_id": to, "external_id": repo}
		pre := call(t, handler, "POST", endpoint+"/preview", in, cookies, csrf)
		var review struct{ Confirmation string }
		if pre.Code != 200 || json.Unmarshal(pre.Body.Bytes(), &review) != nil || review.Confirmation == "" {
			t.Fatalf("local preview %d", pre.Code)
		}
		in["confirmation"] = review.Confirmation
		in["approve_trust"] = true
		result := call(t, handler, "POST", endpoint, in, cookies, csrf)
		if result.Code != 200 || !strings.Contains(result.Body.String(), `"cleanup_required":false`) {
			t.Fatalf("local switch %d", result.Code)
		}
		if get(local, peer).ID != neighbor.ID {
			t.Fatal("neighbor changed")
		}
	}
	hooks := func(repo string) []int64 {
		var items []struct {
			ID int64 `json:"id"`
		}
		callProvider(t, "GET", base+"/api/v1/repos/flow/"+repo+"/hooks", token, "", &items)
		var ids []int64
		for _, item := range items {
			ids = append(ids, item.ID)
		}
		return ids
	}
	old := hooks("neighbor")
	if len(old) != 1 || len(hooks("flow")) != 1 {
		t.Fatal("initial hooks")
	}
	change(before, cloud, "1")
	active := get(cloud, project)
	if len(hooks("flow")) != 0 || active.ReturnIntegration != local.String() || active.ReturnExternal != fmt.Sprint(external) {
		t.Fatal("wrong return route")
	}
	change(active, local, active.ReturnExternal)
	after := get(local, project)
	if after.ID != before.ID || after.WebhookURL == "" || len(hooks("flow")) != 1 || !slices.Equal(old, hooks("neighbor")) {
		t.Fatal("wrong hooks after return")
	}
	var created struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	callProvider(t, "POST", base+"/api/v1/repos/flow/flow/contents/.flow.yaml", token, `{"content":"dmVyc2lvbjogWw==","message":"invalid pipeline"}`, &created)
	files, e := store.ListPipelineFiles(ctx, project, created.Commit.SHA)
	if e != nil || len(files) != 1 || files[0].Path != ".flow.yaml" || files[0].Source != "version: [" {
		t.Fatalf("%s read pipeline by blob: %v (%d)", provider, e, len(files))
	}
	if old, e := store.ListPipelineFiles(ctx, project, sha); e != nil || len(old) != 0 {
		t.Fatalf("%s old tree changed: %v", provider, e)
	}

}
