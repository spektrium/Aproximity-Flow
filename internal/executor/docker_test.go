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

func TestDockerSocketRequiresBothTheRunnerAndTheJob(t *testing.T) {
	policy := Policy{Network: "bridge", Socket: "/var/run/docker.sock", Memory: "1g", CPUs: "2", Pids: "512", BuildMemory: "2g", BuildPids: "1024"}
	plain := strings.Join(configuredJobArgs("job", "vol", Spec{Image: "alpine:3.22"}, nil, "echo hi", policy), " ")
	if !strings.Contains(plain, "--network bridge") || strings.Contains(plain, "docker.sock") || !strings.Contains(plain, "--memory 1g") {
		t.Fatal(plain)
	}
	build := strings.Join(configuredJobArgs("job", "vol", Spec{Image: "docker:27-cli", UseDocker: true}, nil, "docker version", policy), " ")
	if !strings.Contains(build, "-v /var/run/docker.sock:/var/run/docker.sock") || !strings.Contains(build, "--memory 2g") || strings.Contains(build, "privileged") {
		t.Fatal(build)
	}
}

func TestDotenvDoesNotEvaluateShell(t *testing.T) {
	values, err := ParseDotenv([]byte("TAG=test-1\n# note\nDISPATCH_IMAGE_TAG=\"test-1\"\n"))
	if err != nil || values["TAG"] != "test-1" || values["DISPATCH_IMAGE_TAG"] != "test-1" {
		t.Fatalf("%v %v", values, err)
	}
	if _, err := ParseDotenv([]byte("TAG=$(rm -rf /)\n")); err != nil {
		t.Fatal("a literal value should be kept")
	}
	if got := values["TAG"]; got != "test-1" {
		t.Fatal(got)
	}
	if _, err := ParseDotenv([]byte("export TAG=1\n")); err == nil {
		t.Fatal("export accepted")
	}
	if _, err := ParseDotenv([]byte("AFLOW_TOKEN=secret\n")); err == nil {
		t.Fatal("reserved name accepted")
	}
}

func TestCheckoutRequiresAnExactRevision(t *testing.T) {
	if err := Validate(Spec{AttemptID: "1", Image: "alpine:3.22", Repository: "https://example.test/repo.git", SHA: "main"}); err == nil {
		t.Fatal("branch name accepted")
	}
	if err := Validate(Spec{AttemptID: "1", Image: "alpine:3.22", Repository: "file:///tmp/repo", SHA: "0123456789abcdef0123456789abcdef01234567"}); err == nil {
		t.Fatal("file repository accepted")
	}
	args := checkoutArgs("aflow-1", "https://example.test/repo.git", "0123456789abcdef0123456789abcdef01234567", "65534", "65534")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "checkout --detach") || !strings.Contains(joined, `chown -h "$AFLOW_UID:$AFLOW_GID"`) || strings.Contains(joined, "a+rwX") {
		t.Fatal(args)
	}
	for _, flag := range []string{"http.followRedirects=false clone --no-checkout", "unset secret auth", `test "$(git -C /workspace rev-parse --verify HEAD)" = "$AFLOW_SHA"`} {
		if !strings.Contains(joined, flag) {
			t.Fatalf("missing checkout guard %s", flag)
		}
	}
	secret := "token-value"
	if strings.Contains(strings.Join(args, " "), secret) || !strings.Contains(strings.Join(args, " "), "read -r secret") {
		t.Fatal("checkout credential must use stdin")
	}
	job := jobArgs("job", "vol", Spec{Image: "alpine:3.22", Env: map[string]string{"AFLOW_EXAMPLE": "1"}, CheckoutSecret: secret})
	if strings.Contains(strings.Join(job, " "), secret) {
		t.Fatal("checkout secret was copied into the job container")
	}
	_ = time.Second
}
