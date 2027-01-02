//go:build integration

package integration

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/platform/db"
)

func TestLegacyDeliveryUpgrade(t *testing.T) {
	ctx := t.Context()
	q, actor, project, _ := engineFixture(t, "version: 2\nname: upgrade\non:\n  schedule:\n    - cron: \"0 2 * * *\"\njobs:\n  build:\n    image: alpine:3.22\n    run: echo before\n")
	run, _, err := q.CreateRun(ctx, actor, project, "before", "test", engine.RunMeta{Trigger: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	pool := q.Pool
	dsn := pool.Config().ConnString()
	files, err := db.MigrationFS("")
	if err != nil {
		t.Fatal(err)
	}
	// Both newer schemas are still empty of activation and inbox data here.
	for range 2 {
		if err = db.Down(ctx, dsn, files); err != nil {
			t.Fatal(err)
		}
	}
	id, receipt := uuid.New(), uuid.New()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, e := pool.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec(`INSERT INTO git_integrations(id,organization_id,created_by,provider,name,base_url,status,webhook_secret,key_id,created_at,updated_at)
 SELECT $1,organization_id,$2,'github','test','https://api.github.com','active','fixture','test',now(),now() FROM projects WHERE id=$3`, id, actor, project)
	exec(`INSERT INTO repositories(id,integration_id,project_id,external_id,owner,name,clone_url,default_branch,created_at) VALUES(gen_random_uuid(),$1,$2,'10','test','flow','https://github.com/test/flow.git','main',now())`, id, project)
	exec(`INSERT INTO webhook_deliveries(id,integration_id,delivery_id,event,detail,pipeline_id,created_at) VALUES ($1,$2,'legacy','push','started',$3,now())`, receipt, id, run.ID)
	history := func() string {
		t.Helper()
		var value string
		if err := pool.QueryRow(ctx, `SELECT jsonb_build_array(
 (SELECT to_jsonb(r) FROM pipeline_runs r WHERE id=$1),
 (SELECT to_jsonb(s) FROM pipeline_schedules s WHERE project_id=$2),
 (SELECT to_jsonb(d) FROM pipeline_definitions d WHERE project_id=$2),
 (SELECT jsonb_agg(id ORDER BY id) FROM runners),
 (SELECT jsonb_agg(to_jsonb(m) ORDER BY user_id) FROM memberships m),
 (SELECT jsonb_build_array(id,integration_id,delivery_id,event,detail,pipeline_id,created_at) FROM webhook_deliveries WHERE id=$3))::text`, run.ID, project, receipt).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	before := history()
	if err = db.Up(ctx, dsn, migrationsThrough(t, files, "00037")); err != nil || history() != before {
		t.Fatalf("36 to 37: %v", err)
	}
	exec("UPDATE repositories SET source_epoch=gen_random_uuid() WHERE project_id=$1", project)
	if err = db.Down(ctx, dsn, files); err == nil || !strings.Contains(err.Error(), "Cannot discard source history") {
		t.Fatalf("unsafe source downgrade: %v", err)
	}
	if err = db.Up(ctx, dsn, files); err != nil || history() != before {
		t.Fatalf("37 to 38: %v", err)
	}
	var legacy bool
	if err = pool.QueryRow(ctx, `SELECT source_key='' AND fingerprint IS NULL AND project_id IS NULL AND facts IS NULL AND next_try IS NULL FROM webhook_deliveries WHERE id=$1`, receipt).Scan(&legacy); err != nil || !legacy {
		t.Fatalf("legacy replay or synthesized origin: %v", err)
	}
}
