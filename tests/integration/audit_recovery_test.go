//go:build integration

package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/artifacts"
	"aproximity.dev/flow/internal/blobstore"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/logs"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/server"
	"aproximity.dev/flow/internal/tfstate"
	"aproximity.dev/flow/internal/variables"
)

// TestRestoreLocalInstallation takes a quiescent backup and starts a separate
// installation on a new database and independent copies of the key and files.
func TestRestoreLocalInstallation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	q, owner, project, _ := engineFixture(t, `version: 2
jobs:
  verify:
    image: alpine:3.22
    artifacts:
      paths: [out/check.txt]
    run: mkdir -p out && echo restored > out/check.txt
`)
	src, dst := t.TempDir(), t.TempDir()
	key := make([]byte, 32)
	_, err := rand.Read(key)
	must(err)
	keyFile := filepath.Join(t.TempDir(), "credential.key")
	must(os.WriteFile(keyFile, key, 0600))
	files, err := artifacts.OpenDir(filepath.Join(src, "files"))
	must(err)
	defer files.Close()
	local, err := blobstore.OpenLocal(filepath.Join(src, "state"))
	must(err)
	defer local.Close()
	store := artifacts.Store{Pool: q.Pool, Accounts: q.Accounts, Root: files, PrivateKey: key, Keep: time.Hour}
	states := tfstate.Store{Pool: q.Pool, Accounts: q.Accounts, Local: local, Backend: "local", Key: key}
	_, err = states.Create(ctx, owner, project, "stack", "backup")
	must(err)
	cred, err := states.Issue(ctx, owner, project, "stack", true, time.Hour, "backup")
	must(err)
	lock := uuid.NewString()
	payload := []byte(`{"ID":"` + lock + `"}`)
	state := []byte(`{"version":4,"lineage":"restore-test","serial":1}`)
	must(states.Lock(ctx, cred, payload, "backup"))
	must(states.Update(ctx, cred, lock, state, "backup"))
	must(states.Unlock(ctx, cred, payload, "backup"))
	vars := variables.Store{Pool: q.Pool, Accounts: q.Accounts, Key: key}
	secret := uuid.NewString()
	variable, err := vars.Create(ctx, owner, project, "RECOVERY_PROBE", secret, true, "backup")
	must(err)
	object, err := store.CreateProjectObject(ctx, owner, project, "data/restore", false, "backup")
	must(err)
	version, err := store.PutProjectVersion(ctx, owner, project, object.ID, 0, bytes.NewBufferString("project"), "backup")
	must(err)
	if version.Current == nil {
		t.Fatal("no project file")
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	dir := t.TempDir()
	buildRunnerAndServer(t, ctx, dir)
	endpoint := func(queue *engine.Store, blobs *artifacts.Store) *httptest.Server {
		return httptest.NewServer(server.NewHandler(server.Options{
			Config: config.Config{Environment: config.EnvDevelopment, RunnerAllowHTTP: true}, Logger: log,
			Engine: &engine.Handler{Store: queue, Log: log}, Artifacts: &artifacts.Handler{Store: blobs, Log: log},
			Logs: &logs.Handler{Store: &logs.Store{Pool: queue.Pool, Accounts: queue.Accounts}, Log: log},
		}))
	}
	run := func(queue *engine.Store, host, name string) {
		t.Helper()
		cfg := provisionTestRunner(t, ctx, queue, owner, project, name, host, dir)
		stop := launchTestProcess(t, exec.CommandContext(ctx, filepath.Join(dir, "runner"), "run", "--config", cfg), filepath.Join(dir, name+".log"))
		defer stop()
		pipeline, _, err := queue.CreateRun(ctx, owner, project, "", name, engine.RunMeta{})
		must(err)
		awaitRunner(t, ctx, 45*time.Second, func() bool {
			r, err := queue.GetRun(ctx, owner, pipeline.ID)
			must(err)
			if r.Status == "failed" || r.Status == "unknown" {
				t.Fatalf("%s execution %s", name, r.Status)
			}
			return r.Status == "succeeded"
		})
		awaitAttemptCleanup(t, ctx, queue)
	}
	first := endpoint(q, &store)
	defer first.Close()
	run(q, first.URL, "original")
	first.Close()
	items, err := store.List(ctx, owner, project)
	must(err)
	if len(items) != 1 {
		t.Fatalf("expected one artifact, got %d", len(items))
	}
	source := q.Pool.Config().ConnConfig.ConnString()
	target := disposableDatabase(t)
	dump := filepath.Join(t.TempDir(), "db.dump")
	must(backupCommand(t, ctx, "pg_dump", source, "-Fc", "--no-owner", "--no-acl", "--file", dump).Run())
	must(os.CopyFS(dst, os.DirFS(src)))
	backupKey, err := os.ReadFile(keyFile)
	must(err)
	must(os.WriteFile(filepath.Join(dst, "credential.key"), backupKey, 0600))
	must(backupCommand(t, ctx, "pg_restore", target, "--exit-on-error", "--no-owner", "--no-acl", dump).Run())
	pool, err := db.OpenPool(ctx, target)
	must(err)
	defer pool.Close()
	accounts, err := identity.NewService(pool, "", time.Hour, 2*time.Hour)
	must(err)
	p, err := accounts.GetProject(ctx, owner, project)
	must(err)
	if !p.Allows(identity.PermAuditRead) || !p.Allows(identity.PermStateRead) {
		t.Fatal("lost project grants")
	}
	var historical int
	must(pool.QueryRow(ctx, "SELECT count(*) FROM audit_events WHERE project_id=$1 AND organization_id=$2 AND action='engine.run.create'", project, p.OrganizationID).Scan(&historical))
	if historical != 1 {
		t.Fatal("lost historical audit ownership")
	}
	restoredKey, err := os.ReadFile(filepath.Join(dst, "credential.key"))
	must(err)
	var cipher []byte
	must(pool.QueryRow(ctx, "SELECT ciphertext FROM variables WHERE id=$1", variable.ID).Scan(&cipher))
	plain, err := variables.OpenBox(restoredKey, cipher)
	must(err)
	if string(plain) != secret {
		t.Fatal("restored variable mismatch")
	}
	copyState, err := blobstore.OpenLocal(filepath.Join(dst, "state"))
	must(err)
	defer copyState.Close()
	recovered := tfstate.Store{Pool: pool, Accounts: accounts, Local: copyState, Backend: "local", Key: restoredKey}
	reader, err := recovered.Issue(ctx, owner, project, "stack", false, time.Hour, "verify")
	must(err)
	raw, err := recovered.Read(ctx, reader, "verify")
	must(err)
	if !bytes.Equal(raw, state) {
		t.Fatal("state mismatch")
	}
	copyFiles, err := artifacts.OpenDir(filepath.Join(dst, "files"))
	must(err)
	defer copyFiles.Close()
	blobs := artifacts.Store{Pool: pool, Accounts: accounts, Root: copyFiles, Keep: time.Hour, PrivateKey: restoredKey}
	_, file, err := blobs.OpenProjectVersion(ctx, owner, project, object.ID, *version.Current, "verify")
	must(err)
	data, err := io.ReadAll(file)
	must(err)
	must(file.Close())
	if string(data) != "project" {
		t.Fatal("project file mismatch")
	}
	meta, artifact, err := blobs.Open(ctx, owner, items[0].ID)
	must(err)
	data, err = io.ReadAll(artifact)
	must(err)
	must(artifact.Close())
	if string(data) != "restored\n" || fmt.Sprintf("%x", sha256.Sum256(data)) != meta.SHA256 {
		t.Fatal("artifact mismatch")
	}
	queue := &engine.Store{Pool: pool, Accounts: accounts}
	second := endpoint(queue, &blobs)
	defer second.Close()
	run(queue, second.URL, "restored")
}

// Keep database passwords out of process listings, including in CI.
func backupCommand(t *testing.T, ctx context.Context, name, dsn string, args ...string) *exec.Cmd {
	t.Helper()
	u, err := url.Parse(dsn)
	if err != nil || u.Host == "" {
		t.Fatal("invalid backup database URL")
	}
	password, _ := u.User.Password()
	if u.User != nil {
		u.User = url.User(u.User.Username())
	}
	query := u.Query()
	if query.Has("password") {
		password = query.Get("password")
		query.Del("password")
		u.RawQuery = query.Encode()
	}
	cmd := exec.CommandContext(ctx, name, append([]string{"--dbname", u.String()}, args...)...)
	if password != "" {
		cmd.Env = append(os.Environ(), "PGPASSWORD="+password)
	}
	return cmd
}
