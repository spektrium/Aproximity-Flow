package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunnerHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("code %d", code)
	}
	if !strings.Contains(stdout.String(), "aproximity-runner --help") {
		t.Fatalf("help %s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "does not") {
		t.Fatal("help must say the agent is not in this build")
	}
}

func TestRunnerDoesNotPretendToRun(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(nil, &stdout, &stderr); code != 2 {
		t.Fatalf("empty args code %d", code)
	}
	if code := run([]string{"--token", "secret"}, &stdout, &stderr); code != 2 {
		t.Fatalf("token code %d", code)
	}
	if strings.Contains(stderr.String(), "secret") && strings.Contains(stderr.String(), "accepted") {
		t.Fatal("token should not be accepted")
	}
	stdout.Reset()
	if code := run([]string{"--version"}, &stdout, &stderr); code != 0 || strings.TrimSpace(stdout.String()) == "" {
		t.Fatalf("version code %d body %q", code, stdout.String())
	}
}
