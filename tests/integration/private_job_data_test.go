//go:build integration

package integration

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/artifacts"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/logs"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/server"
)

const privatePipeline = `version: 3
defaults:
  image: alpine:3.22
jobs:
  generate:
    runner: {tags: [private-producer]}
    data:
      publish:
        - {name: inventory, path: private/secret.txt, sensitive: true}
    steps:
      - run: mkdir -p private && printf 'private-fixture' > private/secret.txt
  consume:
    runner: {tags: [private-consumer]}
    manual: {blocking: true}
    needs: [generate]
    data:
      consume:
        - {from: generate, name: inventory, path: received/secret.txt}
    steps:
      - run: test "$(cat received/secret.txt)" = private-fixture
`

func TestPrivateDataBetweenIndependentRunners(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	queue, actor, project, _ := engineFixture(t, privatePipeline)
	queue.PrivateDataEnabled = true
	dir := t.TempDir()
	root, err := artifacts.OpenDir(filepath.Join(dir, "objects"))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	blobs := &artifacts.Store{Pool: queue.Pool, Accounts: queue.Accounts, Root: root, PrivateKey: bytes.Repeat([]byte{9}, 32)}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	newHandler := func() http.Handler {
		return server.NewHandler(server.Options{Config: config.Config{Environment: config.EnvDevelopment, RunnerAllowHTTP: true},
			Logger: logger, Engine: &engine.Handler{Store: queue, Log: logger}, Artifacts: &artifacts.Handler{Store: blobs, Log: logger},
			Logs: &logs.Handler{Store: &logs.Store{Pool: queue.Pool, Accounts: queue.Accounts}, Log: logger}})
	}
	var gateway atomic.Pointer[http.Handler]
	handler := newHandler()
	gateway.Store(&handler)
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { (*gateway.Load()).ServeHTTP(w, r) }))
	defer endpoint.Close()
	buildRunnerAndServer(t, ctx, dir)
	launch := func(name string) func() {
		cfg := provisionTestRunner(t, ctx, queue, actor, project, name, endpoint.URL, dir)
		if _, err := queue.Pool.Exec(ctx, `UPDATE runners SET tags=jsonb_build_array($1::text) WHERE name=$1`, name); err != nil {
			t.Fatal(err)
		}
		command := exec.CommandContext(ctx, filepath.Join(dir, "runner"), "run", "--config", cfg)
		return launchTestProcess(t, command, filepath.Join(dir, name+".log"))
	}
	stopProducer := launch("private-producer")
	producerStopped := false
	defer func() {
		if !producerStopped {
			stopProducer()
		}
	}()
	run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{})
	if err != nil {
		t.Fatal(err)
	}
	var manual uuid.UUID
	awaitRunner(t, ctx, 45*time.Second, func() bool {
		state, err := queue.GetRun(ctx, actor, run.ID)
		if err != nil {
			return false
		}
		for _, j := range state.Jobs {
			if j.Status == "failed" || j.Status == "unknown" {
				t.Fatalf("%s entered %s", j.Name, j.Status)
			}
			if j.Name == "consume" && j.Status == "manual" {
				manual = j.ID
				return true
			}
		}
		return false
	})
	stopProducer()
	producerStopped = true
	var id uuid.UUID
	if err := queue.Pool.QueryRow(ctx, `SELECT id FROM private_job_objects WHERE pipeline_id=$1 AND published_at IS NOT NULL`, run.ID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, _, err := blobs.Open(ctx, actor, id); !errors.Is(err, artifacts.ErrNotFound) {
		t.Fatalf("public download returned %v", err)
	}
	file, err := root.Blobs().Open(ctx, "private-"+id.String())
	if err != nil {
		t.Fatal(err)
	}
	ciphertext, err := io.ReadAll(file)
	_ = file.Close()
	if err != nil || bytes.Contains(ciphertext, []byte("private-fixture")) {
		t.Fatalf("private bytes were exposed at rest: %v", err)
	}
	// Recreate the gateway and leave the producer offline.
	handler = newHandler()
	gateway.Store(&handler)
	stopConsumer := launch("private-consumer")
	defer stopConsumer()
	if err := queue.Play(ctx, actor, manual, "test"); err != nil {
		t.Fatal(err)
	}
	awaitRunner(t, ctx, 45*time.Second, func() bool {
		state, err := queue.GetRun(ctx, actor, run.ID)
		if err != nil {
			return false
		}
		if state.Status == "failed" || state.Status == "unknown" {
			t.Fatalf("pipeline entered %s", state.Status)
		}
		if state.Status != "succeeded" {
			return false
		}
		seen := map[string]bool{}
		for _, j := range state.Jobs {
			for _, a := range j.Attempts {
				seen[a.Runner] = true
			}
		}
		if len(seen) != 2 {
			t.Fatalf("expected two runner identities: %v", seen)
		}
		return true
	})
	var reads int
	if err := queue.Pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE action='private_data.read' AND target=$1`, id.String()).Scan(&reads); err != nil || reads != 1 {
		t.Fatalf("private data read audit count=%d: %v", reads, err)
	}
}
