//go:build integration

package integration

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/artifacts"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/logs"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/server"
	"aproximity.dev/flow/internal/variables"
)

func TestRunnerProcessRecoversDockerWithoutRepeatingCommand(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()
	queue, actor, project, _ := engineFixture(t, `version: 1
stages: [build]
jobs:
  deployment:
    matrix: {stand: [east, west]}
    stage: build
    image: alpine:3.22
    timeout: 90
    artifacts:
      paths: [effects.txt, report.txt]
    steps:
      - run: |
          echo performed >> effects.txt
          printf 'before restart [%s]\n' "$RECOVERY_TOKEN" >&2
          echo SIDE_EFFECT_$(wc -l < effects.txt)
          if [ "$STAND" = east ]; then sleep 12; fi
          printf 'after restart [%s]\n' "$RECOVERY_TOKEN" >&2
          echo RECOVERED_$(wc -l < effects.txt)
          echo completed > report.txt
`)
	var shift atomic.Int64
	queue.Now = func() time.Time { return time.Now().Add(time.Duration(shift.Load())) }
	const recoverySecret = "synthetic-credential-for-runner-replay"
	projectVariables := &variables.Store{Pool: queue.Pool, Accounts: queue.Accounts, Now: queue.Now, Key: bytes.Repeat([]byte{7}, 32)}
	if _, err := projectVariables.Create(ctx, actor, project, "RECOVERY_TOKEN", recoverySecret, true, "test"); err != nil {
		t.Fatal(err)
	}
	queue.AttemptEnvironment = projectVariables.ForAttempt
	spool := &logs.Store{Pool: queue.Pool, Accounts: queue.Accounts, Now: queue.Now}
	root, err := artifacts.OpenDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	blobs := &artifacts.Store{Pool: queue.Pool, Accounts: queue.Accounts, Root: root, Keep: time.Hour, Now: queue.Now}
	var organization uuid.UUID
	if err := queue.Pool.QueryRow(ctx, `SELECT organization_id FROM projects WHERE id = $1`, project).Scan(&organization); err != nil {
		t.Fatal(err)
	}
	runner, enrollment, _, err := queue.CreateEnrollment(ctx, actor, organization, "persistent", nil, 1, true, "test")
	if err != nil {
		t.Fatal(err)
	}
	run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{Protected: true})
	if err != nil {
		t.Fatal(err)
	}

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	newHandler := func(store *engine.Store) http.Handler {
		return server.NewHandler(server.Options{Config: config.Config{Environment: config.EnvDevelopment, RunnerAllowHTTP: true}, Logger: log,
			Engine: &engine.Handler{Store: store, Log: log}, Logs: &logs.Handler{Store: spool, Log: log},
			Artifacts: &artifacts.Handler{Store: blobs, Log: log}})
	}
	type backend struct{ handler http.Handler }
	var current atomic.Pointer[backend]
	current.Store(&backend{newHandler(queue)})
	var droppedEnrollment, droppedStart, droppedFinish, droppedLog atomic.Bool
	var rejectRenewals atomic.Int32
	var rejectedArtifacts atomic.Int32
	var acceptRemainingArtifacts atomic.Bool
	var rejectArtifactLimit atomic.Bool
	httpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var drop *atomic.Bool
		switch r.URL.Path {
		case "/runner/v1/enroll":
			drop = &droppedEnrollment
		case "/runner/v1/start":
			drop = &droppedStart
		case "/runner/v1/logs":
			drop = &droppedLog
		case "/runner/v1/finish":
			drop = &droppedFinish
		case "/runner/v1/renew":
			if rejectRenewals.Load() > 0 {
				rejectRenewals.Add(-1)
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
		case "/runner/v1/artifacts":
			if rejectArtifactLimit.Load() {
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				return
			}
			if r.Header.Get("X-Artifact-Path") == "report.txt" && !acceptRemainingArtifacts.Load() {
				rejectedArtifacts.Add(1)
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
		}
		handler := current.Load().handler
		if drop == nil || drop.Load() {
			handler.ServeHTTP(w, r)
			return
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, r)
		if response.Code >= 200 && response.Code < 300 && drop.CompareAndSwap(false, true) {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				_ = conn.Close()
				return
			}
		}
		for key, values := range response.Header() {
			w.Header()[key] = values
		}
		w.WriteHeader(response.Code)
		_, _ = w.Write(response.Body.Bytes())
	}))
	defer httpServer.Close()
	dir := t.TempDir()
	bin, cfg := filepath.Join(dir, "runner"), filepath.Join(dir, "runner.json")
	build := exec.CommandContext(ctx, "go", "build", "-o", bin, "./cmd/runner")
	build.Dir = "../.."
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build runner: %v\n%s", err, output)
	}
	register := func() ([]byte, error) {
		cmd := exec.CommandContext(ctx, bin, "enroll", "--server", httpServer.URL, "--allow-insecure-http", "--token-stdin", "--config", cfg)
		cmd.Stdin = strings.NewReader(enrollment + "\n")
		return cmd.CombinedOutput()
	}
	if output, err := register(); err == nil || !droppedEnrollment.Load() {
		t.Fatalf("lost enrollment: %v %s", err, output)
	}
	if output, err := register(); err != nil {
		t.Fatalf("registration replay: %v %s", err, output)
	}
	var credentials int
	if err := queue.Pool.QueryRow(ctx, `SELECT count(*) FROM runner_credentials WHERE runner_id = $1`, runner.ID).Scan(&credentials); err != nil || credentials != 1 {
		t.Fatalf("credential count: %d %v", credentials, err)
	}
	process := func() (*exec.Cmd, *bytes.Buffer, func()) {
		cmd := exec.CommandContext(ctx, bin, "run", "--config", cfg)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		stop := func() { _ = cmd.Process.Kill(); <-done }
		return cmd, &stderr, stop
	}
	_, firstTrace, stopFirst := process()
	firstStopped := false
	defer func() {
		if !firstStopped {
			stopFirst()
		}
		if t.Failed() {
			t.Log(firstTrace.String())
		}
	}()
	var attempt uuid.UUID
	var containerID string
	lookup := func() string {
		jobs := runJobs(t, queue, actor, run.ID)
		if len(jobs[0].Attempts) == 0 {
			return ""
		}
		attempt = jobs[0].Attempts[0].ID
		page, err := spool.Read(ctx, actor, attempt, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		var text strings.Builder
		for _, chunk := range page.Chunks {
			text.WriteString(chunk.Text)
		}
		return text.String()
	}
	began := time.Now()
	awaitRunner(t, ctx, 35*time.Second, func() bool { return strings.Contains(lookup(), "SIDE_EFFECT_1") })
	containerID = ownedContainerID(t, ctx, attempt)
	if containerID == "" {
		t.Fatal("the first runner did not leave a Docker container")
	}
	defer exec.Command("docker", "container", "rm", "-f", containerID).Run()
	defer exec.Command("docker", "volume", "rm", "aflow-"+attempt.String()).Run()
	// The daemon retains only the last 256 events across all workloads.
	// Capture the original start before the second matrix workspace and
	// concurrent jobs can evict it. Check the entire recovery interval too.
	startsBetween := func(from, until time.Time) string {
		t.Helper()
		events := exec.CommandContext(ctx, "docker", "events", "--since", from.Format(time.RFC3339Nano), "--until", until.Format(time.RFC3339Nano),
			"--filter", "type=container", "--filter", "event=start", "--filter", "label=aflow.attempt="+attempt.String(), "--format", "{{.Actor.ID}}")
		started, err := events.Output()
		if err != nil {
			t.Fatalf("Docker starts: %v", err)
		}
		return string(started)
	}
	cut := time.Now()
	firstStarts := startsBetween(began.Add(-time.Second), cut)
	if !droppedStart.Load() {
		t.Fatal("start response was not dropped")
	}
	duplicate := exec.CommandContext(ctx, bin, "run", "--config", cfg)
	if output, err := duplicate.CombinedOutput(); err == nil || !strings.Contains(string(output), "locked by another process") {
		t.Fatalf("duplicate local process: %v %s", err, output)
	}
	// Inject a temporary outage, kill only the worker process, and replace the server gateway.
	rejectRenewals.Store(1)
	awaitRunner(t, ctx, 8*time.Second, func() bool { return rejectRenewals.Load() == 0 })
	stopFirst()
	firstStopped = true
	shift.Store(int64(engine.HeartbeatTTL + time.Second))
	restarted := &engine.Store{Pool: queue.Pool, Accounts: queue.Accounts, Now: queue.Now, AttemptEnvironment: projectVariables.ForAttempt}
	current.Store(&backend{newHandler(restarted)})
	_, secondTrace, stopSecond := process()
	secondStopped := false
	defer func() {
		if !secondStopped {
			stopSecond()
		}
		if t.Failed() {
			t.Log(secondTrace.String())
		}
	}()
	awaitRunner(t, ctx, 35*time.Second, func() bool { return rejectedArtifacts.Load() >= 2 })
	stopSecond()
	secondStopped = true
	shift.Add(int64(engine.HeartbeatTTL + time.Second))
	acceptRemainingArtifacts.Store(true)
	_, thirdTrace, stopThird := process()
	defer func() {
		stopThird()
		if t.Failed() {
			t.Log(thirdTrace.String())
		}
	}()
	awaitRunner(t, ctx, 40*time.Second, func() bool {
		loaded, err := queue.GetRun(ctx, actor, run.ID)
		return err == nil && loaded.Status == "succeeded"
	})
	awaitRunner(t, ctx, 10*time.Second, func() bool { return ownedContainerID(t, ctx, attempt) == "" })
	output := lookup()
	jobs := runJobs(t, queue, actor, run.ID)
	files, err := blobs.List(ctx, actor, project)
	if err != nil || len(files) != 4 || len(jobs) != 2 || len(jobs[1].Attempts) != 1 {
		t.Fatalf("matrix results jobs=%d files=%d err=%v", len(jobs), len(files), err)
	}
	for _, job := range jobs {
		var paths []string
		for _, file := range files {
			if file.JobID == job.ID {
				paths = append(paths, file.Path)
			}
		}
		if len(paths) != 2 || paths[0] != "effects.txt" || paths[1] != "report.txt" {
			t.Fatalf("expected both artifacts after restart, got %+v: %v", files, err)
		}
	}
	if strings.Contains(output, recoverySecret) || !strings.Contains(output, "before restart [***]") || !strings.Contains(output, "after restart [***]") {
		t.Fatal("runner log spool did not preserve credential masking across restart")
	}
	if !droppedFinish.Load() || !droppedLog.Load() || len(jobs[0].Attempts) != 1 || strings.Count(output, "SIDE_EFFECT_1") != 1 || strings.Count(output, "RECOVERED_1") != 1 {
		t.Fatalf("attempt history or output duplicated: %+v %q", jobs[0].Attempts, output)
	}
	starts := firstStarts + startsBetween(cut, time.Now())
	if strings.TrimSpace(starts) != containerID {
		t.Fatalf("Docker starts: %q, want exactly %s", starts, containerID)
	}

	rejectArtifactLimit.Store(true)
	oversized, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{Protected: true})
	if err != nil {
		t.Fatal(err)
	}
	awaitRunner(t, ctx, 35*time.Second, func() bool {
		loaded, err := queue.GetRun(ctx, actor, oversized.ID)
		return err == nil && loaded.Status == "failed"
	})
	awaitAttemptCleanup(t, ctx, queue)
}

func ownedContainerID(t *testing.T, ctx context.Context, attempt uuid.UUID) string {
	t.Helper()
	out, err := exec.CommandContext(ctx, "docker", "container", "ls", "-a", "--no-trunc", "--filter", "label=aflow.attempt="+attempt.String(), "--format", "{{.ID}}").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func awaitRunner(t *testing.T, ctx context.Context, timeout time.Duration, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !condition() {
		if ctx.Err() != nil || time.Now().After(deadline) {
			t.Fatal(fmt.Sprintf("condition did not become true in %s", timeout))
		}
		time.Sleep(150 * time.Millisecond)
	}
}
