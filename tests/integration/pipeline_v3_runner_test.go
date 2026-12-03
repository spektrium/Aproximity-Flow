//go:build integration

package integration

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"aproximity.dev/flow/internal/artifacts"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/logs"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/server"
)

func TestRunnerV3PublishesOutputsLogsAndArtifacts(t *testing.T) {
	ctx, stop := context.WithTimeout(t.Context(), 80*time.Second)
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
}
