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
	if !strings.Contains(stdout.String(), "aproximity-runner enroll") || !strings.Contains(stdout.String(), "aproximity-runner run") {
		t.Fatalf("help %s", stdout.String())
	}
}

func TestRunnerRequiresEnrollmentFlags(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(nil, &stdout, &stderr); code != 2 {
		t.Fatalf("empty args code %d", code)
	}
	if code := run([]string{"enroll", "--token", "secret"}, &stdout, &stderr); code != 2 {
		t.Fatalf("enroll code %d", code)
	}
	if strings.Contains(stderr.String(), "secret") {
		t.Fatal("the token was written to the error stream")
	}
	stdout.Reset()
	if code := run([]string{"--version"}, &stdout, &stderr); code != 0 || strings.TrimSpace(stdout.String()) == "" {
		t.Fatalf("version code %d body %q", code, stdout.String())
	}
	if code := run([]string{"run"}, &stdout, &stderr); code != 2 {
		t.Fatalf("run code %d", code)
	}
}
