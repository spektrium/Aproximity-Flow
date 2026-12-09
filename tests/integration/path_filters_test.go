//go:build integration

package integration

import (
	"encoding/json"
	"testing"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/deploy"
	"aproximity.dev/flow/internal/engine"
)

func TestPathFiltersWithOptionalNeedsManualAndRerun(t *testing.T) {
	const document = `version: 3
on:
  push: {branches: [main]}
jobs:
  backend:
    image: alpine:3.22
    changes: {include: ["backend/**"]}
    steps: [{run: echo backend}]
  report:
    image: alpine:3.22
    needs: [{job: backend, optional: true}]
    steps: [{run: echo report}]
  required:
    image: alpine:3.22
    needs: [backend]
    steps: [{run: echo required}]
  ship:
    image: alpine:3.22
    environment: staging
    changes: {include: ["infrastructure/**"]}
    steps: [{run: echo ship}]
`
	ctx := t.Context()
	queue, actor, project, _ := engineFixture(t, document)
	queue.Deploy = &deploy.Service{Pool: queue.Pool, Accounts: queue.Accounts}
	if _, err := queue.Deploy.CreateEnvironment(ctx, actor, project, deploy.Environment{
		Name: "staging", Kind: "testing", ApprovalPolicy: json.RawMessage(`{"required_count":1}`),
	}, "test"); err != nil {
		t.Fatal(err)
	}
	const before = "1111111111111111111111111111111111111111"
	const after = "2222222222222222222222222222222222222222"
	create := func(trigger string, diff compiler.Diff) engine.Run {
		t.Helper()
		raw, err := json.Marshal(diff)
		if err != nil {
			t.Fatal(err)
		}
		run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{
			Trigger: trigger, SHA: after, Ref: "refs/heads/main", Diff: raw,
		})
		if err != nil {
			t.Fatal(err)
		}
		return run
	}
	expect := func(run engine.Run, name, status, reason string) engine.Job {
		t.Helper()
		for _, job := range run.Jobs {
			if job.Name == name {
				if job.Status != status || job.PathReason != reason {
					t.Fatalf("%s = %s (%s), want %s (%s)", name, job.Status, job.PathReason, status, reason)
				}
				return job
			}
		}
		t.Fatalf("missing job %s", name)
		return engine.Job{}
	}
	known := create("webhook", compiler.Diff{Base: before, Head: after, Known: true, Files: []string{"docs/README.md"}})
	expect(known, "backend", "skipped", "changes")
	expect(known, "required", "skipped", "")
	expect(known, "ship", "skipped", "changes")
	if report := expect(known, "report", "queued", ""); len(report.Needs) != 0 {
		t.Fatalf("optional edge remained: %v", report.Needs)
	}
	if err := queue.Cancel(ctx, actor, known.ID, "test"); err != nil {
		t.Fatal(err)
	}
	repeated, _, err := queue.Rerun(ctx, actor, known.ID, "", "test")
	if err != nil {
		t.Fatal(err)
	}
	expect(repeated, "backend", "skipped", "changes")
	expect(repeated, "report", "queued", "")
	expect(repeated, "ship", "skipped", "changes")

	unknown := create("webhook", compiler.Diff{Base: before, Head: after, Truncated: true})
	expect(unknown, "backend", "queued", "")
	blocked := expect(unknown, "ship", "failed", "path_filter_unavailable")
	if unknown.PathWarning != "path_filter_unresolved" {
		t.Fatalf("missing path warning: %q", unknown.PathWarning)
	}
	if err := queue.Retry(ctx, actor, blocked.ID, "test"); err != nil {
		t.Fatal(err)
	}
	retried, err := queue.GetRun(ctx, actor, unknown.ID)
	if err != nil {
		t.Fatal(err)
	}
	expect(retried, "ship", "failed", "path_filter_unavailable")

	manual := create("manual", compiler.Diff{})
	expect(manual, "backend", "queued", "")
	expect(manual, "ship", "awaiting_approval", "")
	if manual.PathWarning != "" {
		t.Fatalf("manual run has path warning %q", manual.PathWarning)
	}
}
