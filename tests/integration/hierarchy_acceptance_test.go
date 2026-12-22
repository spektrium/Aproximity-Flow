//go:build integration

package integration

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/artifacts"
	"aproximity.dev/flow/internal/blobstore"
	"aproximity.dev/flow/internal/deploy"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/logs"
	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/server"
	"aproximity.dev/flow/internal/tfstate"
	"aproximity.dev/flow/internal/variables"
)

func TestHierarchyActorOperationScopeMatrix(t *testing.T) {
	ctx := context.Background()
	dsn := disposableDatabase(t)
	fs, err := db.MigrationFS("")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Up(ctx, dsn, fs); err != nil {
		t.Fatal(err)
	}
	pool, err := db.OpenPool(ctx, dsn+"&aflow.hierarchy=on")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	accounts, err := identity.NewService(pool, "local-bootstrap-token-1", time.Hour, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	store := engine.Store{Pool: pool, Accounts: accounts}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	root, err := artifacts.OpenDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	storage, err := blobstore.OpenLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = storage.Close() })
	key := make([]byte, 32)
	handler := server.NewHandler(server.Options{
		Logger: log, Engine: &engine.Handler{Store: &store, Log: log}, Identity: &identity.Handler{Service: accounts, Log: log},
		Variables:   &variables.Handler{Store: &variables.Store{Pool: pool, Accounts: accounts, Key: key}, Log: log},
		Artifacts:   &artifacts.Handler{Store: &artifacts.Store{Pool: pool, Accounts: accounts, Root: root}, Log: log},
		Deployments: &deploy.Handler{Store: &deploy.Service{Pool: pool, Accounts: accounts, Key: key}, Log: log},
		States:      &tfstate.Handler{Store: &tfstate.Store{Pool: pool, Accounts: accounts, Backend: "local", Local: storage, Key: key}},
		Logs:        &logs.Handler{Store: &logs.Store{Pool: pool, Accounts: accounts}, Log: log},
	})

	type tenant struct {
		org, owner, member, project, group, binding uuid.UUID
	}
	makeTenant := func(name string) tenant {
		t.Helper()
		item := tenant{org: uuid.New(), owner: uuid.New(), member: uuid.New(), project: uuid.New(), group: uuid.New(), binding: uuid.New()}
		run := func(sql string, args ...any) {
			t.Helper()
			if _, err := pool.Exec(ctx, sql, args...); err != nil {
				t.Fatal(err)
			}
		}
		run("INSERT INTO organizations(id,name,slug,created_at) VALUES($1,$2,$3,now())", item.org, name, name)
		run("INSERT INTO users(id,username,email,display_name,password_hash,platform_role,status,created_at,updated_at) VALUES($1,$2,$3,$2,'unused','member','active',now(),now()),($4,$5,$6,$5,'unused','member','active',now(),now())",
			item.owner, name+"-owner", name+"-owner@example.test", item.member, name+"-member", name+"-member@example.test")
		run("INSERT INTO memberships VALUES($1,$2,'owner',now()),($1,$3,'member',now())", item.org, item.owner, item.member)
		run("INSERT INTO projects(id,organization_id,name,slug,created_at) VALUES($1,$2,$3,$3,now())", item.project, item.org, name+"-project")
		change := func(actor uuid.UUID, c identity.AccessChange) {
			t.Helper()
			preview, err := accounts.ChangeAccess(ctx, actor, item.org, c, "test")
			if err != nil {
				t.Fatal(err)
			}
			c.Confirm = preview["confirm"].(string)
			if _, err = accounts.ChangeAccess(ctx, actor, item.org, c, "test"); err != nil {
				t.Fatal(err)
			}
		}
		change(item.owner, identity.AccessChange{ID: &item.group, Action: "group.create", Name: name, Slug: name})
		change(item.owner, identity.AccessChange{Action: "project.move", ID: &item.project, Group: &item.group})
		write := "write"
		change(item.owner, identity.AccessChange{Action: "grant", ID: &item.binding, User: &item.member, Group: &item.group, Builtin: &write})
		return item
	}
	left, right := makeTenant("alpha"), makeTenant("beta")
	session := func(actor uuid.UUID) []http.Cookie {
		t.Helper()
		token := uuid.NewString()
		if _, err := pool.Exec(ctx, "INSERT INTO sessions (id,user_id,token_hash,expires_at,created_at) VALUES(gen_random_uuid(),$1,$2,now()+interval '1 hour',now())", actor, identity.TokenHash(token)); err != nil {
			t.Fatal(err)
		}
		_, cookie := csrfToken(t, handler)
		return []http.Cookie{cookie, {Name: "aflow_session", Value: token}}
	}
	check := func(actor uuid.UUID, path string, want int) {
		t.Helper()
		res := call(t, handler, http.MethodGet, path, nil, session(actor))
		if res.Code != want {
			t.Fatalf("%s as %s: %d want %d %s", path, actor, res.Code, want, res.Body.String())
		}
	}
	mutate := func(actor uuid.UUID, method, path string, body any, want int) {
		t.Helper()
		cookies := session(actor)
		csrf, csrfCookie := csrfToken(t, handler)
		cookies[0] = csrfCookie
		res := call(t, handler, method, path, body, cookies, csrf)
		if res.Code != want {
			t.Fatalf("%s %s as %s: %d want %d %s", method, path, actor, res.Code, want, res.Body.String())
		}
	}
	for _, item := range []tenant{left, right} {
		foreign := right
		if item.org == right.org {
			foreign = left
		}
		check(item.member, "/api/v1/projects/"+item.project.String(), 200)
		check(item.member, "/api/v1/projects/"+foreign.project.String(), 404)
		check(item.member, "/api/v1/projects/"+item.project.String()+"/pipelines", 200)
		check(item.member, "/api/v1/projects/"+foreign.project.String()+"/pipelines", 404)
		check(item.member, "/api/v1/projects/"+item.project.String()+"/artifacts", 200)
		check(item.member, "/api/v1/projects/"+foreign.project.String()+"/artifacts", 404)
		check(item.member, "/api/v1/projects/"+item.project.String()+"/variables", 200)
		check(item.member, "/api/v1/projects/"+foreign.project.String()+"/variables", 404)
		check(item.member, "/api/v1/projects/"+item.project.String()+"/environments", 200)
		check(item.member, "/api/v1/projects/"+foreign.project.String()+"/environments", 404)
		check(item.member, "/api/v1/projects/"+item.project.String()+"/schedules", 200)
		check(item.member, "/api/v1/projects/"+foreign.project.String()+"/schedules", 404)
		check(item.member, "/api/v1/projects/"+item.project.String()+"/terraform/state", 403)
		check(item.member, "/api/v1/projects/"+foreign.project.String()+"/terraform/state", 404)
		check(item.owner, "/api/v1/projects/"+item.project.String()+"/terraform/state", 200)
		check(item.member, "/api/v1/admin/audit", 403)
		check(item.member, "/api/v1/projects/"+item.project.String()+"/audit", 403)
		check(item.owner, "/api/v1/projects/"+item.project.String()+"/audit", 200)
		check(item.owner, "/api/v1/projects/"+foreign.project.String()+"/audit", 404)
		check(item.member, "/api/v1/organizations/"+foreign.org.String()+"/access", 404)
		check(item.member, "/api/v1/projects/"+item.project.String(), 200)
		mutate(item.member, http.MethodPost, "/api/v1/projects/"+item.project.String()+"/variables", map[string]any{"name": "COLOR", "value": "blue", "protected": false}, 201)
		mutate(item.member, http.MethodPost, "/api/v1/projects/"+foreign.project.String()+"/variables", map[string]any{"name": "COLOR", "value": "blue", "protected": false}, 404)
		mutate(item.member, http.MethodPost, "/api/v1/projects/"+item.project.String()+"/variables", map[string]any{"name": "TOKEN", "value": "supersecretvalue", "protected": true}, 403)
		mutate(item.owner, http.MethodPost, "/api/v1/projects/"+item.project.String()+"/variables", map[string]any{"name": "TOKEN", "value": "supersecretvalue", "protected": true}, 201)
		mutate(item.member, http.MethodPost, "/api/v1/projects/"+item.project.String()+"/environments", map[string]any{"name": "staging", "kind": "testing"}, 403)
		mutate(item.owner, http.MethodPost, "/api/v1/projects/"+item.project.String()+"/environments", map[string]any{"name": "staging", "kind": "testing"}, 201)
		mutate(item.member, http.MethodPost, "/api/v1/projects/"+foreign.project.String()+"/environments", map[string]any{"name": "staging", "kind": "testing"}, 404)
		mutate(item.member, http.MethodPost, "/api/v1/projects/"+item.project.String()+"/members", map[string]string{"username": item.owner.String(), "role": "read"}, 403)
		check(item.member, "/api/v1/jobs/"+uuid.NewString(), 404)
		check(item.member, "/api/v1/attempts/"+uuid.NewString()+"/logs", 404)
	}

	var envID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM environments WHERE project_id=$1 AND name='staging'`, left.project).Scan(&envID); err != nil {
		t.Fatal(err)
	}
	mutate(left.owner, http.MethodPut, "/api/v1/environments/"+envID.String()+"/variables", map[string]any{"name": "REGION", "value": "lab-plain-value", "protected": false}, 204)
	listed := call(t, handler, http.MethodGet, "/api/v1/environments/"+envID.String()+"/variables", nil, session(left.member))
	if listed.Code != http.StatusOK || strings.Contains(listed.Body.String(), "lab-plain-value") {
		t.Fatalf("member environment variables %d %s", listed.Code, listed.Body.String())
	}
	owned := call(t, handler, http.MethodGet, "/api/v1/environments/"+envID.String()+"/variables", nil, session(left.owner))
	if owned.Code != http.StatusOK || !strings.Contains(owned.Body.String(), "lab-plain-value") {
		t.Fatalf("owner environment variables %d %s", owned.Code, owned.Body.String())
	}
	if _, err := pool.Exec(ctx, `INSERT INTO environment_access (environment_id, subject_kind, subject_id, permission, created_at) VALUES ($1,'user',$2,'deploy',now())`, envID, left.member.String()); err != nil {
		t.Fatal(err)
	}
	preview, err := accounts.ChangeAccess(ctx, left.owner, left.org, identity.AccessChange{Action: "revoke", ID: &left.binding}, "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = accounts.ChangeAccess(ctx, left.owner, left.org, identity.AccessChange{Action: "revoke", ID: &left.binding, Confirm: preview["confirm"].(string)}, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err = accounts.GetProject(ctx, left.member, left.project); err == nil {
		t.Fatal("revoked hierarchical source still reads the project")
	}
	var leftover int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM environment_access WHERE environment_id=$1 AND subject_id=$2`, envID, left.member.String()).Scan(&leftover); err != nil || leftover != 0 {
		t.Fatalf("last hierarchical source left environment access %d %v", leftover, err)
	}
	if _, err = accounts.GetProject(ctx, right.member, right.project); err != nil {
		t.Fatal(err)
	}

	off, err := db.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer off.Close()
	var role string
	if err = off.QueryRow(ctx, `SELECT coalesce(max(role),'') FROM effective_project_memberships WHERE project_id=$1 AND user_id=$2`, right.project, right.member).Scan(&role); err != nil || role != "" {
		t.Fatalf("hierarchy off still resolved inherited role %q %v", role, err)
	}
	closed, err := identity.NewService(off, "local-bootstrap-token-1", time.Hour, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = closed.GetProject(ctx, right.member, right.project); err == nil {
		t.Fatal("hierarchy off still opened the inherited project")
	}
}

