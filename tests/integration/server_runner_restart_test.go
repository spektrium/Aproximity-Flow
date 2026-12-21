//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/logs"
)

func TestServerProcessRestartPreservesRunningDockerAttempt(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 85*time.Second)
	defer cancel()
	queue, actor, project, _ := engineFixture(t, `version: 1
stages: [build]
jobs:
  deployment:
    matrix: {stand: [east, west]}
    stage: build
    image: alpine:3.22
    timeout: 60
    steps:
      - run: |
          echo BEFORE_SERVER_RESTART
          if [ "$STAND" = east ]; then sleep 12; fi
          echo AFTER_SERVER_RESTART
`)
	dir := t.TempDir()
	buildRunnerAndServer(t, ctx, dir)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	listener.Close()
	endpoint := "http://" + addr
	startServer := func() func() {
		server := exec.CommandContext(ctx, filepath.Join(dir, "server"))
		server.Env = append(os.Environ(), "AFLOW_DATABASE_URL="+queue.Pool.Config().ConnString(), "AFLOW_AUTO_MIGRATE=false",
			"AFLOW_HTTP_ADDR="+addr, "AFLOW_ENV=development", "AFLOW_RUNNER_ALLOW_HTTP=true", "AFLOW_ARTIFACT_DIR="+filepath.Join(dir, "artifacts"), "AFLOW_WEB_DIR=")
		stop := launchTestProcess(t, server, filepath.Join(dir, "server.log"))
		ready := http.Client{Timeout: time.Second}
		awaitRunner(t, ctx, 8*time.Second, func() bool {
			response, err := ready.Get(endpoint + "/readyz")
			if err != nil {
				return false
			}
			defer response.Body.Close()
			_, _ = io.Copy(io.Discard, response.Body)
			return response.StatusCode == http.StatusOK
		})
		return stop
	}
	stopFirstServer := startServer()
	serverRunning := true
	defer func() {
		if serverRunning {
			stopFirstServer()
		}
	}()
	run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	cfg := provisionTestRunner(t, ctx, queue, actor, project, "server-restart", endpoint, dir)
	command := exec.CommandContext(ctx, filepath.Join(dir, "runner"), "run", "--config", cfg)
	stopRunner := launchTestProcess(t, command, filepath.Join(dir, "runner.log"))
	defer stopRunner()
	spool := logs.Store{Pool: queue.Pool, Accounts: queue.Accounts}
	var attempt uuid.UUID
	awaitRunner(t, ctx, 20*time.Second, func() bool {
		jobs := runJobs(t, queue, actor, run.ID)
		if len(jobs[0].Attempts) == 0 {
			return false
		}
		attempt = jobs[0].Attempts[0].ID
		page, err := spool.Read(ctx, actor, attempt, 0, 0)
		return err == nil && len(page.Chunks) > 0 && strings.Contains(page.Chunks[0].Text, "BEFORE_SERVER_RESTART")
	})
	containerID := ownedContainerID(t, ctx, attempt)
	if containerID == "" {
		t.Fatal("no Docker execution before server restart")
	}
	defer func() {
		_ = exec.Command("docker", "container", "rm", "-f", containerID).Run()
		_ = exec.Command("docker", "volume", "rm", "aflow-"+attempt.String()).Run()
	}()
	stopFirstServer()
	serverRunning = false
	// Miss at least one renew while the server process is stopped.
	time.Sleep(3 * time.Second)
	stopSecondServer := startServer()
	defer stopSecondServer()
	if id := ownedContainerID(t, ctx, attempt); id != containerID {
		t.Fatalf("container changed across server restart: %q", id)
	}
	awaitRunner(t, ctx, 30*time.Second, func() bool {
		current, err := queue.GetRun(ctx, actor, run.ID)
		return err == nil && current.Status == "succeeded"
	})
	jobs := runJobs(t, queue, actor, run.ID)
	if len(jobs) != 2 || len(jobs[1].Attempts) != 1 || jobs[1].Status != "succeeded" || len(jobs[0].Attempts) != 1 || jobs[0].Attempts[0].ID != attempt {
		t.Fatalf("attempt history after restart: %+v", jobs[0].Attempts)
	}
	page, err := spool.Read(ctx, actor, attempt, 0, 0)
	var output strings.Builder
	for _, chunk := range page.Chunks {
		output.WriteString(chunk.Text)
	}
	if err != nil || strings.Count(output.String(), "BEFORE_SERVER_RESTART") != 1 || strings.Count(output.String(), "AFTER_SERVER_RESTART") != 1 {
		t.Fatalf("output after restart: %q %v", output.String(), err)
	}
	awaitAttemptCleanup(t, ctx, queue)
}

func buildRunnerAndServer(t *testing.T, ctx context.Context, dir string) {
	t.Helper()
	build := exec.CommandContext(ctx, "go", "build", "-o", dir+string(os.PathSeparator), "./cmd/runner", "./cmd/server")
	build.Dir = "../.."
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build runner and server: %v\n%s", err, output)
	}
}

func provisionTestRunner(t *testing.T, ctx context.Context, queue *engine.Store, actor, project uuid.UUID, name, endpoint, dir string) string {
	t.Helper()
	return provisionRunner(t, ctx, queue, actor, project, name, endpoint, dir, false)
}

func provisionRunner(t *testing.T, ctx context.Context, queue *engine.Store, actor, project uuid.UUID, name, endpoint, dir string, protected bool) string {
	t.Helper()
	var org uuid.UUID
	if err := queue.Pool.QueryRow(ctx, `SELECT organization_id FROM projects WHERE id = $1`, project).Scan(&org); err != nil {
		t.Fatal(err)
	}
	runner, enrollment, _, err := queue.CreateEnrollment(ctx, actor, org, name, nil, 1, protected, "test")
	if err != nil {
		t.Fatal(err)
	}
	credential, _, err := queue.EnrollWithProof(ctx, enrollment, "test", engine.CurrentProtocolVersion, uuid.New(), validRegistrationProof(t))
	if err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(dir, name+".json")
	body, err := json.Marshal(map[string]any{"server": endpoint, "token": credential, "runner_id": runner.ID, "allow_insecure_http": true})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, body, 0o600); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func launchTestProcess(t *testing.T, command *exec.Cmd, outputPath string) func() {
	t.Helper()
	output, err := os.OpenFile(outputPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	command.Stdout, command.Stderr = output, output
	if err := command.Start(); err != nil {
		output.Close()
		t.Fatal(err)
	}
	return func() {
		_ = command.Process.Kill()
		_ = command.Wait()
		_ = output.Close()
		if t.Failed() {
			if tail, err := os.ReadFile(outputPath); err == nil {
				t.Log(string(tail))
			}
		}
	}
}
