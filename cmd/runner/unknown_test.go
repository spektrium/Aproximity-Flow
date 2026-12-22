package main

import (
	"bufio"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestRegistrationPromptStopsWhenInterrupted(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	reader := bufio.NewReader(strings.NewReader(""))
	done := make(chan error, 1)
	go func() {
		_, err := readLineContext(ctx, reader)
		done <- err
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("interrupted prompt returned success")
		}
	case <-time.After(time.Second):
		t.Fatal("interrupted prompt stayed blocked")
	}
}

func TestMissingConfigDoesNotReportAPermissionFailure(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "runner.json")
	_, err := loadConfig(options{path: missing})
	if err == nil || err.Error() != "runner is not configured" {
		t.Fatalf("missing config error = %v", err)
	}
}

func TestMissingConfiguredPathIsNotTreatedAsRegistered(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "runner.json")
	if configFilePresent(missing) {
		t.Fatal("a missing configuration path was treated as present")
	}
	dir := t.TempDir()
	present := filepath.Join(dir, "runner.json")
	if err := os.WriteFile(present, []byte(`{"server":"https://ci.example","token":"abc"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if !configFilePresent(present) {
		t.Fatal("an existing configuration path was treated as missing")
	}
}

func TestDiscoverConfigIgnoresWorkingDirectoryForRootAndSystemd(t *testing.T) {
	dir := t.TempDir()
	local := filepath.Join(dir, localConfigName)
	if err := os.WriteFile(local, []byte(`{"server":"https://ci.example","token":"abc"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if got := discoverConfig("", 0, false); got == localConfigName {
		t.Fatal("root loaded a working-directory runner.json")
	}
	if got := discoverConfig("", 1000, true); got == localConfigName {
		t.Fatal("systemd discovery loaded a working-directory runner.json")
	}
	if got := discoverConfig("", 1000, false); got != localConfigName {
		t.Fatalf("unprivileged discovery = %q", got)
	}
}

func TestConfigRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.json")
	link := filepath.Join(dir, "runner.json")
	if err := os.WriteFile(target, []byte(`{"server":"https://ci.example","token":"abc","runner_id":"`+uuid.NewString()+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(options{path: link}); err == nil {
		t.Fatal("symlink configuration was accepted")
	}
}

func TestUnknownArchiveIsListedForTheOperator(t *testing.T) {
	dir := t.TempDir()
	attempt := uuid.New()
	rec := execution{Claim: uuid.New(), Attempt: attempt, Runner: uuid.New(), Lease: uuid.New(), Epoch: 1, LaunchIntent: true}
	if err := rec.save(unknownArchivePath(dir, attempt)); err != nil {
		t.Fatal(err)
	}
	names, err := listUnknownArchives(dir)
	if err != nil || len(names) != 1 || names[0] != "unknown-"+attempt.String()+".json" {
		t.Fatalf("archives %v %v", names, err)
	}
}

func TestStaleLogReplayIsLeaseLoss(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/runner/v1/logs" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"code":"stale"}`))
	}))
	defer server.Close()
	protocol, err := newProtocol(configFile{Server: server.URL, AllowHTTP: true, Token: "token"})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "execution.json")
	attempt := uuid.New()
	rec := execution{
		Claim: uuid.New(), Attempt: attempt, Runner: uuid.New(), Instance: uuid.New(), Lease: uuid.New(),
		Epoch: 1, LogFormat: 1, Result: "succeeded",
	}
	if err := os.WriteFile(filepath.Join(dir, attempt.String()+".log"), []byte("done\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := rec.save(path); err != nil {
		t.Fatal(err)
	}
	err = processAssignment(context.Background(), context.Background(), protocol, configFile{DataDir: dir}, path, &rec, os.Stderr)
	if !errors.Is(err, errLeaseLost) {
		t.Fatalf("stale log replay = %v", err)
	}
}

func TestLeftoverRunnerResourcesIgnoreTheCurrentAttempt(t *testing.T) {
	owned := "74046013-873b-4542-a7c3-29e3684289b2"
	leftover := leftoverRunnerResources(
		[]string{"aflow-job-" + owned, "aflow-job-aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"},
		[]string{"aflow-" + owned, "aflow-bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"},
		owned,
	)
	if len(leftover) != 2 || leftover[0] != "aflow-job-aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa" || leftover[1] != "aflow-bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb" {
		t.Fatalf("leftover = %v", leftover)
	}
	if got := leftoverRunnerResources(nil, nil, ""); len(got) != 0 {
		t.Fatalf("empty resources = %v", got)
	}
}

func TestDoctorListsExitedJobResources(t *testing.T) {
	dir := t.TempDir()
	stub := filepath.Join(dir, "docker")
	script := "#!/bin/sh\ncase \"$1\" in\n  ps) printf 'aflow-job-74046013-873b-4542-a7c3-29e3684289b2\\n' ;;\n  volume) printf 'aflow-74046013-873b-4542-a7c3-29e3684289b2\\n' ;;\n  *) exit 1 ;;\nesac\n"
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	containers, volumes, err := runnerJobResources(context.Background(), "2e9b10c1-83ee-4ff5-9865-79890a23527f")
	if err != nil {
		t.Fatal(err)
	}
	leftover := leftoverRunnerResources(containers, volumes, "")
	if len(leftover) != 2 {
		t.Fatalf("listed %v %v leftover %v", containers, volumes, leftover)
	}
}

func TestQuarantineWithoutLaunchKeepsOperatorRecord(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "execution.json")
	rec := execution{Claim: uuid.New(), Attempt: uuid.New(), Runner: uuid.New(), Instance: uuid.New(), Lease: uuid.New(), Epoch: 3}
	if err := rec.save(path); err != nil {
		t.Fatal(err)
	}
	if err := quarantineLostAssignment(configFile{DataDir: dir}, path, &rec, os.Stderr); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(unknownArchivePath(dir, rec.Attempt)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	archive, err := os.ReadFile(unknownArchivePath(dir, rec.Attempt))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(archive), rec.Attempt.String()) || strings.Contains(string(archive), "secret-value") {
		t.Fatalf("archive %s", archive)
	}
	if _, err := os.Stat(unknownArchivePath(dir, rec.Attempt)); err != nil {
		t.Fatal("operator evidence was removed with the live execution record")
	}
}
