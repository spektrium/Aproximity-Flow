package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServiceInstallIsIdempotentAndKeepsConfig(t *testing.T) {
	root := t.TempDir()
	config := filepath.Join(root, "etc/aflow")
	if err := os.MkdirAll(config, 0o755); err != nil {
		t.Fatal(err)
	}
	secret := []byte(`{"server":"https://ci.example","token":"persistent-secret"}`)
	if err := os.WriteFile(filepath.Join(config, "runner.json"), secret, 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := serviceCommand([]string{"install", "--root", root}, &stdout, &stderr); code != 0 {
		t.Fatalf("install %d %s", code, stderr.String())
	}
	if code := serviceCommand([]string{"install", "--root", root}, &stdout, &stderr); code != 0 {
		t.Fatalf("second install %d %s", code, stderr.String())
	}
	got, err := os.ReadFile(filepath.Join(config, "runner.json"))
	if err != nil || string(got) != string(secret) {
		t.Fatalf("config changed %q %v", got, err)
	}
	unit, err := os.ReadFile(filepath.Join(root, "etc/systemd/system/aproximity-runner.service"))
	if err != nil || strings.Contains(string(unit), "persistent-secret") || !strings.Contains(string(unit), "User=aflow") || !strings.Contains(string(unit), "ProtectSystem=strict") || !strings.Contains(string(unit), "ReadWritePaths=/var/lib/aflow /etc/aflow") {
		t.Fatalf("unit %s %v", unit, err)
	}
	stdout.Reset()
	if code := serviceCommand([]string{"uninstall", "--print"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "runner.json") {
		t.Fatalf("uninstall print %d %s", code, stdout.String())
	}
}

func TestServiceStatusPrintsSystemctlOutput(t *testing.T) {
	dir := t.TempDir()
	stub := filepath.Join(dir, "systemctl")
	script := "#!/bin/sh\nprintf 'stub-status %s\\n' \"$*\"\n"
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	var stdout, stderr bytes.Buffer
	if code := serviceCommand([]string{"status"}, &stdout, &stderr); code != 0 {
		t.Fatalf("status %d %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "stub-status --no-pager --full status aproximity-runner") {
		t.Fatalf("status output %q", stdout.String())
	}
}
