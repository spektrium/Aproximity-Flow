//go:build integration

package integration

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/server"
)

func TestHierarchyUpgrade(t *testing.T) {
	ctx := t.Context()
	dsn := disposableDatabase(t)
	fs, err := db.MigrationFS("")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Up(ctx, dsn, migrationsThrough(t, fs, "00032")); err != nil {
		t.Fatal(err)
	}
	for {
		rows, err := db.List(ctx, dsn, fs)
		if err != nil {
			t.Fatal(err)
		}
		var current int64
		for _, row := range rows {
			if row.Applied && row.Version > current {
				current = row.Version
			}
		}
		if current <= 30 {
			break
		}
		if err = db.Down(ctx, dsn, fs); err != nil {
			t.Fatal(err)
		}
	}
	pool, err := db.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	run := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	reject := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err == nil {
			t.Fatal("unexpected success", sql)
		}
	}
	org, other, u, p, g, sub := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	run("INSERT INTO organizations(id,name,slug,created_at) VALUES($1,'A','a',now()),($2,'B','b',now())", org, other)
	run("INSERT INTO users(id,username,email,display_name,password_hash,platform_role,status,created_at,updated_at) VALUES($1,'a','a@a.com','A','unused','admin','active',now(),now())", u)
	run("INSERT INTO memberships VALUES($1,$2,'member',now())", org, u)
	run("INSERT INTO projects(id,organization_id,name,slug,created_at) VALUES($1,$2,'P','p',now())", p, org)
	run("INSERT INTO project_memberships VALUES($1,$2,'read',now())", p, u)
	if err = db.Up(ctx, dsn, migrationsThrough(t, fs, "00032")); err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		var got string
		if err := pool.QueryRow(ctx, "SELECT coalesce(max(role),'') FROM effective_project_memberships WHERE project_id=$1 AND user_id=$2", p, u).Scan(&got); err != nil || got != want {
			t.Fatalf("role %q want %q: %v", got, want, err)
		}
	}
	check("read")
	run("INSERT INTO access_groups(id,organization_id,parent_id,name,slug) VALUES($1,$2,NULL,'G','g'),($3,$2,$1,'S','s')", g, org, sub)
	reject("UPDATE access_groups SET parent_id=$1 WHERE id=$2", sub, g)
	reject("INSERT INTO access_groups(id,organization_id,parent_id,name,slug) VALUES(gen_random_uuid(),$1,$2,'X','x')", other, g)
	run("UPDATE projects SET group_id=$1 WHERE id=$2", sub, p)
	run("INSERT INTO access_bindings(id,organization_id,user_id,group_id,builtin) VALUES(gen_random_uuid(),$1,$2,$3,'write')", org, u, g)
	check("read")
	dsnOn := dsn + "&aflow.hierarchy=on"
	enabled, err := db.OpenPool(ctx, dsnOn)
	if err != nil {
		t.Fatal(err)
	}
	defer enabled.Close()
	pool = enabled
	check("write")
	parent := sub
	for level := 3; level <= 8; level++ {
		next := uuid.New()
		run("INSERT INTO access_groups(id,organization_id,parent_id,name,slug) VALUES($1,$2,$3,'Nested',$4)", next, org, parent, next.String())
		parent = next
	}
	reject("INSERT INTO access_groups(id,organization_id,parent_id,name,slug) VALUES(gen_random_uuid(),$1,$2,'Too deep','deep')", org, parent)
	reject("UPDATE projects SET organization_id=$1 WHERE id=$2", other, p)
	reject("INSERT INTO access_bindings(id,organization_id,subject_group,project_id,builtin) VALUES(gen_random_uuid(),$1,$2,$3,'write')", other, g, p)
	reject("INSERT INTO access_roles(id,organization_id,name,scope,permissions) VALUES(gen_random_uuid(),$1,'Bad','group','{platform.admin.access}')", org)
	if err := db.Down(ctx, dsn, fs); err == nil {
		t.Fatal("unsafe downgrade")
	}
	run("DELETE FROM memberships WHERE user_id=$1", u)
	check("read")
	run("DELETE FROM project_memberships WHERE user_id=$1", u)
	check("")
}