func TestSchema31UpgradeAndHierarchyRestore(t *testing.T) {
	ctx := context.Background()
	dsn := disposableDatabase(t)
	fs, err := db.MigrationFS("")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Up(ctx, dsn, migrationsThrough(t, fs, "00032")); err != nil {
		t.Fatal(err)
	}
	if err = db.Down(ctx, dsn, fs); err != nil {
		t.Fatal(err)
	}
	pool, err := db.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	org, user, project := uuid.New(), uuid.New(), uuid.New()
	if _, err = pool.Exec(ctx, "INSERT INTO organizations(id,name,slug,created_at) VALUES($1,'Keep','keep',now())", org); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO users(id,username,email,display_name,password_hash,platform_role,status,created_at,updated_at) VALUES($1,'keep','keep@example.test','Keep','unused','member','active',now(),now())", user); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO memberships VALUES($1,$2,'member',now())", org, user); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO projects(id,organization_id,name,slug,created_at) VALUES($1,$2,'Keep','keep',now())", project, org); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO project_memberships VALUES($1,$2,'write',now())", project, user); err != nil {
		t.Fatal(err)
	}
	pool.Close()
	if err = db.Up(ctx, dsn, fs); err != nil {
		t.Fatal(err)
	}
	upgraded, err := db.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer upgraded.Close()
	var role string
	if err = upgraded.QueryRow(ctx, `SELECT role FROM project_memberships WHERE project_id=$1 AND user_id=$2`, project, user).Scan(&role); err != nil || role != "write" {
		t.Fatalf("direct membership lost: %s %v", role, err)
	}

	on, err := db.OpenPool(ctx, dsn+"&aflow.hierarchy=on")
	if err != nil {
		t.Fatal(err)
	}
	defer on.Close()
	group, binding := uuid.New(), uuid.New()
	accounts := identity.Service{Pool: on}
	owner := uuid.New()
	if _, err = on.Exec(ctx, "INSERT INTO users(id,username,email,display_name,password_hash,platform_role,status,created_at,updated_at) VALUES($1,'owner','owner@example.test','Owner','unused','member','active',now(),now())", owner); err != nil {
		t.Fatal(err)
	}
	if _, err = on.Exec(ctx, "INSERT INTO memberships VALUES($1,$2,'owner',now())", org, owner); err != nil {
		t.Fatal(err)
	}
	change := func(c identity.AccessChange) {
		t.Helper()
		preview, err := accounts.ChangeAccess(ctx, owner, org, c, "test")
		if err != nil {
			t.Fatal(err)
		}
		c.Confirm = preview["confirm"].(string)
		if _, err = accounts.ChangeAccess(ctx, owner, org, c, "test"); err != nil {
			t.Fatal(err)
		}
	}
	change(identity.AccessChange{ID: &group, Action: "group.create", Name: "Keep", Slug: "keep"})
	change(identity.AccessChange{Action: "project.move", ID: &project, Group: &group})
	write := "read"
	change(identity.AccessChange{Action: "grant", ID: &binding, User: &user, Group: &group, Builtin: &write})

	dump := t.TempDir() + "/hierarchy.dump"
	out, err := backupCommand(t, t.Context(), "pg_dump", dsn, "--format=custom", "--no-owner", "--no-acl", "--file", dump).CombinedOutput()
	if err != nil {
		t.Fatalf("pg_dump: %v\n%s", err, out)
	}
	restored := disposableDatabase(t)
	out, err = backupCommand(t, t.Context(), "pg_restore", restored, "--exit-on-error", "--no-owner", "--no-acl", dump).CombinedOutput()
	if err != nil {
		t.Fatalf("pg_restore: %v\n%s", err, out)
	}
	restoredPool, err := db.OpenPool(ctx, restored+"&aflow.hierarchy=on")
	if err != nil {
		t.Fatal(err)
	}
	defer restoredPool.Close()
	var restoredRole string
	if err = restoredPool.QueryRow(ctx, `SELECT role FROM effective_project_memberships WHERE project_id=$1 AND user_id=$2`, project, user).Scan(&restoredRole); err != nil || restoredRole == "" {
		t.Fatalf("restored effective role %q %v", restoredRole, err)
	}
}
