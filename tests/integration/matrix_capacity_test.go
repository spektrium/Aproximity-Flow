//go:build integration && capacity

package integration

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/logs"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/server"
)

// TestMatrixAtCapacity requires 128 separate Docker workspaces. Run explicitly
// with go test -tags=integration,capacity -run TestMatrixAtCapacity -timeout 25m -v ./tests/integration.
func TestMatrixAtCapacity(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Minute)
	defer cancel()
	values := make([]string, compiler.MaxMatrix)
	for i := range values {
		values[i] = fmt.Sprintf("target-%03d", i)
	}
	queue, actor, project, _ := engineFixture(t, `version: 1
stages: [test]
jobs:
  verify:
    image: alpine:3.22
    stage: test
    matrix:
      target: [`+strings.Join(values, ", ")+`]
    steps: [{run: 'echo "CAPACITY/$TARGET"'}]
`)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	spool := &logs.Store{Pool: queue.Pool, Accounts: queue.Accounts}
	endpoint := httptest.NewServer(server.NewHandler(server.Options{Config: config.Config{Environment: config.EnvDevelopment, RunnerAllowHTTP: true}, Logger: log,
		Engine: &engine.Handler{Store: queue, Log: log}, Logs: &logs.Handler{Store: spool, Log: log}}))
	defer endpoint.Close()
	dir := t.TempDir()
	buildRunnerAndServer(t, ctx, dir)
	for _, name := range []string{"north", "east", "south", "west"} {
		cfg := provisionTestRunner(t, ctx, queue, actor, project, name, endpoint.URL, dir)
		cmd := exec.CommandContext(ctx, filepath.Join(dir, "runner"), "run", "--config", cfg)
		defer launchTestProcess(t, cmd, filepath.Join(dir, name+".log"))()
	}
	began := time.Now()
	run, _, err := queue.CreateRun(ctx, actor, project, "", "capacity", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("jobs=%d create=%s", len(run.Jobs), time.Since(began))
	next, peak := 16, int32(0)
	for {
		var finished, failed int
		err := queue.Pool.QueryRow(ctx, `SELECT count(*) FILTER(WHERE status='succeeded'),
 count(*) FILTER(WHERE status IN ('failed','canceled','unknown','skipped')) FROM job_runs WHERE pipeline_id=$1`, run.ID).Scan(&finished, &failed)
		if err != nil || failed != 0 {
			t.Fatalf("capacity: failed=%d err=%v", failed, err)
		}
		peak = max(peak, queue.Pool.Stat().TotalConns())
		if finished >= next {
			t.Logf("finished=%d elapsed=%s", finished, time.Since(began))
			next += 16
		}
		if finished == len(values) {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(time.Second):
		}
	}
	before := time.Now()
	loaded, err := queue.GetRun(ctx, actor, run.ID)
	if err != nil || loaded.Status != "succeeded" || len(loaded.Jobs) != len(values) {
		t.Fatalf("final status=%s jobs=%d err=%v", loaded.Status, len(loaded.Jobs), err)
	}
	t.Logf("elapsed=%s get=%s peak_connections=%d", time.Since(began), time.Since(before), peak)
	for i, job := range loaded.Jobs {
		if job.Name != "verify-"+values[i] || len(job.Attempts) != 1 {
			t.Fatalf("wrong job or duplicate at %d", i)
		}
		page, err := spool.Read(ctx, actor, job.Attempts[0].ID, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		for _, chunk := range page.Chunks {
			out.WriteString(chunk.Text)
		}
		if strings.TrimSpace(out.String()) != "CAPACITY/"+values[i] {
			t.Fatalf("output mismatch on %s", job.Name)
		}
	}
	awaitAttemptCleanup(t, ctx, queue)
}