func TestScopedAccessChanges(t *testing.T) {
	ctx := t.Context()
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
	defer pool.Close()
	s := identity.Service{Pool: pool}
	org, owner, user, project, group, role, binding := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	run := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	run("INSERT INTO organizations(id,name,slug,created_at) VALUES($1,'A','a',now())", org)
	run("INSERT INTO users(id,username,email,display_name,password_hash,platform_role,status,created_at,updated_at) VALUES($1,'a','a@a.com','A','unused','member','active',now(),now()),($2,'b','b@b.com','B','unused','admin','active',now(),now())", owner, user)
	run("INSERT INTO memberships VALUES($1,$2,'owner',now()),($1,$3,'member',now())", org, owner, user)
	run("INSERT INTO projects(id,organization_id,name,slug,created_at) VALUES($1,$2,'P','p',now())", project, org)
	store := engine.Store{Pool: pool, Accounts: &s}
	if _, token, _, err := store.CreateEnrollment(ctx, owner, org, "runner", nil, 1, false, "test"); !errors.Is(err, identity.ErrForbidden) || token != "" {
		t.Fatal(err)
	}
	var denied int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM audit_events WHERE actor_id=$1 AND action='runner.manage' AND result='denied' AND target=$2", owner, org.String()).Scan(&denied); err != nil || denied != 1 {
		t.Fatal("missing denial", err)
	}
	if _, err := s.GetProject(ctx, user, project); !errors.Is(err, identity.ErrNotFound) {
		t.Fatal(err)
	}
	change := func(c identity.AccessChange) {
		t.Helper()
		preview, err := s.ChangeAccess(ctx, owner, org, c, "test")
		if err != nil {
			t.Fatal(err)
		}
		c.Confirm = preview["confirm"].(string)
		if _, err = s.ChangeAccess(ctx, owner, org, c, "test"); err != nil {
			t.Fatal(err)
		}
	}
	c := identity.AccessChange{ID: &group, Action: "group.create", Name: "Group", Slug: "group"}
	if _, err := s.ChangeAccess(ctx, user, org, c, "test"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatal(err)
	}
	change(c)
	change(identity.AccessChange{Action: "project.move", ID: &project, Group: &group})
	c = identity.AccessChange{Action: "role.create", ID: &role, Scope: "group", Name: "CI", Permissions: []string{"pipeline.run"}}
	change(c)
	change(identity.AccessChange{Action: "grant", ID: &binding, User: &user, Group: &group, Role: &role})
	p, err := s.GetProject(ctx, user, project)
	if err != nil || !p.Allows("pipeline.run") || p.Allows("pipeline.retry") || p.Allows("state.read") {
		t.Fatal(p, err)
	}
	run("INSERT INTO audit_events (id,actor_id,action,target,result,request_id,created_at) VALUES (gen_random_uuid(),$1,'access.grant',$2,'ok','test',now())", owner, uuid.NewString()+"/"+uuid.NewString())
	for who, want := range map[uuid.UUID]int{user: 0, owner: 4} {
		dir, err := s.AccessDirectory(ctx, who, org)
		if err != nil {
			t.Fatal(err)
		}
		var events []json.RawMessage
		if err = json.Unmarshal(dir["activity"].(json.RawMessage), &events); err != nil || len(events) != want {
			t.Fatal("activity scope", len(events), want, err)
		}
	}
	// The user is a platform administrator but has only a delegated role here.
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := server.NewHandler(server.Options{Logger: log, Engine: &engine.Handler{Store: &store, Log: log}, Identity: &identity.Handler{Service: &s, Log: log}})
	csrf, csrfCookie := csrfToken(t, handler)
	session := func(actor uuid.UUID) []http.Cookie {
		token := uuid.NewString()
		run("INSERT INTO sessions (id,user_id,token_hash,expires_at,created_at) VALUES(gen_random_uuid(),$1,$2,now()+interval '1 hour',now())", actor, identity.TokenHash(token))
		return []http.Cookie{csrfCookie, {Name: "aflow_session", Value: token}}
	}
	reader, manager := session(user), session(owner)
	path := "/api/v1/projects/" + project.String() + "/access"
	directory := "/api/v1/organizations/" + org.String() + "/access"
	availability := "/api/v1/projects/" + project.String() + "/runner-availability"
	checkOnline := func(want string) {
		t.Helper()
		res := call(t, handler, "GET", availability, nil, reader)
		if res.Code != 200 || strings.TrimSpace(res.Body.String()) != want {
			t.Fatalf("unexpected availability payload %d %q", res.Code, res.Body.String())
		}
	}
	run("INSERT INTO runners(id,organization_id,name,tags,concurrency,status,executor,protected,created_at,last_heartbeat) VALUES(gen_random_uuid(),$1,'sensitive-host','[]',1,'online','docker',true,now(),now())", org)
	checkOnline(`{"online":false}`)
	run("UPDATE runners SET protected=false WHERE organization_id=$1", org)
	checkOnline(`{"online":true}`)
	run("UPDATE runners SET draining=true WHERE organization_id=$1", org)
	checkOnline(`{"online":false}`)
	other := uuid.New()
	run("INSERT INTO organizations(id,name,slug,created_at) VALUES($1,'Other','other',now())", other)
	for _, tc := range []struct {
		path    string
		cookies []http.Cookie
		code    int
	}{
		{path, nil, 401}, {path, reader, 200}, {path + "?user=" + owner.String(), reader, 403},
		{path + "?user=" + user.String(), manager, 200}, {"/api/v1/admin/audit", manager, 403},
		{"/api/v1/organizations/" + other.String() + "/access", reader, 404},
	} {
		if res := call(t, handler, "GET", tc.path, nil, tc.cookies); res.Code != tc.code {
			t.Fatalf("%s: got %d want %d", tc.path, res.Code, tc.code)
		}
	}
	if res := call(t, handler, "GET", directory, nil, reader); res.Code != 200 || strings.Contains(res.Body.String(), binding.String()) || strings.Contains(res.Body.String(), owner.String()) {
		t.Fatal("private directory information", res.Code)
	}
	revoke := identity.AccessChange{Action: "revoke", ID: &binding}
	if res := call(t, handler, "POST", directory, revoke, manager); res.Code != 403 {
		t.Fatal("missing CSRF", res.Code)
	}
	if res := call(t, handler, "POST", directory, revoke, reader, csrf); res.Code != 403 {
		t.Fatal("forbidden mutation", res.Code)
	}
	shared, shareID := uuid.New(), uuid.New()
	run("INSERT INTO projects(id,organization_id,name,slug,created_at) VALUES($1,$2,'Shared','shared',now())", shared, org)
	write := "write"
	share := identity.AccessChange{Action: "grant", ID: &shareID, Subject: &group, Project: &shared, Builtin: &write}
	preview, err := s.ChangeAccess(ctx, owner, org, share, "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.GetProject(ctx, user, shared); !errors.Is(err, identity.ErrNotFound) {
		t.Fatal("preview leaked a grant", err)
	}
	c.Action = "role.edit"
	c.Permissions = []string{"pipeline.retry"}
	change(c)
	p, err = s.GetProject(ctx, user, project)
	if err != nil || p.Allows("pipeline.run") || !p.Allows("pipeline.retry") {
		t.Fatal(p, err)
	}
	share.Confirm = preview["confirm"].(string)
	if _, err = s.ChangeAccess(ctx, owner, org, share, "test"); !errors.Is(err, identity.ErrConflict) {
		t.Fatal("accepted stale preview", err)
	}
	share.Confirm = ""
	change(share)
	if granted, err := s.GetProject(ctx, user, shared); err != nil || !granted.Allows("pipeline.retry") || granted.Allows("state.manage") {
		t.Fatal(granted, err)
	}
	if _, err = s.ChangeAccess(ctx, owner, org, identity.AccessChange{Action: "role.delete", ID: &role}, "test"); err == nil {
		t.Fatal("deleted an assigned role")
	}
	change(identity.AccessChange{Action: "revoke", ID: &binding})
	if res := call(t, handler, "GET", path, nil, reader); res.Code != 404 {
		t.Fatal("cached access after revocation", res.Code)
	}
	if res := call(t, handler, "GET", availability, nil, reader); res.Code != 404 {
		t.Fatal("runner information after revocation", res.Code)
	}
	if _, err = s.GetProject(ctx, user, shared); !errors.Is(err, identity.ErrNotFound) {
		t.Fatal("stale access via group share", err)
	}
	if _, err = s.GetProject(ctx, user, project); !errors.Is(err, identity.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestStartRechecksRevokedInitiator(t *testing.T) {
	ctx := t.Context()
	q, actor, p, tokens := engineFixture(t, "version: 1\nstages: [build]\njobs:\n  alpha:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n")
	if _, _, err := q.CreateRun(ctx, actor, p, "", "test", engine.RunMeta{}); err != nil {
		t.Fatal(err)
	}
	grant, err := q.Acquire(ctx, tokens[0])
	if err != nil || grant == nil {
		t.Fatalf("lease %v", err)
	}
	if _, err = q.Pool.Exec(ctx, "UPDATE users SET status='disabled' WHERE id=$1", actor); err != nil {
		t.Fatal(err)
	}
	if err = q.Start(ctx, tokens[0], grant.AttemptID, grant.FencingEpoch); !errors.Is(err, engine.ErrStale) {
		t.Fatal(err)
	}
	var status string
	if err = q.Pool.QueryRow(ctx, "SELECT status FROM job_runs WHERE id=$1", grant.JobID).Scan(&status); err != nil || status != "failed" {
		t.Fatal(status, err)
	}
}

func TestDisableLastOrganizationOwner(t *testing.T) {
	ctx := t.Context()
	q, owner, project, _ := engineFixture(t, "version: 1\nstages: [build]\njobs:\n  alpha:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n")
	p, err := q.Accounts.GetProject(ctx, owner, project)
	if err != nil {
		t.Fatal(err)
	}
	admin, _, err := q.Accounts.CreateUser(ctx, owner, "ops", "ops@example.test", "Ops", "admin", "test")
	if err != nil {
		t.Fatal(err)
	}
	if err = q.Accounts.DisableUser(ctx, admin.ID, owner, "test"); !errors.Is(err, identity.ErrLastOwner) {
		t.Fatal(err)
	}
	if err = q.Accounts.AddMember(ctx, owner, p.OrganizationID, "ops", "owner", "test"); err != nil {
		t.Fatal(err)
	}
	grantOwnerEverywhere(t, q, owner, "ops")
	if err = q.Accounts.DisableUser(ctx, admin.ID, owner, "test"); err != nil {
		t.Fatal(err)
	}
}

func TestQueuedAccessRevocation(t *testing.T) {
	ctx := t.Context()
	q, actor, p, tokens := engineFixture(t, "version: 1\nstages: [build]\njobs:\n  alpha:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n")
	run, _, err := q.CreateRun(ctx, actor, p, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = q.Pool.Exec(ctx, "UPDATE users SET status='disabled' WHERE id=$1", actor); err != nil {
		t.Fatal(err)
	}
	if grant, err := q.Acquire(ctx, tokens[0]); err != nil || grant != nil {
		t.Fatalf("revoked grant %v: %v", grant != nil, err)
	}
	var status string
	if err = q.Pool.QueryRow(ctx, "SELECT status FROM job_runs WHERE pipeline_id=$1", run.ID).Scan(&status); err != nil || status != "failed" {
		t.Fatal(status, err)
	}
}

func TestConcurrentOwnerDemotions(t *testing.T) {
	ctx := t.Context()
	q, first, project, _ := engineFixture(t, "version: 1\nstages: [build]\njobs:\n  alpha:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n")
	p, err := q.Accounts.GetProject(ctx, first, project)
	if err != nil {
		t.Fatal(err)
	}
	second := uuid.New()
	if _, err = q.Pool.Exec(ctx, "INSERT INTO users(id,username,email,display_name,password_hash,platform_role,status,created_at,updated_at) VALUES($1,'second','second@example.test','Second','unused','member','active',now(),now())", second); err != nil {
		t.Fatal(err)
	}
	if err = q.Accounts.AddMember(ctx, first, p.OrganizationID, "second", "owner", "test"); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	start := make(chan struct{})
	for _, id := range []uuid.UUID{first, second} {
		go func() { <-start; results <- q.Accounts.SetMemberRole(ctx, id, p.OrganizationID, id, "member", "test") }()
	}
	close(start)
	a, b := <-results, <-results
	if !(a == nil && errors.Is(b, identity.ErrLastOwner) || b == nil && errors.Is(a, identity.ErrLastOwner)) {
		t.Fatal(a, b)
	}
}

func TestConcurrentAdminDisable(t *testing.T) {
	ctx := t.Context()
	q, first, project, _ := engineFixture(t, "version: 1\nstages: [build]\njobs:\n  alpha:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n")
	second, _, err := q.Accounts.CreateUser(ctx, first, "second", "second@example.test", "Second", "admin", "test")
	if err != nil {
		t.Fatal(err)
	}
	details, err := q.Accounts.GetProject(ctx, first, project)
	if err != nil {
		t.Fatal(err)
	}
	// Both stay organization owners so the race is only the last platform administrator.
	if err = q.Accounts.AddMember(ctx, first, details.OrganizationID, "second", "owner", "test"); err != nil {
		t.Fatal(err)
	}
	grantOwnerEverywhere(t, q, first, "second")
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, pair := range [][2]uuid.UUID{{first, second.ID}, {second.ID, first}} {
		go func() { <-start; results <- q.Accounts.DisableUser(ctx, pair[0], pair[1], "test") }()
	}
	close(start)
	a, b := <-results, <-results
	if !(a == nil && errors.Is(b, identity.ErrForbidden) || b == nil && errors.Is(a, identity.ErrForbidden)) {
		t.Fatal(a, b)
	}
	var active, disabled uuid.UUID
	if err = q.Pool.QueryRow(ctx, "SELECT a.id,d.id FROM users a CROSS JOIN users d WHERE a.status='active' AND d.status='disabled' AND a.platform_role='admin' AND d.platform_role='admin'").Scan(&active, &disabled); err != nil {
		t.Fatal(err)
	}
	if err = q.Accounts.EnableUser(ctx, disabled, disabled, "test"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatal(err)
	}
	if err = q.Accounts.RevokeUserSessions(ctx, disabled, active, "test"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatal(err)
	}
	if err = q.Accounts.EnableUser(ctx, active, disabled, "test"); err != nil {
		t.Fatal(err)
	}
}

func grantOwnerEverywhere(t *testing.T, q *engine.Store, actor uuid.UUID, username string) {
	t.Helper()
	rows, err := q.Pool.Query(t.Context(), `SELECT organization_id FROM memberships WHERE user_id=$1 AND role='owner'`, actor)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var orgs []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err = rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		orgs = append(orgs, id)
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, org := range orgs {
		var role string
		err = q.Pool.QueryRow(t.Context(), `SELECT m.role FROM memberships m JOIN users u ON u.id=m.user_id WHERE m.organization_id=$1 AND u.username=$2`, org, username).Scan(&role)
		if err == nil && role == "owner" {
			continue
		}
		if err = q.Accounts.AddMember(t.Context(), actor, org, username, "owner", "test"); err != nil {
			t.Fatal(err)
		}
	}
}
