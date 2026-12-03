package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestStatusAndDrainDoNotExposeTheCredential(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "runner.json")
	secret := "super-secret-token"
	body := []byte(`{"server":"https://ci.example","token":"` + secret + `","runner_id":"` + uuid.NewString() + `"}`)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"status", "--config", path, "--json"}, &stdout, &stderr); code != 0 {
		t.Fatalf("status %d %s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), secret) || strings.Contains(stderr.String(), secret) {
		t.Fatal("credential was printed")
	}
	if !strings.Contains(stdout.String(), `"draining":false`) {
		t.Fatal(stdout.String())
	}
	stdout.Reset()
	if code := run([]string{"drain", "--config", path}, &stdout, &stderr); code != 0 || strings.TrimSpace(stdout.String()) != "draining" {
		t.Fatalf("drain %d %s %s", code, stdout.String(), stderr.String())
	}
	stdout.Reset()
	if code := run([]string{"status", "--config", path}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "draining true") {
		t.Fatalf("status after drain %s", stdout.String())
	}
	stdout.Reset()
	if code := run([]string{"resume", "--config", path}, &stdout, &stderr); code != 0 {
		t.Fatal(stderr.String())
	}
	if code := run([]string{"version", "--json"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), `"protocol":2`) {
		t.Fatal(stdout.String())
	}
}

func TestRepeatedEnrollKeepsTheIdentity(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "runner.json")
	id := uuid.New()
	body := []byte(`{"server":"https://ci.example","token":"persistent-secret","runner_id":"` + id.String() + `"}`)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"enroll", "--server", "https://ci.example", "--token", "new-token", "--config", path, "--json"}, &stdout, &stderr); code != 0 {
		t.Fatalf("enroll %d %s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), "new-token") || strings.Contains(stdout.String(), "persistent-secret") || !strings.Contains(stdout.String(), "already_enrolled") {
		t.Fatal(stdout.String())
	}
	got, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(got), "persistent-secret") || strings.Contains(string(got), "new-token") {
		t.Fatalf("identity changed %s", got)
	}
}

func TestRegistrationURLRejectsCredentials(t *testing.T) {
	if validRegistrationURL("https://user:secret@ci.example") || !validRegistrationURL("https://ci.example:8443") {
		t.Fatal("url policy")
	}
}
