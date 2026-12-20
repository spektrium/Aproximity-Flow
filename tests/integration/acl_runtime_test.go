//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/blobstore"
	"aproximity.dev/flow/internal/compiler"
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
	// Schema 32 folds a custom binding into read plus explicit grants.
	for _, grant := range identity.Delegated() {
		change(identity.AccessChange{Action: "role.edit", ID: &role, Scope: "project", Name: "Single", Permissions: []string{grant}})
		current, err := s.GetProject(ctx, user, project)
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range append(identity.Delegated(), identity.PermRunnerManage, identity.PermMembersManage, identity.PermGroupManage) {
			want := key == grant || identity.RoleAllows("read", key)
			if current.Allows(key) != want {
				t.Fatalf("grant %s, permission %s: want %t, got %+v", grant, key, want, current)
			}
		}
	}
	change(identity.AccessChange{Action: "revoke", ID: &binding})
	if _, err = s.GetProject(ctx, user, project); err == nil {
		t.Fatal("revoked custom role retained project visibility")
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
	ids := []string{"ffffffff-ffff-4fff-8fff-ffffffffffff", "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"}
	stamp := "2026-01-02T03:04:05.123456Z"
	target := "=SUM(1,2)/quoted\n\"text\""
	if _, err := q.Pool.Exec(ctx, `INSERT INTO audit_events (id,actor_id,action,target,result,request_id,created_at)
 VALUES ($1,$2,'audit.csv',$3,'ok',' @ref',$4::text::timestamptz),($5,NULL,'audit.csv','safe/path','denied','test',$4::text::timestamptz)`, ids[0], owner, target, stamp, ids[1]); err != nil {
		t.Fatal(err)
	}
	header := []string{"id", "created_at", "actor_id", "action", "target", "scope", "result", "request_id"}
	want := [][]string{
		{ids[0], stamp, owner.String(), "audit.csv", "'" + target, "'=SUM(1,2)", "ok", "' @ref"},
		{ids[1], stamp, "", "audit.csv", "safe/path", "safe", "denied", "test"},
	}
	path := "/api/v1/admin/audit?export=csv&action=audit.csv&limit=1"
	for i, row := range want {
		exported := call(t, handler, http.MethodGet, path, nil, session)
		records, err := csv.NewReader(exported.Body).ReadAll()
		if exported.Code != 200 || exported.Header().Get("Content-Type") != "text/csv; charset=utf-8" || err != nil || !reflect.DeepEqual(records, [][]string{header, row}) {
			t.Fatalf("page %d: status %d rows %#v err %v", i, exported.Code, records, err)
		}
		next := exported.Header().Get("X-Next-Cursor")
		if (next != "") != (i == 0) {
			t.Fatalf("unexpected continuation %q", next)
		}
		path += "&cursor=" + next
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

func TestResolvedCatalogKeepsEnvironmentAndAuditGrants(t *testing.T) {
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
	change(identity.AccessChange{Action: "role.create", ID: &role, Scope: "project", Name: "Ship", Permissions: []string{"environment.deploy", "environment.approve", "audit.read"}})
	change(identity.AccessChange{Action: "grant", ID: &binding, User: &user, Project: &project, Role: &role})
	p, err := s.GetProject(ctx, user, project)
	if err != nil || !p.Allows(identity.PermEnvironmentDeploy) || !p.Allows(identity.PermEnvironmentApprove) || !p.Allows(identity.PermAuditRead) {
		t.Fatalf("resolved grants %+v %v", p, err)
	}
	if !containsPermission(p.Permissions, identity.PermEnvironmentDeploy) || !containsPermission(p.Permissions, identity.PermAuditRead) {
		t.Fatalf("API permissions dropped grants: %v", p.Permissions)
	}
}

func containsPermission(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func TestProjectAuditStaysScoped(t *testing.T) {
	ctx := t.Context()
	q, owner, project, _ := engineFixture(t, "version: 1\nstages: [build]\njobs:\n  alpha:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n")
	reader, _, err := q.Accounts.CreateUser(ctx, owner, "auditor", "auditor@example.test", "Auditor", "member", "test")
	if err != nil {
		t.Fatal(err)
	}
	details, err := q.Accounts.GetProject(ctx, owner, project)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.Accounts.AddMember(ctx, owner, details.OrganizationID, "auditor", "member", "test"); err != nil {
		t.Fatal(err)
	}
	if err = q.Accounts.GrantProject(ctx, owner, project, "auditor", "read", "test"); err != nil {
		t.Fatal(err)
	}
	if _, err = q.Pool.Exec(ctx, `INSERT INTO audit_events (id,actor_id,action,target,result,request_id,created_at) VALUES (gen_random_uuid(),$1,'engine.run',$2,'ok','test',now()), (gen_random_uuid(),$1,'platform.user','platform','ok','test',now())`, owner, project.String()); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := server.NewHandler(server.Options{Logger: log, Engine: &engine.Handler{Store: q, Log: log}, Identity: &identity.Handler{Service: q.Accounts, Log: log}})
	csrf, csrfCookie := csrfToken(t, handler)
	token := uuid.NewString()
	if _, err = q.Pool.Exec(ctx, "INSERT INTO sessions (id,user_id,token_hash,expires_at,created_at) VALUES(gen_random_uuid(),$1,$2,now()+interval '1 hour',now())", reader.ID, identity.TokenHash(token)); err != nil {
		t.Fatal(err)
	}
	session := []http.Cookie{csrfCookie, {Name: "aflow_session", Value: token}}
	_ = csrf
	denied := call(t, handler, http.MethodGet, "/api/v1/projects/"+project.String()+"/audit", nil, session)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("viewer audit %d %s", denied.Code, denied.Body.String())
	}
	system := call(t, handler, http.MethodGet, "/api/v1/admin/audit", nil, session)
	if system.Code != http.StatusForbidden {
		t.Fatalf("viewer system audit %d", system.Code)
	}
	if err = q.Accounts.GrantProject(ctx, owner, project, "auditor", "admin", "test"); err != nil {
		t.Fatal(err)
	}
	definition := uuid.New()
	if _, err = q.Pool.Exec(ctx, `INSERT INTO pipeline_definitions(id,project_id,path,name,source_kind,created_at,updated_at) VALUES($1,$2,'audit.yml','audit','managed',now(),now())`, definition, project); err != nil {
		t.Fatal(err)
	}
	if _, err = q.Pool.Exec(ctx, `INSERT INTO audit_events(id,action,target,result,request_id,created_at) VALUES(gen_random_uuid(),'compiler.definition',$1,'ok','deleted-resource',now()),(gen_random_uuid(),'identity.login',$2,'denied','system-only',now())`, definition.String(), project.String()); err != nil {
		t.Fatal(err)
	}
	if _, err = q.Pool.Exec(ctx, "DELETE FROM pipeline_definitions WHERE id=$1", definition); err != nil {
		t.Fatal(err)
	}
	ok := call(t, handler, http.MethodGet, "/api/v1/projects/"+project.String()+"/audit", nil, session)
	if !strings.Contains(ok.Body.String(), "deleted-resource") || strings.Contains(ok.Body.String(), "system-only") {
		t.Fatalf("historical scope: %s", ok.Body.String())
	}
	if ok.Code != http.StatusOK || !bytes.Contains(ok.Body.Bytes(), []byte(project.String())) || bytes.Contains(ok.Body.Bytes(), []byte(`"target":"platform"`)) {
		t.Fatalf("scoped audit %d %s", ok.Code, ok.Body.String())
	}
}

func TestRetryUsesTheNewOperatorForDeploy(t *testing.T) {
	ctx := t.Context()
	source := "version: 3\njobs:\n  ship:\n    image: alpine:3.22\n    manual: true\n    environment: staging\n    steps: [{run: echo ship}]\n"
	q, owner, project, _ := engineFixture(t, source)
	q.Deploy = &deploy.Service{Pool: q.Pool, Accounts: q.Accounts}
	if _, err := q.Deploy.CreateEnvironment(ctx, owner, project, deploy.Environment{Name: "staging", Kind: "testing"}, "test"); err != nil {
		t.Fatal(err)
	}
	first, _, err := q.Accounts.CreateUser(ctx, owner, "first", "first@example.test", "First", "member", "test")
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := q.Accounts.CreateUser(ctx, owner, "second", "second@example.test", "Second", "member", "test")
	if err != nil {
		t.Fatal(err)
	}
	details, err := q.Accounts.GetProject(ctx, owner, project)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"first", "second"} {
		if err = q.Accounts.AddMember(ctx, owner, details.OrganizationID, name, "member", "test"); err != nil {
			t.Fatal(err)
		}
		if err = q.Accounts.GrantProject(ctx, owner, project, name, "admin", "test"); err != nil {
			t.Fatal(err)
		}
	}
	run, _, err := q.CreateRun(ctx, owner, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	var job uuid.UUID
	if err = q.Pool.QueryRow(ctx, `SELECT id FROM job_runs WHERE pipeline_id=$1`, run.ID).Scan(&job); err != nil {
		t.Fatal(err)
	}
	if err = q.Play(ctx, first.ID, job, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err = q.Pool.Exec(ctx, `UPDATE job_runs SET status='failed', finished_at=now() WHERE id=$1`, job); err != nil {
		t.Fatal(err)
	}
	if err = q.Accounts.GrantProject(ctx, owner, project, "first", "write", "test"); err != nil {
		t.Fatal(err)
	}
	if err = q.Retry(ctx, second.ID, job, "test"); err != nil {
		t.Fatal(err)
	}
	var operator uuid.UUID
	var status string
	if err = q.Pool.QueryRow(ctx, `SELECT operator_id, status FROM job_runs WHERE id=$1`, job).Scan(&operator, &status); err != nil {
		t.Fatal(err)
	}
	if operator != second.ID {
		t.Fatalf("retry kept operator %s", operator)
	}
	if status != "queued" {
		t.Fatalf("retry by a current deployer stayed %s", status)
	}
}

func TestPauseBetweenReadAndReserveDoesNotStart(t *testing.T) {
	ctx := t.Context()
	q, owner, project, _ := engineFixture(t, "version: 1\nstages: [build]\njobs:\n  alpha:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n")
	id := uuid.New()
	if _, err := q.Pool.Exec(ctx, `INSERT INTO pipeline_schedules (id, project_id, snapshot_id, schedule_key, actor_id, cron, timezone, git_ref, active, paused, version, misfire, trust_authorized)
		SELECT $1, $2, id, 'race', $3, '* * * * *', 'UTC', '', true, false, 1, 'skip', false FROM pipeline_snapshots WHERE project_id=$2 ORDER BY created_at DESC LIMIT 1`, id, project, owner); err != nil {
		t.Fatal(err)
	}
	q.Now = func() time.Time { return time.Date(2026, 12, 20, 16, 0, 0, 0, time.UTC) }
	q.ScheduleBeforeReserve = func(ctx context.Context, scheduleID uuid.UUID) {
		if err := q.SetSchedulePaused(ctx, owner, scheduleID, true, "test"); err != nil {
			t.Fatal(err)
		}
	}
	q.TickSchedules(ctx, nil)
	var runs int
	if err := q.Pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_runs WHERE project_id=$1 AND trigger_source='schedule'`, project).Scan(&runs); err != nil || runs != 0 {
		t.Fatalf("pause during reservation started %d %v", runs, err)
	}
}

func TestManualGitScheduleResolvesCurrentRef(t *testing.T) {
	ctx := t.Context()
	source := "version: 1\nstages: [build]\njobs:\n  alpha:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n"
	q, owner, project, _ := engineFixture(t, source)
	q.Documents = &compiler.Store{Pool: q.Pool, Accounts: q.Accounts}
	sha := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	q.Resolve = func(context.Context, uuid.UUID, string) (string, string, error) {
		return sha, "https://git.example.test/flow.git", nil
	}
	q.ReadFile = func(_ context.Context, _ uuid.UUID, _ string, path string) (string, error) {
		if path != ".flow.yaml" {
			return "", engine.ErrNotFound
		}
		return source, nil
	}
	def := uuid.New()
	var snapshot uuid.UUID
	if err := q.Pool.QueryRow(ctx, `SELECT id FROM pipeline_snapshots WHERE project_id=$1 ORDER BY created_at DESC LIMIT 1`, project).Scan(&snapshot); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Pool.Exec(ctx, `INSERT INTO pipeline_definitions (id, project_id, path, name, source_kind, enabled, missing, snapshot_id, commit_sha, created_at, updated_at) VALUES ($1,$2,'.flow.yaml','ci','git',true,false,$3,$4,now(),now())`, def, project, snapshot, sha); err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	if _, err := q.Pool.Exec(ctx, `INSERT INTO pipeline_schedules (id, project_id, snapshot_id, schedule_key, actor_id, cron, timezone, git_ref, active, paused, version, misfire, trust_authorized, definition_id)
		VALUES ($1,$2,$3,'git-nightly',$4,'0 0 * * *','UTC','refs/heads/main',true,false,1,'skip',false,$5)`, id, project, snapshot, owner, def); err != nil {
		t.Fatal(err)
	}
	run, err := q.RunSchedule(ctx, owner, id, "test")
	if err != nil {
		t.Fatal(err)
	}
	if run.SHA != sha || run.Ref != "refs/heads/main" {
		t.Fatalf("manual git schedule %+v", run)
	}
}

func TestProjectMembersStayWithOrganizationManagers(t *testing.T) {
	ctx := t.Context()
	q, owner, project, _ := engineFixture(t, "version: 1\nstages: [build]\njobs:\n  alpha:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n")
	admin, _, err := q.Accounts.CreateUser(ctx, owner, "maintainer", "maintainer@example.test", "Maintainer", "member", "test")
	if err != nil {
		t.Fatal(err)
	}
	details, err := q.Accounts.GetProject(ctx, owner, project)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.Accounts.AddMember(ctx, owner, details.OrganizationID, "maintainer", "member", "test"); err != nil {
		t.Fatal(err)
	}
	if err = q.Accounts.GrantProject(ctx, owner, project, "maintainer", "admin", "test"); err != nil {
		t.Fatal(err)
	}
	_, listed, err := q.Accounts.ProjectMembers(ctx, admin.ID, project)
	if err != nil || len(listed) != 0 {
		t.Fatalf("project admin listed members: %v %v", listed, err)
	}
	if err = q.Accounts.GrantProject(ctx, admin.ID, project, "maintainer", "write", "test"); err == nil {
		t.Fatal("project admin granted a project role")
	}
	projectView, err := q.Accounts.GetProject(ctx, admin.ID, project)
	if err != nil || containsPermission(projectView.Permissions, identity.PermMembersManage) {
		t.Fatalf("project admin received members.manage: %+v %v", projectView.Permissions, err)
	}
	_, ownerListed, err := q.Accounts.ProjectMembers(ctx, owner, project)
	if err != nil || len(ownerListed) == 0 {
		t.Fatalf("organization owner lost the member list: %v %v", ownerListed, err)
	}
}

func TestProjectAuditExportLimitAndRevocation(t *testing.T) {
	ctx := t.Context()
	q, owner, project, _ := engineFixture(t, "version: 2\njobs:\n  check:\n    image: alpine:3.22\n    run: echo check\n")
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := server.NewHandler(server.Options{Logger: log, Identity: &identity.Handler{Service: q.Accounts, Log: log}})
	other, _, err := q.Accounts.CreateUser(ctx, owner, "platform", "platform@example.test", "Platform", "admin", "test")
	if err != nil {
		t.Fatal(err)
	}
	token := uuid.NewString()
	if _, err = q.Pool.Exec(ctx, "INSERT INTO sessions (id,user_id,token_hash,expires_at,created_at) VALUES(gen_random_uuid(),$1,$2,now()+interval '1 hour',now())", other.ID, identity.TokenHash(token)); err != nil {
		t.Fatal(err)
	}
	session := []http.Cookie{{Name: "aflow_session", Value: token}}
	path := "/api/v1/projects/" + project.String() + "/audit?export=csv&action=engine.run&result=ok&from=2026-02-01T00:00:00Z&to=2026-02-02T00:00:00Z"
	if res := call(t, handler, http.MethodGet, path, nil, nil); res.Code != 401 {
		t.Fatalf("anonymous %d", res.Code)
	}
	expectHidden := func() {
		t.Helper()
		res := call(t, handler, http.MethodGet, path, nil, session)
		if res.Code != 404 || res.Header().Get("X-Next-Cursor") != "" || strings.Contains(res.Body.String(), "export-marker") {
			t.Fatalf("foreign audit %d", res.Code)
		}
	}
	if _, err = q.Pool.Exec(ctx, `INSERT INTO audit_events(id,actor_id,action,target,result,request_id,created_at)
 SELECT gen_random_uuid(),$1,'engine.run',$2,'ok','export-marker','2026-02-01'::date AT TIME ZONE 'UTC' FROM generate_series(1,1001)`, owner, project.String()); err != nil {
		t.Fatal(err)
	}
	expectHidden()
	p, err := q.Accounts.GetProject(ctx, owner, project)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.Accounts.AddMember(ctx, owner, p.OrganizationID, "platform", "member", "test"); err != nil {
		t.Fatal(err)
	}
	if err = q.Accounts.GrantProject(ctx, owner, project, "platform", "admin", "test"); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for page, n := range []int{1000, 1} {
		res := call(t, handler, http.MethodGet, path, nil, session)
		rows, err := csv.NewReader(res.Body).ReadAll()
		if err != nil || res.Code != 200 || len(rows) != n+1 {
			t.Fatalf("page %d status %d rows %d err %v", page, res.Code, len(rows), err)
		}
		for _, row := range rows[1:] {
			if seen[row[0]] || row[2] != owner.String() || row[4] != project.String() || row[7] != "export-marker" {
				t.Fatal("incorrect or duplicate export row")
			}
			seen[row[0]] = true
		}
		next := res.Header().Get("X-Next-Cursor")
		if (next != "") != (page == 0) {
			t.Fatal("bad continuation")
		}
		if page == 0 {
			path += "&cursor=" + next
		}
	}
	if err = q.Accounts.RevokeProject(ctx, owner, project, other.ID, "test"); err != nil {
		t.Fatal(err)
	}
	expectHidden()
}
