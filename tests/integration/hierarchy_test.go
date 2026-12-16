//go:build integration

package integration

import (
	"aproximity.dev/flow/internal/platform/db"
	"github.com/google/uuid"
	"testing"
)

func TestHierarchyUpgrade(t *testing.T) {
	ctx := t.Context()
	dsn := disposableDatabase(t)
	fs, err := db.MigrationFS("")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Up(ctx, dsn, fs); err != nil {
		t.Fatal(err)
	}
	if err = db.Down(ctx, dsn, fs); err != nil {
		t.Fatal(err)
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
	if err = db.Up(ctx, dsn, fs); err != nil {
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
	reject("INSERT INTO access_roles(id,organization_id,name,scope,permissions) VALUES(gen_random_uuid(),$1,'Bad','group','{platform.admin.access}')", org)
	if err := db.Down(ctx, dsn, fs); err == nil {
		t.Fatal("unsafe downgrade")
	}
	run("DELETE FROM memberships WHERE user_id=$1", u)
	check("read")
	run("DELETE FROM project_memberships WHERE user_id=$1", u)
	check("")
}
