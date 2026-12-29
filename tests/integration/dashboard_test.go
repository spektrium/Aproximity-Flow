//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
)

func TestDashboardStreams(t *testing.T) {
	q, user, project, _ := engineFixture(t, "version: 1\nstages: [build]\njobs:\n  build:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n")
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := q.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	midnight := time.Now().UTC().Truncate(24 * time.Hour)
	seed := func(status, ref string, days int) engine.Run {
		t.Helper()
		r, _, err := q.CreateRun(ctx, user, project, "", "test", engine.RunMeta{})
		if err != nil {
			t.Fatal(err)
		}
		exec("update pipeline_runs set status=$2,git_ref=$3,created_at=$4,finished_at=case when $2 in ('blocked','queued') then null else $4::timestamptz+interval '1 minute' end where id=$1", r.ID, status, ref, midnight.AddDate(0, 0, -days))
		exec("update job_runs set status=$2 where pipeline_id=$1", r.ID, status)
		return r
	}
	check := func(ids ...uuid.UUID) {
		t.Helper()
		rows, more, total, err := q.Attention(ctx, user, engine.AttentionFilter{})
		if err != nil || more || total != len(ids) || len(rows) != len(ids) {
			t.Fatalf("want %v got %v total %d more %v err %v", ids, rows, total, more, err)
		}
		for i, id := range ids {
			if rows[i].RunID != id {
				t.Fatalf("want %v got %v", ids, rows)
			}
		}
	}
	check()
	first := seed("failed", "main", 31)
	seed("succeeded", "other", 8)
	seed("canceled", "main", 8)
	seed("queued", "main", 8)
	check(first.ID)
	second := seed("failed", "main", 8)
	check(second.ID)
	unknown := seed("unknown", "main", 7)
	seed("succeeded", "main", 6)
	check(unknown.ID)
	if rows, _, err := q.HistoryAccessible(ctx, user, engine.HistoryFilter{Status: "failed"}); err != nil || len(rows) != 2 || rows[0].ID != second.ID || rows[1].ID != first.ID {
		t.Fatal(rows, err)
	}
	for i := 0; i < 28; i++ {
		seed("failed", uuid.NewString(), 0)
	}
	for _, tc := range []struct {
		page, n int
		more    bool
	}{{1, 25, true}, {2, 3, false}, {3, 0, false}} {
		rows, more, total, err := q.Attention(ctx, user, engine.AttentionFilter{Project: project.String(), Page: tc.page, Reason: "failed", Mine: true})
		if err != nil || total != 28 || len(rows) != tc.n || more != tc.more {
			t.Fatal(tc, total, more, len(rows), err)
		}
	}
	if n, err := q.ActiveAccessible(ctx, user); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	for _, tc := range []struct{ days, n, success, fail int }{{7, 2, 1, 28}, {30, 4, 2, 29}} {
		days, err := q.ActivityAccessible(ctx, user, midnight.AddDate(0, 0, 1-tc.days))
		var ok, failed int
		for _, d := range days {
			ok += d.Succeeded
			failed += d.Failed
		}
		if err != nil || len(days) != tc.n || ok != tc.success || failed != tc.fail {
			t.Fatal(tc, days, err)
		}
	}
	// No organization role survives account disablement.
	exec("update users set status='disabled' where id=$1", user)
	check()
	if rows, _, err := q.HistoryAccessible(ctx, user, engine.HistoryFilter{}); err != nil || len(rows) > 0 {
		t.Fatal(len(rows), err)
	}
}

