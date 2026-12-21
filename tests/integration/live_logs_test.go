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

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/logs"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/server"
	"aproximity.dev/flow/internal/variables"
)

func TestRunnerV3MasksSplitLiveOutputAndRetainsItOnCancel(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	queue, actor, project, _ := engineFixture(t, `version: 3
jobs:
  verify:
    image: alpine:3.22
    timeout: 55
    secrets: [FLOW_TOKEN]
    before:
      - run: |
          echo LIVE_HOOK_FIRST
          sleep 2
          echo LIVE_HOOK_LAST
    steps:
      - run: |
          test -n "$FLOW_TOKEN"
          first=${FLOW_TOKEN%-suffix-fixture}
          printf '%s' "$first"
          sleep 1
          echo STDERR_DURING_MASK >&2
          sleep 3
          printf '%s\n' "${FLOW_TOKEN#"$first"}"
          echo BEFORE_CANCEL
          sleep 30
          echo MUST_NOT_COMPLETE
`)
	const prefix, suffix = "private-live-prefix", "-suffix-fixture"
	secrets := &variables.Store{Pool: queue.Pool, Accounts: queue.Accounts, Key: []byte(strings.Repeat("x", 32))}
	if _, err := secrets.Create(ctx, actor, project, "FLOW_TOKEN", prefix+suffix, true, "test"); err != nil {
		t.Fatal(err)
	}
	queue.AttemptEnvironment = secrets.ForAttempt
	// Read unmodified persisted chunks so server-side masking cannot hide a
	// runner regression. The protected launch is created by the in-process fixture.
	store := &logs.Store{Pool: queue.Pool, Accounts: queue.Accounts}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	endpoint := httptest.NewServer(server.NewHandler(server.Options{
		Config: config.Config{Environment: config.EnvDevelopment, RunnerAllowHTTP: true}, Logger: log,
		Engine: &engine.Handler{Store: queue, Log: log}, Logs: &logs.Handler{Store: store, Log: log},
	}))
	defer endpoint.Close()
	dir := t.TempDir()
	buildRunnerAndServer(t, ctx, dir)
	cfg := provisionRunner(t, ctx, queue, actor, project, "protected-live", endpoint.URL, dir, true)
	runner := exec.CommandContext(ctx, filepath.Join(dir, "runner"), "run", "--config", cfg)
	defer launchTestProcess(t, runner, filepath.Join(dir, "runner.log"))()
	run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{Protected: true})
	if err != nil {
		t.Fatal(err)
	}

	read := func() (string, string) {
		t.Helper()
		jobs := runJobs(t, queue, actor, run.ID)
		if len(jobs[0].Attempts) == 0 {
			return jobs[0].Status, ""
		}
		page, err := store.Read(ctx, actor, jobs[0].Attempts[0].ID, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		var output strings.Builder
		for i, chunk := range page.Chunks {
			if chunk.Sequence != int64(i+1) {
				t.Fatal("live log sequence is not consecutive")
			}
			output.WriteString(chunk.Text)
		}
		text := output.String()
		if strings.Contains(text, prefix) || strings.Contains(text, suffix) {
			t.Fatal("the runner persisted part of a protected value")
		}
		return jobs[0].Status, text
	}

	awaitRunner(t, ctx, 35*time.Second, func() bool {
		status, output := read()
		return status == "running" && strings.Contains(output, "LIVE_HOOK_FIRST") && !strings.Contains(output, "LIVE_HOOK_LAST")
	})
	awaitRunner(t, ctx, 10*time.Second, func() bool {
		status, output := read()
		return status == "running" && strings.Contains(output, "STDERR_DURING_MASK") && !strings.Contains(output, "BEFORE_CANCEL")
	})
	awaitRunner(t, ctx, 10*time.Second, func() bool {
		status, output := read()
		return status == "running" && strings.Contains(output, "***") && strings.Contains(output, "BEFORE_CANCEL")
	})
	if err := queue.Cancel(ctx, actor, run.ID, "test"); err != nil {
		t.Fatal(err)
	}
	awaitRunner(t, ctx, 25*time.Second, func() bool {
		status, output := read()
		return status == "unknown" && strings.Count(output, "BEFORE_CANCEL") == 1 &&
			strings.Contains(output, "the job was interrupted") && !strings.Contains(output, "MUST_NOT_COMPLETE")
	})
	awaitAttemptCleanup(t, ctx, queue)
}
