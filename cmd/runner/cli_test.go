package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestNoArgsWithoutConfigAndWithoutTTYFails(t *testing.T) {
	t.Setenv("AFLOW_RUNNER_CONFIG", "")
	var stdout, stderr bytes.Buffer
	if code := run(nil, &stdout, &stderr); code != 2 {
		t.Fatalf("code %d stderr %s", code, stderr.String())
	}
	if strings.Contains(stderr.String(), "Enrollment token") {
		t.Fatal("non-TTY launch prompted for a token")
	}
}

func TestUnknownCommandIsRejected(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"explode"}, &stdout, &stderr); code != 2 {
		t.Fatalf("code %d", code)
	}
	if !strings.Contains(stderr.String(), "unknown command") {
		t.Fatal(stderr.String())
	}
}

func TestCommandHelpDoesNotPanic(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"help", "doctor"}, &stdout, &stderr); code != 0 {
		t.Fatalf("code %d", code)
	}
	if !strings.Contains(stdout.String(), "PASS, WARN, FAIL or SKIP") {
		t.Fatal(stdout.String())
	}
}

func TestConfigShowMasksTheCredential(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "runner.json")
	secret := "super-secret-token-value"
	body := []byte(`{"server":"https://ci.example","token":"` + secret + `","runner_id":"` + uuid.NewString() + `"}`)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"config", "show", "--config", path, "--json"}, &stdout, &stderr); code != 0 {
		t.Fatalf("config %d %s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), secret) || strings.Contains(stderr.String(), secret) {
		t.Fatal("credential was printed")
	}
	if !strings.Contains(stdout.String(), `"token":"********"`) && !strings.Contains(stdout.String(), `"token": "********"`) {
		t.Fatal(stdout.String())
	}
}

func TestDockerEngineProbeAcceptsCurrentCLI(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("docker is not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	detail, err := dockerEngine(ctx)
	if err != nil {
		t.Skip("docker daemon is not reachable")
	}
	if detail == "" {
		t.Fatal("empty docker version")
	}
}

func TestVerifyUsesDoctorStatuses(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "runner.json")
	body := []byte(`{"server":"https://127.0.0.1:1","token":"verify-secret-token","runner_id":"` + uuid.NewString() + `"}`)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := run([]string{"verify", "--config", path, "--json"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("verify code %d stdout %s stderr %s", code, stdout.String(), stderr.String())
	}
	if strings.Contains(stdout.String(), "verify-secret-token") || strings.Contains(stdout.String(), "OK dns") {
		t.Fatal(stdout.String())
	}
	if !strings.Contains(stdout.String(), `"check":"version"`) && !strings.Contains(stdout.String(), `"check": "version"`) {
		t.Fatal(stdout.String())
	}
}

func TestDoctorJSONHasNoSecretsOrANSI(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "runner.json")
	secret := "doctor-secret-token"
	body := []byte(`{"server":"https://127.0.0.1:1","token":"` + secret + `","runner_id":"` + uuid.NewString() + `"}`)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := run([]string{"doctor", "--config", path, "--json"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("doctor code %d stdout %s stderr %s", code, stdout.String(), stderr.String())
	}
	if strings.Contains(stdout.String(), secret) || strings.Contains(stdout.String(), "\033[") {
		t.Fatal(stdout.String())
	}
	if !strings.Contains(stdout.String(), `"status":"FAIL"`) && !strings.Contains(stdout.String(), `"status": "FAIL"`) {
		t.Fatal(stdout.String())
	}
}

func TestRegisterUsesEnvironmentWithoutPrompt(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AFLOW_RUNNER_SERVER", "http://127.0.0.1:1")
	t.Setenv("AFLOW_RUNNER_ENROLLMENT_TOKEN", "env-token")
	t.Setenv("AFLOW_RUNNER_ALLOW_HTTP", "true")
	t.Setenv("AFLOW_RUNNER_CONFIG", filepath.Join(dir, "runner.json"))
	t.Setenv("AFLOW_RUNNER_DATA_DIR", filepath.Join(dir, "state"))
	var stdout, stderr bytes.Buffer
	code := run([]string{"register"}, &stdout, &stderr)
	if code == 2 && strings.Contains(stderr.String(), "register needs --server") {
		t.Fatal(stderr.String())
	}
	if strings.Contains(stderr.String(), "Enrollment token") || strings.Contains(stderr.String(), "Server URL") {
		t.Fatal("environment registration prompted")
	}
	if strings.Contains(stdout.String()+stderr.String(), "env-token") {
		t.Fatal("token leaked")
	}
}

func TestDiscoverConfigUsesEnvironment(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "custom.json")
	if err := os.WriteFile(path, []byte(`{"server":"https://ci.example","token":"abc","runner_id":"`+uuid.NewString()+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AFLOW_RUNNER_CONFIG", path)
	if got := discoverConfigPath(); got != path {
		t.Fatalf("got %s", got)
	}
}
