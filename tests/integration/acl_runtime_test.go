//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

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

func TestPlayOperatorRevocationBlocksLease(t *testing.T) {
	ctx := t.Context()
	source := "version: 1\nstages: [build]\njobs:\n  gate:\n    stage: build\n    image: alpine:3.22\n    when: manual\n    steps: [{run: echo gate}]\n"
	q, owner, project, tokens := engineFixture(t, source)
	operator, _, err := q.Accounts.CreateUser(ctx, owner, "operator", "operator@example.test", "Operator", "member", "test")
	if err != nil {
		t.Fatal(err)
	}
	details, err := q.Accounts.GetProject(ctx, owner, project)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.Accounts.AddMember(ctx, owner, details.OrganizationID, "operator", "member", "test"); err != nil {
		t.Fatal(err)
	}
	if err = q.Accounts.GrantProject(ctx, owner, project, "operator", "write", "test"); err != nil {
		t.Fatal(err)
	}
	run, _, err := q.CreateRun(ctx, owner, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	var job uuid.UUID
	if err = q.Pool.QueryRow(ctx, "SELECT id FROM job_runs WHERE pipeline_id=$1 AND name='gate'", run.ID).Scan(&job); err != nil {
		t.Fatal(err)
	}
	if err = q.Play(ctx, operator.ID, job, "test"); err != nil {
		t.Fatal(err)
	}
	if err = q.Accounts.DisableUser(ctx, owner, operator.ID, "test"); err != nil {
		t.Fatal(err)
	}
	if grant, err := q.Acquire(ctx, tokens[0]); err != nil || grant != nil {
		t.Fatalf("revoked operator still leased: %v %v", grant != nil, err)
	}
	var status string
	if err = q.Pool.QueryRow(ctx, "SELECT status FROM job_runs WHERE id=$1", job).Scan(&status); err != nil || status != "failed" {
		t.Fatalf("status %s %v", status, err)
	}
}

func TestEnvironmentGrantDoesNotReturnAfterProjectRegrant(t *testing.T) {
	ctx := t.Context()
	q, owner, project, _ := engineFixture(t, "version: 1\nstages: [build]\njobs:\n  alpha:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n")
	member, _, err := q.Accounts.CreateUser(ctx, owner, "deployer", "deployer@example.test", "Deployer", "member", "test")
	if err != nil {
		t.Fatal(err)
	}
	details, err := q.Accounts.GetProject(ctx, owner, project)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.Accounts.AddMember(ctx, owner, details.OrganizationID, "deployer", "member", "test"); err != nil {
		t.Fatal(err)
	}
	if err = q.Accounts.GrantProject(ctx, owner, project, "deployer", "write", "test"); err != nil {
		t.Fatal(err)
	}
	env := uuid.New()
	if _, err = q.Pool.Exec(ctx, `INSERT INTO environments (id, project_id, name, slug, kind, created_by, created_at, updated_at) VALUES ($1,$2,'stage','stage','staging',$3,now(),now())`, env, project, owner); err != nil {
		t.Fatal(err)
	}
	if _, err = q.Pool.Exec(ctx, `INSERT INTO environment_access (environment_id, subject_kind, subject_id, permission, created_at) VALUES ($1,'user',$2,'deploy',now())`, env, member.ID.String()); err != nil {
		t.Fatal(err)
	}
	if err = q.Accounts.RevokeProject(ctx, owner, project, member.ID, "test"); err != nil {
		t.Fatal(err)
	}
	var remaining int
	if err = q.Pool.QueryRow(ctx, `SELECT count(*) FROM environment_access WHERE environment_id=$1 AND subject_id=$2`, env, member.ID.String()).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("environment grant survived revoke: %d %v", remaining, err)
	}
	if err = q.Accounts.GrantProject(ctx, owner, project, "deployer", "write", "test"); err != nil {
		t.Fatal(err)
	}
	if err = q.Pool.QueryRow(ctx, `SELECT count(*) FROM environment_access WHERE environment_id=$1 AND subject_id=$2`, env, member.ID.String()).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("environment grant returned after re-grant: %d %v", remaining, err)
	}
}

