package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestUpdatePreservesRunnerWithAnUnacknowledgedResult(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "execution.json")
	rec := execution{Claim: uuid.New(), Attempt: uuid.New(), Instance: uuid.New(), Runner: uuid.New(), Lease: uuid.New(), Epoch: 1, Result: "succeeded"}
	if err := rec.save(path); err != nil {
		t.Fatal(err)
	}
	if err := waitUntilIdle(t.Context(), dir, false); err == nil {
		t.Fatal("an unacknowledged result must block the update")
	}
	rec.Acknowledged = true
	if err := rec.save(path); err != nil {
		t.Fatal(err)
	}
	if err := waitUntilIdle(t.Context(), dir, false); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateReplacesTheBinaryAndRollsBack(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "aproximity-runner")
	if err := os.WriteFile(target, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	next := filepath.Join(dir, "next")
	payload := []byte("new-binary")
	if err := os.WriteFile(next, payload, 0o755); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	var stdout, stderr bytes.Buffer
	if code := updateCommand(t.Context(), []string{"--file", next, "--sha256", hex.EncodeToString(sum[:]), "--target", target, "--data-dir", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("update %d %s", code, stderr.String())
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "new-binary" {
		t.Fatalf("replaced %q %v", got, err)
	}
	if code := updateCommand(t.Context(), []string{"--rollback", "--target", target, "--data-dir", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("rollback %d %s", code, stderr.String())
	}
	got, err = os.ReadFile(target)
	if err != nil || string(got) != "old-binary" {
		t.Fatalf("restored %q %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "runner.json")); !os.IsNotExist(err) {
		t.Fatal("update created a credential file")
	}
}

func TestUpdateRejectsABadChecksumWithoutReplacing(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "aproximity-runner")
	if err := os.WriteFile(target, []byte("keep"), 0o755); err != nil {
		t.Fatal(err)
	}
	next := filepath.Join(dir, "next")
	if err := os.WriteFile(next, []byte("other"), 0o755); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := updateCommand(t.Context(), []string{"--file", next, "--sha256", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "--target", target, "--data-dir", dir}, &stdout, &stderr)
	if code == 0 || !strings.Contains(stderr.String(), "checksum mismatch") {
		t.Fatalf("code %d %s", code, stderr.String())
	}
	got, _ := os.ReadFile(target)
	if string(got) != "keep" {
		t.Fatalf("binary changed to %q", got)
	}
}

func TestUpdateRefusesAMissingDataDirectory(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "aproximity-runner")
	if err := os.WriteFile(target, []byte("keep"), 0o755); err != nil {
		t.Fatal(err)
	}
	next := filepath.Join(dir, "next")
	payload := []byte("new")
	if err := os.WriteFile(next, payload, 0o755); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	var stdout, stderr bytes.Buffer
	code := updateCommand(t.Context(), []string{"--file", next, "--sha256", hex.EncodeToString(sum[:]), "--target", target}, &stdout, &stderr)
	if code == 0 || !strings.Contains(stderr.String(), "--data-dir") {
		t.Fatalf("code %d %s", code, stderr.String())
	}
	got, _ := os.ReadFile(target)
	if string(got) != "keep" {
		t.Fatalf("binary changed to %q", got)
	}
}

func TestUpdateRefusesThePackageBinary(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := updateCommand(t.Context(), []string{"--file", "next", "--sha256", "ab", "--target", "/usr/bin/aproximity-runner", "--data-dir", t.TempDir()}, &stdout, &stderr)
	if code == 0 || !strings.Contains(stderr.String(), "Debian package") {
		t.Fatalf("code %d %s", code, stderr.String())
	}
}

func TestUpdateRefusesARunningRunnerThatIsNotDraining(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	lock, err := openRunnerLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := waitUntilIdle(t.Context(), dir, false); err == nil || !strings.Contains(err.Error(), "drain") {
		t.Fatalf("running runner update: %v", err)
	}
}
