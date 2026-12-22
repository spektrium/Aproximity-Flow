package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"aproximity.dev/flow/internal/engine"
)

func TestRecoveryDoesNotReadAMissingGrant(t *testing.T) {
	if version3Plan(nil, &execution{LaunchIntent: true}) {
		t.Fatal("a recovered launch has no grant and must keep watching the container")
	}
	if !version3Plan(&engine.Grant{Language: "3"}, &execution{}) {
		t.Fatal("a fresh version 3 assignment must run its plan")
	}
	if version3Plan(&engine.Grant{Language: "3"}, &execution{Result: "failed"}) {
		t.Fatal("a finished plan must not run again")
	}
	if version3Plan(&engine.Grant{}, &execution{}) {
		t.Fatal("version 1 must not enter the version 3 plan")
	}
}

func TestPreLaunchRenewalHonorsCancellationAndLeaseLoss(t *testing.T) {
	if err := preLaunchDecision(engine.Renewal{CancelRequested: true}, nil, false); err != errCancelRequested {
		t.Fatalf("cancel %v", err)
	}
	if err := preLaunchDecision(engine.Renewal{}, nil, true); err != errLeaseLost {
		t.Fatalf("lease %v", err)
	}
	if err := preLaunchDecision(engine.Renewal{}, nil, false); err != nil {
		t.Fatal(err)
	}
	if err := preLaunchDecision(engine.Renewal{CancelRequested: true}, errors.New("renew failed"), false); err == nil || err == errCancelRequested {
		t.Fatalf("a failed renew must not be treated as a cancel: %v", err)
	}
}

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
