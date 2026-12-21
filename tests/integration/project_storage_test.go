//go:build integration

package integration

import (
	"bytes"
	"context"
	"errors"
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
	"aproximity.dev/flow/internal/logs"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/server"
)

func TestProjectStorageImmutableVersionsAndCAS(t *testing.T) {
	f := setupState(t)
	ctx := t.Context()
	root, err := artifacts.OpenDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	store := &artifacts.Store{Pool: f.store.Pool, Accounts: f.store.Accounts, Root: root, PrivateKey: bytes.Repeat([]byte{7}, 32)}
	o, err := store.CreateProjectObject(ctx, f.actor, f.project, "inventory/nodes", false, "test")
	if err != nil {
		t.Fatal(err)
	}
	first, err := store.PutProjectVersion(ctx, f.actor, f.project, o.ID, 0, strings.NewReader("first-version"), "test")
	if err != nil || first.Revision != 1 || first.Current == nil {
		t.Fatalf("first: %+v %v", first, err)
	}
	type result struct {
		object artifacts.ProjectObject
		err    error
	}
	results := make(chan result, 2)
	for _, payload := range []string{"second-left", "second-right"} {
		go func() {
			out, err := store.PutProjectVersion(ctx, f.actor, f.project, o.ID, 1, strings.NewReader(payload), "test")
			results <- result{out, err}
		}()
	}
	var winner artifacts.ProjectObject
	conflicts := 0
	for range 2 {
		res := <-results
		if errors.Is(res.err, artifacts.ErrConflict) {
			conflicts++
			continue
		}
		if res.err != nil {
			t.Fatal(res.err)
		}
		winner = res.object
	}
	if conflicts != 1 || winner.Revision != 2 {
		t.Fatalf("expected one CAS winner, got %d conflicts and %+v", conflicts, winner)
	}
	v, raw, err := store.OpenProjectVersion(ctx, f.actor, f.project, o.ID, *first.Current, "test")
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(raw)
	_ = raw.Close()
	if err != nil || string(data) != "first-version" || v.ID != *first.Current {
		t.Fatalf("immutable version: %q %v", data, err)
	}
	if _, _, err := store.OpenProjectVersion(ctx, f.actor, f.other, o.ID, *first.Current, "test"); !errors.Is(err, artifacts.ErrNotFound) {
		t.Fatalf("cross-project read returned %v", err)
	}
	deleted, err := store.ChangeProjectPointer(ctx, f.actor, f.project, o.ID, uuid.Nil, 2, "test")
	if err != nil || deleted.Current != nil || deleted.Deleted == nil {
		t.Fatalf("delete: %+v %v", deleted, err)
	}
	restored, err := store.ChangeProjectPointer(ctx, f.actor, f.project, o.ID, *first.Current, 3, "test")
	if err != nil || restored.Current == nil || *restored.Current != *first.Current || restored.Deleted != nil || restored.Revision != 4 {
		t.Fatalf("restore: %+v %v", restored, err)
	}
	if err := store.SweepProjectStorage(ctx); err != nil {
		t.Fatal(err)
	}
	versions, err := store.ProjectVersions(ctx, f.actor, f.project, o.ID)
	if err != nil || len(versions) != 2 {
		t.Fatalf("version history: %+v %v", versions, err)
	}

	if _, err := store.ChangeProjectPointer(ctx, f.actor, f.project, o.ID, uuid.Nil, restored.Revision, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Pool.Exec(ctx, "UPDATE project_storage_objects SET deleted_at=now()-interval '15 days' WHERE id=$1", o.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.SweepProjectStorage(ctx); err != nil {
		t.Fatal(err)
	}
	versions, err = store.ProjectVersions(ctx, f.actor, f.project, o.ID)
	if err != nil || len(versions) != 0 {
		t.Fatalf("GC retained expired deleted versions: %+v %v", versions, err)
	}
}

func TestProjectStorageBetweenPipelineRuns(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	queue, actor, project, _ := engineFixture(t, `version: 3
defaults:
  image: alpine:3.22
jobs:
  publish:
    runner: {tags: [project-writer]}
    storage:
      publish: [{name: configuration/service, path: out.txt}]
    steps:
      - run: printf 'cross-pipeline-data' > out.txt
`)
	queue.PrivateDataEnabled = true
	dir := t.TempDir()
	root, err := artifacts.OpenDir(filepath.Join(dir, "blobs"))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	blobs := &artifacts.Store{Pool: queue.Pool, Accounts: queue.Accounts, Root: root, PrivateKey: bytes.Repeat([]byte{2}, 32)}
	object, err := blobs.CreateProjectObject(ctx, actor, project, "configuration/service", false, "test")
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := server.NewHandler(server.Options{Config: config.Config{Environment: config.EnvDevelopment, RunnerAllowHTTP: true},
		Logger: logger, Engine: &engine.Handler{Store: queue, Log: logger}, Artifacts: &artifacts.Handler{Store: blobs, Log: logger},
		Logs: &logs.Handler{Store: &logs.Store{Pool: queue.Pool, Accounts: queue.Accounts}, Log: logger}})
	endpoint := httptest.NewServer(handler)
	defer endpoint.Close()
	buildRunnerAndServer(t, ctx, dir)
	launch := func(name string) func() {
		cfg := provisionTestRunner(t, ctx, queue, actor, project, name, endpoint.URL, dir)
		if _, err := queue.Pool.Exec(ctx, `UPDATE runners SET tags=jsonb_build_array($1::text) WHERE name=$1`, name); err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, filepath.Join(dir, "runner"), "run", "--config", cfg)
		return launchTestProcess(t, cmd, filepath.Join(dir, name+".log"))
	}
	runAndWait := func() engine.Run {
		run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{})
		if err != nil {
			t.Fatal(err)
		}
		var final engine.Run
		awaitRunner(t, ctx, 45*time.Second, func() bool {
			final, err = queue.GetRun(ctx, actor, run.ID)
			if err != nil {
				return false
			}
			if final.Status == "failed" || final.Status == "unknown" {
				t.Fatalf("pipeline status %s", final.Status)
			}
			return final.Status == "succeeded"
		})
		awaitAttemptCleanup(t, ctx, queue)
		return final
	}
	stopWriter := launch("project-writer")
	first := func() engine.Run { defer stopWriter(); return runAndWait() }()
	saved, err := blobs.ListProjectObjects(ctx, actor, project)
	if err != nil || len(saved) != 1 || saved[0].ID != object.ID || saved[0].Revision != 1 {
		t.Fatalf("published object: %+v %v", saved, err)
	}
	docs := &compiler.Store{Pool: queue.Pool, Accounts: queue.Accounts}
	_, err = docs.Save(ctx, actor, project, `version: 3
defaults:
  image: alpine:3.22
jobs:
  receive:
    runner: {tags: [project-reader]}
    storage:
      consume: [{name: configuration/service, version: latest, path: payload/out.txt}]
    steps:
      - run: test "$(cat payload/out.txt)" = cross-pipeline-data
`, "test")
	if err != nil {
		t.Fatal(err)
	}
	stopReader := launch("project-reader")
	defer stopReader()
	second := runAndWait()
	if first.ID == second.ID || first.Jobs[0].Attempts[0].Runner == second.Jobs[0].Attempts[0].Runner {
		t.Fatal("expected independent pipeline runs and runners")
	}
	var pinned uuid.UUID
	err = queue.Pool.QueryRow(ctx, `SELECT version_id FROM project_storage_bindings WHERE attempt_id=$1`, second.Jobs[0].Attempts[0].ID).Scan(&pinned)
	if err != nil || saved[0].Current == nil || pinned != *saved[0].Current {
		t.Fatalf("latest was not pinned: %v", err)
	}
}
