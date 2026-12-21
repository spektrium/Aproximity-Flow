//go:build integration

package integration

import (
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/logs"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/server"
)

// TestRunnerSoak runs the real runner binary and Docker against a disposable PostgreSQL database.
// A small run count is useful as a smoke test. Use a much larger run count for an operational soak.
func TestRunnerSoak(t *testing.T) {
	raw := os.Getenv("AFLOW_SOAK_RUNNERS")
	if raw == "" {
		t.Skip("set AFLOW_SOAK_RUNNERS to 1, 3 or 10")
	}
	workers, err := strconv.Atoi(raw)
	if err != nil || (workers != 1 && workers != 3 && workers != 10) {
		t.Fatal("AFLOW_SOAK_RUNNERS must be 1, 3 or 10")
	}
	count := 10
	if raw := os.Getenv("AFLOW_SOAK_RUNS"); raw != "" {
		count, err = strconv.Atoi(raw)
		if err != nil || count < 2 || count > 10000 {
			t.Fatal("AFLOW_SOAK_RUNS must be 2–10000")
		}
	}
	var interval time.Duration
	if raw := os.Getenv("AFLOW_SOAK_INTERVAL"); raw != "" {
		interval, err = time.ParseDuration(raw)
		if err != nil || interval < time.Second {
			t.Fatal("AFLOW_SOAK_INTERVAL must be at least 1s")
		}
	}
	queue, actor, project, _ := engineFixture(t, `version: 1
stages: [build, test]
defaults:
  image: alpine:3.22
jobs:
  prepare:
    stage: build
    steps: [{run: 'echo prepared'}]
  alpha:
    stage: test
    needs: [prepare]
    steps:
      - run: |
          sleep 1
          echo "DELIVERED_$(date +%s)"
          head -c 8192 /dev/zero | tr '\000' x
          echo
  beta:
    stage: test
    matrix: {target: [east, west]}
    needs: [prepare]
    steps: [{run: 'echo "tested $TARGET"'}]
  gate:
    stage: test
    needs: [prepare]
    when: manual
    optional: true
    steps: [{run: 'echo manual gate'}]
`)
	ctx := t.Context()
	dir := t.TempDir()
	buildRunnerAndServer(t, ctx, dir)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	spool := logs.Store{Pool: queue.Pool, Accounts: queue.Accounts}
	httpServer := httptest.NewServer(server.NewHandler(server.Options{Config: config.Config{Environment: config.EnvDevelopment, RunnerAllowHTTP: true}, Logger: log,
		Engine: &engine.Handler{Store: queue, Log: log}, Logs: &logs.Handler{Store: &spool, Log: log}}))
	defer httpServer.Close()
	var pids []string
	var restart func()
	for worker := 0; worker < workers; worker++ {
		name := fmt.Sprintf("soak-%02d", worker+1)
		cfg := provisionTestRunner(t, ctx, queue, actor, project, name, httpServer.URL, dir)
		command := exec.CommandContext(ctx, filepath.Join(dir, "runner"), "run", "--config", cfg)
		path := filepath.Join(dir, name+".log")
		stop := launchTestProcess(t, command, path)
		defer func() { stop() }()
		pids = append(pids, strconv.Itoa(command.Process.Pid))
		if worker == 0 {
			restart = func() {
				stop()
				command = exec.CommandContext(ctx, filepath.Join(dir, "runner"), "run", "--config", cfg)
				stop = launchTestProcess(t, command, path)
				pids[0] = strconv.Itoa(command.Process.Pid)
			}
		}
	}
	batchStart := time.Now()
	runs := make([]uuid.UUID, 0, count)
	var peakSpool int64
	var peakGoroutines, peakDBConnections int
	sample := func() bool {
		peakDBConnections = max(peakDBConnections, int(queue.Pool.Stat().TotalConns()))
		peakGoroutines = max(peakGoroutines, runtime.NumGoroutine())
		var bytes int64
		_ = filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
			if err == nil && !entry.IsDir() && strings.HasSuffix(path, ".log") && strings.HasSuffix(filepath.Dir(path), ".data") {
				if info, err := entry.Info(); err == nil {
					bytes += info.Size()
				}
			}
			return nil
		})
		peakSpool = max(peakSpool, bytes)
		var done int
		if err := queue.Pool.QueryRow(ctx, `SELECT count(*) FROM pipeline_runs WHERE id = ANY($1) AND status = 'succeeded'`, runs).Scan(&done); err != nil {
			t.Fatal(err)
		}
		return done == len(runs)
	}
	for index := 0; index < count; index++ {
		if interval > 0 && index > 0 {
			time.Sleep(time.Until(batchStart.Add(time.Duration(index) * interval)))
			if index%10 == 0 {
				httpServer.CloseClientConnections()
			}
			if index%20 == 0 {
				restart()
			}
		}
		run, _, err := queue.CreateRun(ctx, actor, project, "", "runner-soak", engine.RunMeta{})
		if err != nil {
			t.Fatal(err)
		}
		runs = append(runs, run.ID)
		if interval > 0 {
			awaitRunner(t, ctx, interval, sample)
			t.Logf("runs=%d elapsed=%s peak_spool=%d", len(runs), time.Since(batchStart).Round(time.Millisecond), peakSpool)
		}
	}

	if interval == 0 {
		awaitRunner(t, ctx, time.Duration(count)*12*time.Second+30*time.Second, sample)
	}
	var attempts, unexpected, gatesStarted int
	var p95Claim float64
	if err := queue.Pool.QueryRow(ctx, `SELECT count(a.id), count(a.id) FILTER (WHERE a.number <> 1),
		count(a.id) FILTER (WHERE j.manual), coalesce(percentile_cont(0.95) WITHIN GROUP (ORDER BY extract(epoch FROM a.created_at-j.created_at)), 0)
		FROM job_runs j LEFT JOIN job_attempts a ON a.job_id = j.id WHERE j.pipeline_id = ANY($1)`, runs).
		Scan(&attempts, &unexpected, &gatesStarted, &p95Claim); err != nil {
		t.Fatal(err)
	}
	if attempts != 4*count || unexpected != 0 || gatesStarted != 0 {
		t.Fatalf("attempts=%d unexpected=%d manual_started=%d", attempts, unexpected, gatesStarted)
	}
	var logged, duplicateLines int
	var p95Log float64
	if err := queue.Pool.QueryRow(ctx, `WITH emitted AS (
		SELECT c.attempt_id, extract(epoch FROM c.created_at) - substring(convert_from(c.payload,'UTF8') FROM 'DELIVERED_([0-9]+)')::bigint AS delay
		FROM log_chunks c JOIN job_attempts a ON a.id = c.attempt_id JOIN job_runs j ON j.id = a.job_id
		WHERE j.pipeline_id = ANY($1) AND j.name = 'alpha' AND position('DELIVERED_' IN convert_from(c.payload,'UTF8')) > 0
	) SELECT count(DISTINCT attempt_id), count(*)-count(DISTINCT attempt_id), coalesce(percentile_cont(0.95) WITHIN GROUP(ORDER BY delay), 0) FROM emitted`, runs).
		Scan(&logged, &duplicateLines, &p95Log); err != nil {
		t.Fatal(err)
	}
	if logged != count || duplicateLines != 0 {
		t.Fatalf("logged=%d duplicate_output=%d", logged, duplicateLines)
	}
	t.Logf("workers=%d runs=%d elapsed=%s attempts=%d duplicate_attempts=%d duplicate_markers=%d p95_created_to_claim_s=%.2f p95_log_delay_s=%.2f peak_pool_connections=%d peak_test_server_goroutines=%d peak_local_spool_bytes_sampled=%d",
		workers, count, time.Since(batchStart).Round(time.Millisecond), attempts, unexpected, duplicateLines, p95Claim, p95Log, peakDBConnections, peakGoroutines, peakSpool)
	if sample, err := exec.CommandContext(ctx, "ps", "-o", "pid,rss,%cpu", "-p", strings.Join(pids, ",")).Output(); err == nil {
		t.Logf("runner process sample after batch (RSS KiB, lifetime CPU %%):\n%s", sample)
	}
	awaitAttemptCleanup(t, ctx, queue)
}
