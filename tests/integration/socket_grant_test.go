//go:build integration

package integration

import (
	"context"
	"testing"

	"aproximity.dev/flow/internal/engine"
)

func TestDockerSocketIsNotGrantedFromTheYAMLTag(t *testing.T) {
	queue, actor, project, _ := engineFixture(t, `version: 2
on:
  manual: true
jobs:
  image:
    image: alpine:3.22
    runner:
      tags: [linux, docker-socket]
    run: echo image
`)
	ctx := context.Background()
	var org string
	if err := queue.Pool.QueryRow(ctx, `SELECT organization_id::text FROM projects WHERE id = $1`, project).Scan(&org); err != nil {
		t.Fatal(err)
	}
	run, _, err := queue.CreateRun(ctx, actor, project, "plain", "test", engine.RunMeta{Trigger: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	_, plain := mustRunner(t, queue, actor, org, []string{"linux", "docker-socket"}, false)
	plainCredential, _, err := queue.Enroll(ctx, plain, "dev", engine.ProtocolVersion)
	if err != nil {
		t.Fatal(err)
	}
	if grant, err := queue.Acquire(ctx, plainCredential); err != nil || grant != nil {
		t.Fatalf("untrusted runner acquired a socket job %+v %v", grant, err)
	}
	_, protectedOnly := mustRunner(t, queue, actor, org, []string{"linux"}, true)
	protectedCredential, _, err := queue.Enroll(ctx, protectedOnly, "dev", engine.ProtocolVersion)
	if err != nil {
		t.Fatal(err)
	}
	if grant, err := queue.Acquire(ctx, protectedCredential); err != nil || grant != nil {
		t.Fatalf("protected runner without the capability acquired %+v %v", grant, err)
	}
	if statusOf(runJobs(t, queue, actor, run.ID), "image") != "queued" {
		t.Fatalf("status %s", statusOf(runJobs(t, queue, actor, run.ID), "image"))
	}

	protectedRun, _, err := queue.CreateRun(ctx, actor, project, "protected", "test", engine.RunMeta{Trigger: "manual", Protected: true, Ref: "refs/heads/main"})
	if err != nil {
		t.Fatal(err)
	}
	if grant, err := queue.Acquire(ctx, plainCredential); err != nil || grant != nil {
		t.Fatalf("plain runner took a protected socket job %+v %v", grant, err)
	}
	if grant, err := queue.Acquire(ctx, protectedCredential); err != nil || grant != nil {
		t.Fatalf("protected runner without trusted-docker took the job %+v %v", grant, err)
	}
	_, trusted := mustRunner(t, queue, actor, org, []string{"linux", "trusted-docker"}, true)
	trustedCredential, _, err := queue.Enroll(ctx, trusted, "dev", engine.ProtocolVersion)
	if err != nil {
		t.Fatal(err)
	}
	grant, err := queue.Acquire(ctx, trustedCredential)
	if err != nil || grant == nil || !grant.UseDocker || grant.PipelineID != protectedRun.ID {
		t.Fatalf("trusted grant %+v %v", grant, err)
	}
	if err := queue.Finish(ctx, trustedCredential, grant.AttemptID, grant.FencingEpoch, "canceled"); err != nil {
		t.Fatal(err)
	}

	pull, _, err := queue.CreateRun(ctx, actor, project, "pull", "test", engine.RunMeta{Trigger: "pull_request", Protected: true, Ref: "refs/pull/9/head"})
	if err != nil {
		t.Fatal(err)
	}
	if grant, err := queue.Acquire(ctx, trustedCredential); err != nil || grant != nil {
		t.Fatalf("trusted runner took a pull request %+v %v", grant, err)
	}
	if statusOf(runJobs(t, queue, actor, pull.ID), "image") != "queued" {
		t.Fatalf("pull status %s", statusOf(runJobs(t, queue, actor, pull.ID), "image"))
	}
}

func TestPullRequestCannotLeaseOrdinaryJob(t *testing.T) {
	ctx := t.Context()
	queue, actor, project, runners := engineFixture(t, "version: 2\njobs:\n  verify:\n    image: alpine:3.22\n    run: echo verify\n")
	for _, ref := range []string{"refs/heads/topic", "refs/pull/9/head"} {
		if _, _, err := queue.CreateRun(ctx, actor, project, ref, "test", engine.RunMeta{Trigger: "pull_request", Ref: ref}); err != nil {
			t.Fatal(err)
		}
	}
	for _, token := range runners {
		if grant, err := queue.Acquire(ctx, token); err != nil || grant != nil {
			t.Fatalf("unverified PR capability: granted=%v error=%v", grant != nil, err)
		}
	}
}