func TestGroupManagerIsNotProjectMaintainer(t *testing.T) {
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
	s := identity.Service{Pool: pool}
	org, owner, user, project, group, binding := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	run := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	run("INSERT INTO organizations(id,name,slug,created_at) VALUES($1,'A','a',now())", org)
	run("INSERT INTO users(id,username,email,display_name,password_hash,platform_role,status,created_at,updated_at) VALUES($1,'owner','owner@example.test','Owner','unused','member','active',now(),now()),($2,'mgr','mgr@example.test','Mgr','unused','member','active',now(),now())", owner, user)
	run("INSERT INTO memberships VALUES($1,$2,'owner',now()),($1,$3,'member',now())", org, owner, user)
	run("INSERT INTO projects(id,organization_id,name,slug,created_at) VALUES($1,$2,'P','p',now())", project, org)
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
	change(identity.AccessChange{ID: &group, Action: "group.create", Name: "Group", Slug: "group"})
	change(identity.AccessChange{Action: "project.move", ID: &project, Group: &group})
	manager := "manager"
	change(identity.AccessChange{Action: "grant", ID: &binding, User: &user, Group: &group, Builtin: &manager})
	p, err := s.GetProject(ctx, user, project)
	if err != nil {
		t.Fatal(err)
	}
	if p.Role != "write" || !p.Allows(identity.PermPipelineWrite) || !p.Allows(identity.PermGroupManage) {
		t.Fatalf("manager rights %+v", p)
	}
	if p.Allows(identity.PermSecretManage) || p.Allows(identity.PermStateManage) || p.Allows(identity.PermPipelineRunProtected) {
		t.Fatalf("manager received maintainer rights %+v", p)
	}
}

func TestExpandedCustomRoleAndRejectedSystemGrant(t *testing.T) {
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
	s := identity.Service{Pool: pool}
	org, owner, user, project, role, binding := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	run := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	run("INSERT INTO organizations(id,name,slug,created_at) VALUES($1,'A','a',now())", org)
	run("INSERT INTO users(id,username,email,display_name,password_hash,platform_role,status,created_at,updated_at) VALUES($1,'owner','owner@example.test','Owner','unused','member','active',now(),now()),($2,'dev','dev@example.test','Dev','unused','member','active',now(),now())", owner, user)
	run("INSERT INTO memberships VALUES($1,$2,'owner',now()),($1,$3,'member',now())", org, owner, user)
	run("INSERT INTO projects(id,organization_id,name,slug,created_at) VALUES($1,$2,'P','p',now())", project, org)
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
	change(identity.AccessChange{Action: "role.create", ID: &role, Scope: "project", Name: "Secrets", Permissions: []string{"secret.manage", "pipeline.write", "variable.manage", "environment.manage", "state.manage", "state.read"}})
	change(identity.AccessChange{Action: "grant", ID: &binding, User: &user, Project: &project, Role: &role})
	p, err := s.GetProject(ctx, user, project)
	if err != nil || !p.Allows(identity.PermSecretManage) || !p.Allows(identity.PermPipelineWrite) || p.Allows(identity.PermRunnerManage) {
		t.Fatal(p, err)
	}
	accounts, err := identity.NewService(pool, "local-bootstrap-token-1", time.Hour, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	key := bytes.Repeat([]byte{3}, 32)
	if _, err = (&variables.Store{Pool: pool, Accounts: accounts, Key: key}).Create(ctx, user, project, "TOKEN", "supersecret", true, "test"); err != nil {
		t.Fatalf("custom secret.manage: %v", err)
	}
	if _, err = (&deploy.Service{Pool: pool, Accounts: accounts, Key: key}).CreateEnvironment(ctx, user, project, deploy.Environment{Name: "stage", Kind: "testing"}, "test"); err != nil {
		t.Fatalf("custom environment.manage: %v", err)
	}
	storage, err := blobstore.OpenLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = storage.Close() })
	if _, err = (&tfstate.Store{Pool: pool, Accounts: accounts, Backend: "local", Local: storage, Key: key}).Create(ctx, user, project, "app", "test"); err != nil {
		t.Fatalf("custom state.manage: %v", err)
	}
	viewer := uuid.New()
	run("INSERT INTO users(id,username,email,display_name,password_hash,platform_role,status,created_at,updated_at) VALUES($1,'viewer','viewer@example.test','Viewer','unused','member','active',now(),now())", viewer)
	run("INSERT INTO memberships VALUES($1,$2,'member',now())", org, viewer)
	run("INSERT INTO project_memberships(project_id,user_id,role,created_at) VALUES($1,$2,'read',now())", project, viewer)
	if _, err = (&variables.Store{Pool: pool, Accounts: accounts, Key: key}).Create(ctx, viewer, project, "DENIED", "supersecret", true, "test"); err == nil {
		t.Fatal("viewer created a secret")
	}
	badID := uuid.New()
	bad := identity.AccessChange{Action: "role.create", ID: &badID, Scope: "project", Name: "Bad", Permissions: []string{"runner.manage"}}
	if _, err = s.ChangeAccess(ctx, owner, org, bad, "test"); err == nil {
		t.Fatal("accepted runner.manage in a custom role")
	}
}

