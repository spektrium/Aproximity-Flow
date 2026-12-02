package executor

import (
	"strings"
	"testing"
	"time"
)

func TestJobCommandDropsPrivileges(t *testing.T) {
	args := jobArgs("aflow-job-1", "aflow-1", Spec{AttemptID: "1", Image: "alpine:3.22", Steps: []Step{{Run: "echo hi"}}})
	joined := strings.Join(args, " ")
	for _, want := range []string{"--network none", "--cap-drop ALL", "no-new-privileges", "-v aflow-1:/workspace", "alpine:3.22"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %s in %s", want, joined)
		}
	}
	if strings.Contains(joined, "/var/run/docker.sock") || strings.Contains(joined, "privileged") {
		t.Fatal(joined)
	}
}

func TestCheckoutRequiresAnExactRevision(t *testing.T) {
	if err := Validate(Spec{AttemptID: "1", Image: "alpine:3.22", Repository: "https://example.test/repo.git", SHA: "main"}); err == nil {
		t.Fatal("branch name accepted")
	}
	if err := Validate(Spec{AttemptID: "1", Image: "alpine:3.22", Repository: "file:///tmp/repo", SHA: "0123456789abcdef0123456789abcdef01234567"}); err == nil {
		t.Fatal("file repository accepted")
	}
	args := checkoutArgs("aflow-1", "https://example.test/repo.git", "0123456789abcdef0123456789abcdef01234567")
	if !strings.Contains(strings.Join(args, " "), "checkout --detach") {
		t.Fatal(args)
	}
	_ = time.Second
}