func TestDashboardIdentityAndRetry(t *testing.T) {
	q, user, project, _ := engineFixture(t, "version: 1\nstages: [build]\njobs:\n  build:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n")
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := q.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	run := func(status string) engine.Run {
		r, _, err := q.CreateRun(ctx, user, project, "", "test", engine.RunMeta{})
		if err != nil {
			t.Fatal(err)
		}
		exec("update pipeline_runs set status=$2,finished_at=now() where id=$1", r.ID, status)
		exec("update job_runs set status=$2,finished_at=now() where pipeline_id=$1", r.ID, status)
		return r
	}
	failure := run("failed")
	check := func(n int) {
		t.Helper()
		rows, _, total, err := q.Attention(ctx, user, engine.AttentionFilter{Reason: "failed"})
		if err != nil || total != n || (n > 0 && rows[0].RunID != failure.ID) {
			t.Fatalf("rows=%v total=%d err=%v", rows, total, err)
		}
	}
	job := failure.Jobs[0].ID
	exec("insert into job_attempts(id,job_id,number,status,result,fencing_epoch,created_at,finished_at) values(gen_random_uuid(),$1,1,'failed','failed',1,now(),now())", job)
	if err := q.RetryJob(ctx, user, job, "test", false); err != nil {
		t.Fatal(err)
	}
	check(1)
	exec("update pipeline_runs set status='succeeded',finished_at=now() where id=$1", failure.ID)
	exec("update job_runs set status='succeeded',finished_at=now() where id=$1", job)
	check(0)
	failure = run("failed")
	next := run("succeeded")
	exec("update pipeline_runs set repository='git' where id in ($1,$2)", failure.ID, next.ID)
	check(1)
	def := uuid.New()
	for _, id := range []uuid.UUID{def, uuid.New()} {
		exec("insert into pipeline_definitions(id,project_id,path,name,source_kind,created_at,updated_at) values($1,$2,$3,'same','git',now(),now())", id, project, id.String())
		exec("update pipeline_runs set definition_id=$2,system_context='{\"git_source\":\"generation-one\"}' where id=$1", next.ID, id)
	}
	exec("update pipeline_runs set definition_id=$2,system_context='{\"git_source\":\"generation-one\"}' where id=$1", failure.ID, def)
	check(1)
	exec("update pipeline_runs set definition_id=$2,system_context='{\"git_source\":\"generation-two\"}' where id=$1", next.ID, def)
	check(1)
	exec("update pipeline_runs set system_context='{\"git_source\":\"generation-one\"}' where id=$1", next.ID)
	check(0)
	exec("insert into job_gates(job_id,environment_name,updated_at) values($1,'staging',now())", next.Jobs[0].ID)
	check(1)
	exec("insert into job_runs(id,pipeline_id,name,stage,status,manual,optional,allow_failure,needs,tags,version,cancel_requested,created_at) select gen_random_uuid(),pipeline_id,'build[2]',stage,status,manual,optional,allow_failure,needs,tags,version,cancel_requested,created_at from job_runs where id=$1", failure.Jobs[0].ID)
	check(2)
}

func TestDashboardVisibility(t *testing.T) {
	q, owner, project, _ := engineFixture(t, "version: 1\nstages: [build]\njobs:\n  build:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n")
	ctx := context.Background()
	r, _, err := q.CreateRun(ctx, owner, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := q.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("update pipeline_runs set status='blocked' where id=$1", r.ID)
	exec("update job_runs set status='manual' where pipeline_id=$1", r.ID)
	viewer, _, err := q.Accounts.CreateUser(ctx, owner, "viewer", "viewer@example.test", "Viewer", "admin", "test")
	if err != nil {
		t.Fatal(err)
	}
	check := func(actor uuid.UUID, n int) {
		t.Helper()
		_, err := q.GetRun(ctx, actor, r.ID)
		if (err == nil) != (n == 1) {
			t.Fatal("run access", err)
		}
		rows, _, err := q.HistoryAccessible(ctx, actor, engine.HistoryFilter{})
		if err != nil || len(rows) != n {
			t.Fatal("history", rows, err)
		}
		if active, err := q.ActiveAccessible(ctx, actor); err != nil || active != n {
			t.Fatal("active", active, err)
		}
		if activity, err := q.ActivityAccessible(ctx, actor, time.Unix(0, 0)); err != nil || len(activity) != n {
			t.Fatal("days", activity, err)
		}
		items, _, total, err := q.Attention(ctx, actor, engine.AttentionFilter{})
		if err != nil || total != n || len(items) != n || n == 1 && (items[0].Reason != "manual" || items[0].CanAct) {
			t.Fatal("all", items, total, err)
		}
		if _, _, n, err := q.Attention(ctx, actor, engine.AttentionFilter{Mine: true}); err != nil || n != 0 {
			t.Fatal("mine", n, err)
		}
	}
	check(viewer.ID, 0)
	exec("insert into project_memberships(project_id,user_id,role,created_at) values ($1,$2,'read',now())", project, viewer.ID)
	check(viewer.ID, 1)
	exec("delete from project_memberships where project_id=$1 and user_id=$2", project, viewer.ID)
	check(viewer.ID, 0)
	exec("update pipeline_runs set status='canceled',finished_at=now() where id=$1", r.ID)
	if _, _, n, err := q.Attention(ctx, owner, engine.AttentionFilter{}); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	exec("update users set status='disabled' where id=$1", owner)
	check(owner, 0)
}
