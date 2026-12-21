//go:build integration

package integration

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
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

// TestMatrixDemoRunner runs the exact standalone example with two real workers.
// The verify step reads the bytes of all four independently published artifacts.
func TestMatrixDemoRunner(t *testing.T) {
	ctx, stop := context.WithTimeout(t.Context(), 3*time.Minute)
	defer stop()
	source, err := os.ReadFile("../../acceptance/matrix-demo/pipeline.yaml")
	if err != nil {
		t.Fatal(err)
	}
	queue, actor, project, _ := engineFixture(t, string(source))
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

	for _, name := range []string{"east", "west"} {
		cfg := provisionTestRunner(t, ctx, queue, actor, project, name, endpoint.URL, dir)
		cmd := exec.CommandContext(ctx, filepath.Join(dir, "runner"), "run", "--config", cfg)
		defer launchTestProcess(t, cmd, filepath.Join(dir, name+".log"))()
	}
	run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{Trigger: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	awaitRunner(t, ctx, 2*time.Minute, func() bool {
		r, err := queue.GetRun(ctx, actor, run.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, job := range r.Jobs {
			switch job.Status {
			case "failed", "unknown", "canceled":
				t.Fatalf("%s: %s", job.Name, job.Status)
			}
		}
		return r.Status == "succeeded"
	})
	jobs := runJobs(t, queue, actor, run.ID)
	if len(jobs) != 9 {
		t.Fatalf("expected 9 jobs, got %d", len(jobs))
	}
	targets := map[string]bool{"linux-fast": true, "linux-full": true, "bsd-fast": true, "linux-smoke": true}
	for _, job := range jobs {
		if strings.HasPrefix(job.Name, "demo-") {
			if job.Status != "manual" || len(job.Attempts) != 0 {
				t.Fatalf("unexpected demo execution: %s", job.Name)
			}
			continue
		}
		if job.Status != "succeeded" || len(job.Attempts) != 1 {
			t.Fatalf("unexpected execution %s: %s", job.Name, job.Status)
		}
		if !strings.HasPrefix(job.Name, "check-") {
			continue
		}
		page, err := spool.Read(ctx, actor, job.Attempts[0].ID, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		for _, chunk := range page.Chunks {
			out.WriteString(chunk.Text)
		}
		target := strings.TrimPrefix(job.Name, "check-")
		if !targets[target] || strings.Count(out.String(), "check/") != 3 || !strings.Contains(out.String(), "check/"+strings.ReplaceAll(target, "-", "/")+"/3") {
			t.Fatalf("unrelated or missing output in %s", job.Name)
		}
		delete(targets, target)
	}
	files, err := blobs.List(ctx, actor, project)
	if err != nil || len(files) != 5 || len(targets) != 0 {
		t.Fatalf("artifacts=%d missing=%v err=%v", len(files), targets, err)
	}
	awaitAttemptCleanup(t, ctx, queue)
}

// A terminal DB status precedes Docker cleanup. Do not SIGKILL the fixture
// runners at that boundary, or the last workspace can survive the test.
// The server records terminal status before the runner removes Docker resources.
// Do not terminate a successful fixture in that interval.
func awaitAttemptCleanup(t *testing.T, ctx context.Context, queue *engine.Store) {
	t.Helper()
	var ids []string
	// engineFixture provisions a private database for each test.
	if err := queue.Pool.QueryRow(ctx, "SELECT array_agg(id::text) FROM job_attempts").Scan(&ids); err != nil {
		t.Fatal(err)
	}
	if len(ids) == 0 {
		t.Fatal("expected at least one job attempt")
	}
	attempts := make(map[string]bool, len(ids))
	for _, id := range ids {
		attempts[id] = true
	}
	checkCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for _, kind := range []string{"container", "network", "volume"} {
		args := []string{kind, "ls", "--filter", "label=aflow.attempt", "--format", `{{.Label "aflow.attempt"}}`}
		if kind == "container" {
			args = append(args, "--all")
		}
		awaitRunner(t, checkCtx, 30*time.Second, func() bool {
			out, err := exec.CommandContext(checkCtx, "docker", args...).Output()
			if err != nil {
				t.Fatalf("inspect %s ownership: %v", kind, err)
			}
			for _, id := range strings.Fields(string(out)) {
				if attempts[id] {
					return false
				}
			}
			return true
		})
	}
}
