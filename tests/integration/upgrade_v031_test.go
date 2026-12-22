//go:build integration

package integration

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"

	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/variables"
)

// TestUpgradeFromV031TagKeepsHistory blocks a context downgrade and restores a dump.
// Migrations 00001–00023 in this tree match the v0.3.1 tag. The rehearsal applies that
// set, inserts history, then applies 00024–00035 from the candidate.
func TestUpgradeFromV031TagKeepsHistory(t *testing.T) {
	ctx := context.Background()
	source := disposableDatabase(t)
	restored := disposableDatabase(t)
	current, err := db.MigrationFS("")
	if err != nil {
		t.Fatal(err)
	}
	legacy := migrationsThrough(t, current, "00023")
	if len(legacy) != 23 {
		t.Fatalf("v0.3.1 migration count %d", len(legacy))
	}
	if err := db.Up(ctx, source, legacy); err != nil {
		t.Fatal(err)
	}

	pool, err := db.OpenPool(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	user, org, project := uuid.New(), uuid.New(), uuid.New()
	snapshot, run, job, attempt, cache := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	const (
		sha = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		ref = "refs/heads/main"
	)
	seeds := []struct {
		query string
		args  []any
	}{
		{`INSERT INTO users (id,username,email,display_name,password_hash,platform_role,status,created_at,updated_at)
			VALUES ($1,'legacy','legacy@example.test','Legacy','unused','admin','active',now(),now())`, []any{user}},
		{`INSERT INTO organizations (id,name,slug,created_at) VALUES ($1,'Legacy','legacy',now())`, []any{org}},
		{`INSERT INTO projects (id,organization_id,name,slug,created_at) VALUES ($1,$2,'Legacy','legacy',now())`, []any{project, org}},
		{`INSERT INTO memberships (organization_id,user_id,role,created_at) VALUES ($1,$2,'owner',now())`, []any{org, user}},
		{`INSERT INTO pipeline_snapshots (id,project_id,source_yaml,compiled,compiler_version,digest,created_by,created_at)
			VALUES ($1,$2,'version: 1' || E'\n','{"name":"legacy"}'::jsonb,'1','digest-legacy',$3,now())`, []any{snapshot, project, user}},
		{`INSERT INTO pipeline_runs (id,project_id,snapshot_id,number,status,cancel_requested,sha,git_ref,trigger_source,created_by,created_at)
			VALUES ($1,$2,$3,1,'success',false,$4,$5,'manual',$6,now())`, []any{run, project, snapshot, sha, ref, user}},
		{`INSERT INTO job_runs (id,pipeline_id,name,stage,status,manual,optional,allow_failure,needs,tags,version,cancel_requested,created_at)
			VALUES ($1,$2,'build','test','success',false,false,false,'[]'::jsonb,'[]'::jsonb,1,false,now())`, []any{job, run}},
		{`INSERT INTO job_attempts (id,job_id,number,status,fencing_epoch,created_at)
			VALUES ($1,$2,1,'success',1,now())`, []any{attempt, job}},
		{`INSERT INTO log_chunks (attempt_id,sequence,byte_offset,payload,created_at)
			VALUES ($1,1,0,$2,now())`, []any{attempt, []byte("legacy-log")}},
		{`INSERT INTO caches (id,project_id,name,bytes,sha256,created_at)
			VALUES ($1,$2,'legacy-cache',4,'abcd',now())`, []any{cache, project}},
	}
	for i, seed := range seeds {
		if _, err := pool.Exec(ctx, seed.query, seed.args...); err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
	}
	previous := migrationsThrough(t, current, "00032")
	if err := db.Up(ctx, source, previous); err != nil {
		t.Fatal(err)
	}
	rows, err := db.List(ctx, source, previous)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 32 || rows[31].Version != 32 || !rows[31].Applied || !rows[30].Applied || rows[30].Version != 31 {
		t.Fatalf("schema after upgrade: %+v", rows[len(rows)-1])
	}
	var gotSHA, gotRef, gotContext, gotLog, gotCache string
	if err := pool.QueryRow(ctx, `SELECT sha, git_ref, system_context::text FROM pipeline_runs WHERE id=$1`, run).Scan(&gotSHA, &gotRef, &gotContext); err != nil {
		t.Fatal(err)
	}
	if gotSHA != sha || gotRef != ref || gotContext != "{}" {
		t.Fatalf("history sha=%s ref=%s context=%s", gotSHA, gotRef, gotContext)
	}
	if err := pool.QueryRow(ctx, `SELECT convert_from(payload,'UTF8') FROM log_chunks WHERE attempt_id=$1`, attempt).Scan(&gotLog); err != nil || gotLog != "legacy-log" {
		t.Fatalf("log %q: %v", gotLog, err)
	}
	if err := pool.QueryRow(ctx, `SELECT name FROM caches WHERE id=$1`, cache).Scan(&gotCache); err != nil || gotCache != "legacy-cache" {
		t.Fatalf("cache %q: %v", gotCache, err)
	}

	pinned := `{"git":{"sha":"` + sha + `"}}`
	if _, err := pool.Exec(ctx, `UPDATE pipeline_runs SET system_context=$2::jsonb WHERE id=$1`, run, pinned); err != nil {
		t.Fatal(err)
	}
	if err := db.Down(ctx, source, previous); err != nil {
		t.Fatal(err)
	}
	if err := db.Down(ctx, source, previous); err != nil {
		t.Fatal(err)
	}
	if err := db.Down(ctx, source, previous); err == nil || !strings.Contains(err.Error(), "schema 29 cannot represent a pinned CI context") {
		t.Fatalf("downgrade of pinned context: %v", err)
	}
	var stillPinned bool
	if err := pool.QueryRow(ctx, `SELECT system_context = $2::jsonb FROM pipeline_runs WHERE id=$1`, run, pinned).Scan(&stillPinned); err != nil || !stillPinned {
		t.Fatalf("pinned context after refused downgrade: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE pipeline_runs SET system_context='{}'::jsonb WHERE id=$1`, run); err != nil {
		t.Fatal(err)
	}
	if err := db.Down(ctx, source, previous); err != nil {
		t.Fatal(err)
	}
	if err := db.Down(ctx, source, previous); err != nil {
		t.Fatal(err)
	}
	var column string
	err = pool.QueryRow(ctx, `SELECT column_name FROM information_schema.columns WHERE table_name='pipeline_runs' AND column_name='system_context'`).Scan(&column)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("system_context after empty downgrade: %q %v", column, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO audit_events(id,action,target,result,request_id,created_at) VALUES(gen_random_uuid(),'engine.job.play',$1,'ok','legacy',now())`, job.String()); err != nil {
		t.Fatal(err)
	}
	if err := db.Up(ctx, source, current); err != nil {
		t.Fatal(err)
	}
	applied, err := db.List(ctx, source, current)
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != int(db.RequiredSchema) || applied[len(applied)-1].Version != db.RequiredSchema || !applied[len(applied)-1].Applied {
		t.Fatalf("schema after current upgrade: %+v", applied[len(applied)-1])
	}
	var scoped bool
	if err := pool.QueryRow(ctx, `SELECT project_id=$1 AND organization_id=$2 FROM audit_events WHERE request_id='legacy'`, project, org).Scan(&scoped); err != nil || !scoped {
		t.Fatalf("scope backfill: %v %v", scoped, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE pipeline_runs SET system_context=$2::jsonb WHERE id=$1`, run, pinned); err != nil {
		t.Fatal(err)
	}

	key := bytes.Repeat([]byte{7}, 32)
	other := bytes.Repeat([]byte{8}, 32)
	sealed, err := variables.Seal(key, []byte("secret-value"))
	if err != nil {
		t.Fatal(err)
	}
	if plain, err := variables.OpenBox(other, sealed); err == nil {
		t.Fatalf("wrong key returned %q", plain)
	}
	plain, err := variables.OpenBox(key, sealed)
	if err != nil || string(plain) != "secret-value" {
		t.Fatalf("original key: %q %v", plain, err)
	}
	if _, err := variables.OpenBox(nil, sealed); err == nil {
		t.Fatal("missing key returned plaintext")
	}

	dump := t.TempDir() + "/flow.dump"
	out, err := backupCommand(t, t.Context(), "pg_dump", source, "--format=custom", "--no-owner", "--no-acl", "--file", dump).CombinedOutput()
	if err != nil {
		t.Fatalf("pg_dump: %v\n%s", err, out)
	}
	out, err = backupCommand(t, t.Context(), "pg_restore", restored, "--exit-on-error", "--no-owner", "--no-acl", dump).CombinedOutput()
	if err != nil {
		t.Fatalf("pg_restore: %v\n%s", err, out)
	}
	restoredPool, err := db.OpenPool(ctx, restored)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(restoredPool.Close)
	var users int
	if err := restoredPool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&users); err != nil || users != 1 {
		t.Fatalf("restored users %d: %v", users, err)
	}
	if err := restoredPool.QueryRow(ctx, `SELECT sha, git_ref, system_context::text FROM pipeline_runs WHERE id=$1`, run).Scan(&gotSHA, &gotRef, &gotContext); err != nil {
		t.Fatal(err)
	}
	var restoredPinned bool
	if err := restoredPool.QueryRow(ctx, `SELECT system_context = $2::jsonb FROM pipeline_runs WHERE id=$1`, run, pinned).Scan(&restoredPinned); err != nil || !restoredPinned || gotSHA != sha || gotRef != ref {
		t.Fatalf("restored history sha=%s ref=%s pinned=%v err=%v", gotSHA, gotRef, restoredPinned, err)
	}
	if err := restoredPool.QueryRow(ctx, `SELECT convert_from(payload,'UTF8') FROM log_chunks WHERE attempt_id=$1`, attempt).Scan(&gotLog); err != nil || gotLog != "legacy-log" {
		t.Fatalf("restored log %q: %v", gotLog, err)
	}
	if info, err := os.Stat(dump); err != nil || info.Size() == 0 {
		t.Fatalf("dump %v", err)
	}
}

func migrationsThrough(t *testing.T, current fs.FS, maxVersion string) fstest.MapFS {
	t.Helper()
	legacy := fstest.MapFS{}
	entries, err := fs.ReadDir(current, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		version, _, ok := strings.Cut(name, "_")
		if !ok || version > maxVersion || !strings.HasSuffix(name, ".sql") {
			continue
		}
		data, err := fs.ReadFile(current, name)
		if err != nil {
			t.Fatal(err)
		}
		legacy[name] = &fstest.MapFile{Data: data}
	}
	return legacy
}
