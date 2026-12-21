//go:build integration

package integration

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/artifacts"
	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/executor"
	"aproximity.dev/flow/internal/logs"
	"aproximity.dev/flow/internal/modules"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/server"
)

func TestRunnerV3PublishesOutputsLogsAndArtifacts(t *testing.T) {
	ctx, stop := context.WithTimeout(t.Context(), 2*time.Minute)
	defer stop()
	queue, actor, project, _ := engineFixture(t, `version: 3
jobs:
  build:
    image: alpine:3.22
    timeout: 60
    artifacts:
      paths: [report.txt]
    steps:
      - uses: fs.mkdir@1
        with:
          path: out
      - id: prepared
        workdir: out
        run: printf 'digest=checked\n' > "$AFLOW_OUTPUT"
        outputs:
          digest:
            type: string
      - env:
          DIGEST: ${{ steps.prepared.outputs.digest }}
        run: |
          test "$DIGEST" = checked
          printf '%s\n' "$DIGEST" > report.txt
          echo OUTPUT_WAS_CHECKED
`)
	root, err := artifacts.OpenDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	blobs := &artifacts.Store{Pool: queue.Pool, Accounts: queue.Accounts, Root: root, Keep: time.Hour}
	spool := &logs.Store{Pool: queue.Pool, Accounts: queue.Accounts}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	endpoint := httptest.NewServer(server.NewHandler(server.Options{
		Config: config.Config{Environment: config.EnvDevelopment, RunnerAllowHTTP: true}, Logger: log,
		Engine: &engine.Handler{Store: queue, Log: log}, Logs: &logs.Handler{Store: spool, Log: log},
		Artifacts: &artifacts.Handler{Store: blobs, Log: log},
	}))
	defer endpoint.Close()
	dir := t.TempDir()
	buildRunnerAndServer(t, ctx, dir)
	cfg := provisionTestRunner(t, ctx, queue, actor, project, "v3-runner", endpoint.URL, dir)
	runner := exec.CommandContext(ctx, filepath.Join(dir, "runner"), "run", "--config", cfg)
	defer launchTestProcess(t, runner, filepath.Join(dir, "runner.log"))()
	run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	awaitRunner(t, ctx, 50*time.Second, func() bool {
		loaded, err := queue.GetRun(ctx, actor, run.ID)
		if err != nil {
			return false
		}
		switch loaded.Status {
		case "succeeded":
			return true
		case "failed", "unknown", "canceled":
			t.Fatalf("pipeline ended as %s", loaded.Status)
		}
		return false
	})
	jobs := runJobs(t, queue, actor, run.ID)
	if len(jobs) != 1 || len(jobs[0].Attempts) != 1 {
		t.Fatalf("expected one attempt, got %+v", jobs)
	}
	page, err := spool.Read(ctx, actor, jobs[0].Attempts[0].ID, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	for _, chunk := range page.Chunks {
		output.WriteString(chunk.Text)
	}
	if !strings.Contains(output.String(), "OUTPUT_WAS_CHECKED") {
		t.Fatalf("step stdout missing from attempt log: %s", output.String())
	}
	files, err := blobs.List(ctx, actor, project)
	if err != nil || len(files) != 1 || files[0].Path != "report.txt" {
		t.Fatalf("artifact list %+v: %v", files, err)
	}

	blocking := `version: 3
defaults:
  image: alpine:3.22
jobs:
  deploy:
    before:
      - run: |
          (exit 23)
          echo MASKED_EXIT
    steps:
      - run: echo DEPLOY_SHOULD_NOT_RUN
    finally:
      - run: echo CLEANED; exit 41
  verify:
    needs: [deploy]
    steps:
      - run: echo VERIFY_SHOULD_NOT_RUN
`
	snapshots := &compiler.Store{Pool: queue.Pool, Accounts: queue.Accounts}
	if _, err := snapshots.Save(ctx, actor, project, blocking, "test"); err != nil {
		t.Fatal(err)
	}
	failed, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	awaitRunner(t, ctx, 35*time.Second, func() bool {
		result, err := queue.GetRun(ctx, actor, failed.ID)
		return err == nil && result.Status == "failed"
	})
	jobs = runJobs(t, queue, actor, failed.ID)
	if statusOf(jobs, "deploy") != "failed" || statusOf(jobs, "verify") != "skipped" || len(jobs[1].Attempts) != 0 {
		t.Fatalf("required failure did not block downstream: %+v", jobs)
	}
	page, err = spool.Read(ctx, actor, jobs[0].Attempts[0].ID, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	output.Reset()
	for _, chunk := range page.Chunks {
		output.WriteString(chunk.Text)
	}
	if !strings.Contains(output.String(), "CLEANED") || !strings.Contains(output.String(), "the command failed (exit 23)") ||
		strings.Contains(output.String(), "MASKED_EXIT") || strings.Contains(output.String(), "DEPLOY_SHOULD_NOT_RUN") {
		t.Fatalf("unexpected failure log: %s", output.String())
	}
	awaitAttemptCleanup(t, ctx, queue)
}

func TestDockerWorkspaceForImageUser(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	image := "aflow-test-user:" + uuid.NewString()
	build := exec.CommandContext(ctx, "docker", "build", "-t", image, "-")
	build.Stdin = strings.NewReader("FROM alpine:3.22\nUSER 65534:65534\n")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build non-root image: %v\n%s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", image).Run() })
	owner := executor.Ownership{Instance: uuid.New(), Runner: uuid.New(), Attempt: uuid.New(), Lease: uuid.New()}
	docker := executor.Docker{}
	t.Cleanup(func() {
		_, _ = docker.Stop(context.Background(), owner)
		if err := docker.CleanupOwned(context.Background(), owner); err != nil {
			t.Error(err)
		}
	})
	if _, err := docker.Launch(ctx, owner, executor.Spec{
		AttemptID: owner.Attempt.String(), Image: image, Hold: true,
	}); err != nil {
		t.Fatal(err)
	}
	container := &executor.JobContainer{Docker: docker, Owner: owner}
	inventory, _ := modules.Find("ansible.inventory")
	_, err := modules.Execute(ctx, modules.Call{
		Context: container, Module: inventory, Inputs: map[string]any{"inventory": "hosts.ini"},
	})
	if err == nil || !strings.Contains(err.Error(), "required executable 'ansible-inventory' was not found") {
		t.Fatalf("missing Ansible CLI: %v", err)
	}
	steps := []compiler.Step{
		{ExecutionID: "write", Run: `test "$(id -u):$(id -g)" = 65534:65534; test "$(stat -c %a /workspace)" = 755; mkdir probe; printf ok > probe/result; ln -s /etc escape`},
		{ExecutionID: "read", Run: `test "$(cat probe/result)" = ok`},
	}
	var output bytes.Buffer
	report := executor.RunPlan(ctx, container, executor.Plan{Steps: steps, Log: &output})
	if report.Status != "succeeded" {
		t.Fatalf("non-root job failed: %+v\n%s", report, output.String())
	}
	if _, err := docker.ReadFile(ctx, owner, "escape/passwd"); err == nil {
		t.Fatal("helper read a file through an intermediate symlink")
	}
	if err := docker.WriteFile(ctx, owner, "escape/owned", []byte("no\n")); err == nil {
		t.Fatal("helper wrote a file through an intermediate symlink")
	}
	if err := docker.WriteFile(ctx, owner, "probe/note", []byte("kept\n")); err != nil {
		t.Fatal(err)
	}
	body, err := docker.ReadFile(ctx, owner, "probe/note")
	if err != nil || string(body) != "kept\n" {
		t.Fatalf("regular workspace file: %q %v", body, err)
	}
}