func TestAuditCursorWalksPastOnePage(t *testing.T) {
	ctx := t.Context()
	q, owner, _, _ := engineFixture(t, "version: 1\nstages: [build]\njobs:\n  alpha:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n")
	for i := 0; i < 3; i++ {
		if _, err := q.Pool.Exec(ctx, "INSERT INTO audit_events (id,actor_id,action,target,result,request_id,created_at) VALUES (gen_random_uuid(),$1,'audit.page',$2,'ok','test',now())", owner, uuid.NewString()); err != nil {
			t.Fatal(err)
		}
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := server.NewHandler(server.Options{Logger: log, Identity: &identity.Handler{Service: q.Accounts, Log: log}})
	csrf, csrfCookie := csrfToken(t, handler)
	token := uuid.NewString()
	if _, err := q.Pool.Exec(ctx, "INSERT INTO sessions (id,user_id,token_hash,expires_at,created_at) VALUES(gen_random_uuid(),$1,$2,now()+interval '1 hour',now())", owner, identity.TokenHash(token)); err != nil {
		t.Fatal(err)
	}
	session := []http.Cookie{csrfCookie, {Name: "aflow_session", Value: token}}
	_ = csrf
	first := call(t, handler, http.MethodGet, "/api/v1/admin/audit?action=audit.page&limit=2", nil, session)
	if first.Code != 200 {
		t.Fatalf("audit %d %s", first.Code, first.Body.String())
	}
	var page struct {
		Items      []map[string]any `json:"items"`
		NextCursor string           `json:"next_cursor"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &page); err != nil || len(page.Items) != 2 || page.NextCursor == "" {
		t.Fatalf("first page %+v %v", page, err)
	}
	second := call(t, handler, http.MethodGet, "/api/v1/admin/audit?action=audit.page&limit=2&cursor="+page.NextCursor, nil, session)
	if second.Code != 200 {
		t.Fatalf("second %d %s", second.Code, second.Body.String())
	}
	if err := json.Unmarshal(second.Body.Bytes(), &page); err != nil || len(page.Items) == 0 {
		t.Fatalf("second page %+v %v", page, err)
	}
}

func TestPausedScheduleIsSkipped(t *testing.T) {
	ctx := t.Context()
	q, owner, project, _ := engineFixture(t, "version: 1\nstages: [build]\njobs:\n  alpha:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n")
	id := uuid.New()
	if _, err := q.Pool.Exec(ctx, `INSERT INTO pipeline_schedules (id, project_id, snapshot_id, schedule_key, actor_id, cron, timezone, git_ref, active, paused, version, misfire, trust_authorized)
		SELECT $1, $2, id, 'nightly', $3, '0 0 * * *', 'UTC', '', true, true, 1, 'skip', false FROM pipeline_snapshots WHERE project_id=$2 ORDER BY created_at DESC LIMIT 1`, id, project, owner); err != nil {
		t.Fatal(err)
	}
	items, err := q.ListSchedules(ctx, owner, project)
	if err != nil || len(items) != 1 || !items[0].Paused {
		t.Fatalf("list %+v %v", items, err)
	}
	if err = q.SetSchedulePaused(ctx, owner, id, false, "test"); err != nil {
		t.Fatal(err)
	}
	items, err = q.ListSchedules(ctx, owner, project)
	if err != nil || items[0].Paused {
		t.Fatalf("resume %+v %v", items, err)
	}
	history, err := q.ListScheduleHistory(ctx, owner, project)
	if err != nil || history == nil {
		t.Fatalf("history %+v %v", history, err)
	}
	if err = q.SetSchedulePaused(ctx, owner, id, true, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err = q.Pool.Exec(ctx, `UPDATE pipeline_schedules SET cron='* * * * *' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	q.Now = func() time.Time { return time.Date(2026, 12, 20, 16, 0, 0, 0, time.UTC) }
	q.TickSchedules(ctx, nil)
	var runs int
	if err = q.Pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_runs WHERE project_id=$1 AND trigger_source='schedule'`, project).Scan(&runs); err != nil || runs != 0 {
		t.Fatalf("paused schedule started %d %v", runs, err)
	}
	if err = q.SetSchedulePaused(ctx, owner, id, false, "test"); err != nil {
		t.Fatal(err)
	}
	q.TickSchedules(ctx, nil)
	if err = q.Pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_runs WHERE project_id=$1 AND trigger_source='schedule'`, project).Scan(&runs); err != nil || runs != 1 {
		t.Fatalf("resumed schedule runs %d %v", runs, err)
	}
}

func TestQueuedJobReportsWaitDuration(t *testing.T) {
	ctx := t.Context()
	q, owner, project, _ := engineFixture(t, "version: 1\nstages: [build]\njobs:\n  alpha:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n")
	run, _, err := q.CreateRun(ctx, owner, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := q.GetRun(ctx, owner, run.ID)
	if err != nil || len(loaded.Jobs) == 0 || loaded.Jobs[0].QueueWaitMS == nil {
		t.Fatalf("wait %+v %v", loaded.Jobs, err)
	}
}

func TestAuditCSVExportStaysAdminScoped(t *testing.T) {
	ctx := t.Context()
	q, owner, _, _ := engineFixture(t, "version: 1\nstages: [build]\njobs:\n  alpha:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n")
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := server.NewHandler(server.Options{Logger: log, Identity: &identity.Handler{Service: q.Accounts, Log: log}})
	token := uuid.NewString()
	if _, err := q.Pool.Exec(ctx, "INSERT INTO sessions (id,user_id,token_hash,expires_at,created_at) VALUES(gen_random_uuid(),$1,$2,now()+interval '1 hour',now())", owner, identity.TokenHash(token)); err != nil {
		t.Fatal(err)
	}
	session := []http.Cookie{{Name: "aflow_session", Value: token}}
	exported := call(t, handler, http.MethodGet, "/api/v1/admin/audit?export=csv&limit=10", nil, session)
	if exported.Code != 200 || exported.Header().Get("Content-Type") != "text/csv; charset=utf-8" || exported.Body.Len() == 0 {
		t.Fatalf("export %d %s %s", exported.Code, exported.Header().Get("Content-Type"), exported.Body.String())
	}
	member, _, err := q.Accounts.CreateUser(ctx, owner, "auditor", "auditor@example.test", "Auditor", "member", "test")
	if err != nil {
		t.Fatal(err)
	}
	memberToken := uuid.NewString()
	if _, err := q.Pool.Exec(ctx, "INSERT INTO sessions (id,user_id,token_hash,expires_at,created_at) VALUES(gen_random_uuid(),$1,$2,now()+interval '1 hour',now())", member.ID, identity.TokenHash(memberToken)); err != nil {
		t.Fatal(err)
	}
	denied := call(t, handler, http.MethodGet, "/api/v1/admin/audit?export=csv", nil, []http.Cookie{{Name: "aflow_session", Value: memberToken}})
	if denied.Code != 403 {
		t.Fatalf("member export %d %s", denied.Code, denied.Body.String())
	}
}

func TestLogsStopAfterProjectRevoke(t *testing.T) {
	ctx := t.Context()
	q, owner, project, _ := engineFixture(t, "version: 1\nstages: [build]\njobs:\n  alpha:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n")
	member, _, err := q.Accounts.CreateUser(ctx, owner, "reader", "reader@example.test", "Reader", "member", "test")
	if err != nil {
		t.Fatal(err)
	}
	details, err := q.Accounts.GetProject(ctx, owner, project)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.Accounts.AddMember(ctx, owner, details.OrganizationID, "reader", "member", "test"); err != nil {
		t.Fatal(err)
	}
	if err = q.Accounts.GrantProject(ctx, owner, project, "reader", "read", "test"); err != nil {
		t.Fatal(err)
	}
	run, _, err := q.CreateRun(ctx, owner, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	var job, attempt uuid.UUID
	if err = q.Pool.QueryRow(ctx, "SELECT id FROM job_runs WHERE pipeline_id=$1", run.ID).Scan(&job); err != nil {
		t.Fatal(err)
	}
	attempt = uuid.New()
	if _, err = q.Pool.Exec(ctx, `INSERT INTO job_attempts (id, job_id, number, status, fencing_epoch, created_at) VALUES ($1,$2,1,'running',1,now())`, attempt, job); err != nil {
		t.Fatal(err)
	}
	store := &logs.Store{Pool: q.Pool, Accounts: q.Accounts}
	if _, err = store.Read(ctx, member.ID, attempt, 0, 10); err != nil {
		t.Fatal(err)
	}
	if err = q.Accounts.RevokeProject(ctx, owner, project, member.ID, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Read(ctx, member.ID, attempt, 0, 10); err == nil {
		t.Fatal("revoked reader still read logs")
	}
}

func TestForeignOrganizationProjectIsHidden(t *testing.T) {
	ctx := t.Context()
	q, owner, project, _ := engineFixture(t, "version: 1\nstages: [build]\njobs:\n  alpha:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n")
	outsider, _, err := q.Accounts.CreateUser(ctx, owner, "outsider", "outsider@example.test", "Outsider", "member", "test")
	if err != nil {
		t.Fatal(err)
	}
	org, err := q.Accounts.CreateOrganization(ctx, outsider.ID, "Other", "test")
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := q.Accounts.CreateProject(ctx, outsider.ID, org.ID, "secret", "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = q.Accounts.GetProject(ctx, owner, foreign.ID); err == nil {
		t.Fatal("platform administrator read a foreign project")
	}
	if _, err = q.Accounts.GetProject(ctx, outsider.ID, project); err == nil {
		t.Fatal("foreign member read the first organization project")
	}
}
