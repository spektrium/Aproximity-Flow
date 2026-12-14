//go:build integration

package integration

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/executor"
	"aproximity.dev/flow/internal/runctx"
	"aproximity.dev/flow/internal/variables"
)

func TestDockerFileSecretPreservesBytesForImageUser(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	image := "aflow-test-file-secret:" + uuid.NewString()
	build := exec.CommandContext(ctx, "docker", "build", "--network", "none", "-t", image, "-")
	build.Stdin = strings.NewReader("FROM alpine:3.22\nUSER 65534:65534\n")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build test image: %v\n%s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", image).Run() })
	owner := executor.Ownership{Instance: uuid.New(), Runner: uuid.New(), Attempt: uuid.New(), Lease: uuid.New()}
	docker := executor.Docker{}
	t.Cleanup(func() { _ = docker.CleanupOwned(context.Background(), owner) })
	const secret = "first line\r\nsecond line\n"
	const name = "TF_VAR_private_key"
	const multiline = "secure test 'fixture' \r\nwith LF\n"
	spec := executor.Spec{
		AttemptID: owner.Attempt.String(), Image: image,
		Env: map[string]string{name: executor.ProjectSecretPath(name), "TF_VAR_sample": multiline}, SecretFiles: map[string]string{name: secret},
		SecretEnv: map[string]string{"TF_VAR_sample": multiline},
		Steps: []executor.Step{{Run: `test "$(id -u)" = 65534
test "$(stat -c '%u:%a' "$TF_VAR_private_key")" = 65534:600
test ! -e /workspace/aflow-secrets
cat "$TF_VAR_private_key"
printf '%s' "$TF_VAR_sample" >&2`}},
	}
	if _, err := docker.Launch(ctx, owner, spec); err != nil {
		t.Fatal(err)
	}
	container, err := docker.Inspect(ctx, owner)
	if err != nil || container == nil {
		t.Fatal(fmt.Errorf("inspect the test job: %w", err))
	}
	inspect, err := exec.CommandContext(ctx, "docker", "inspect", container.ID).Output()
	if err != nil || bytes.Contains(inspect, []byte("secure test")) || bytes.Contains(inspect, []byte("second line")) {
		t.Fatal("Docker metadata contained credentials or could not be inspected")
	}
	var output bytes.Buffer
	if err := docker.Stream(ctx, *container, &output); err != nil {
		t.Fatal(err)
	}
	container, err = docker.Inspect(ctx, owner)
	if err != nil || container == nil || container.ExitCode != 0 || output.String() != secret+multiline {
		t.Fatal("file secret did not preserve bytes, ownership or permissions")
	}
	var replay bytes.Buffer
	mask := variables.NewRedactor(&replay, []string{secret, multiline})
	if err := docker.Stream(ctx, *container, mask); err != nil {
		t.Fatal(err)
	}
	if err := mask.Flush(); err != nil || replay.String() != "******" {
		t.Fatal("retained logs were not masked on replay")
	}
	if err := docker.CleanupOwned(ctx, owner); err != nil {
		t.Fatal(err)
	}
	if container, err := docker.Inspect(ctx, owner); err != nil || container != nil {
		t.Fatal("the test container still exists")
	}
}

func TestInterruptedCredentialBootstrapLeavesCommandUnstarted(t *testing.T) {
	bin, err := exec.LookPath("docker")
	if err != nil {
		t.Fatal(err)
	}
	wrapper := filepath.Join(t.TempDir(), "docker")
	contents := "#!/bin/sh\n" + `if [ "$1" = exec ]; then
  case "$*" in *".ready"*) exit 42 ;; esac
fi
exec ` + runctx.Quote(bin) + ` "$@"` + "\n"
	if err := os.WriteFile(wrapper, []byte(contents), 0o700); err != nil {
		t.Fatal(err)
	}
	docker := executor.Docker{}
	for _, hold := range []bool{false, true} {
		// Each independent case can spend ten seconds in docker stop alone.
		// A cold first launch must not consume the next case's entire budget.
		t.Run(fmt.Sprintf("hold=%t", hold), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			owner := executor.Ownership{Instance: uuid.New(), Runner: uuid.New(), Attempt: uuid.New(), Lease: uuid.New()}
			defer func() {
				_, _ = docker.Stop(context.Background(), owner)
				_ = docker.CleanupOwned(context.Background(), owner)
			}()
			interrupted := executor.Docker{Bin: wrapper}
			started, err := interrupted.Launch(ctx, owner, executor.Spec{
				AttemptID: owner.Attempt.String(), Image: "alpine:3.22", Hold: hold,
				SecretFiles: map[string]string{"KEY_FILE": "synthetic-key-for-interruption"},
				Steps:       []executor.Step{{Run: "echo UNEXPECTED_EXECUTION"}},
			})
			if !started || err == nil || docker.SecretBootstrapReady(ctx, owner) {
				t.Fatal("an incomplete secret mount was reported ready")
			}
			container, err := docker.Stop(ctx, owner)
			if err != nil || container == nil || container.Running {
				t.Fatalf("could not stop incomplete bootstrap: %v (context: %v)", err, ctx.Err())
			}
			var output bytes.Buffer
			if err := docker.Stream(ctx, *container, &output); err != nil || strings.Contains(output.String(), "UNEXPECTED_EXECUTION") {
				t.Fatal("the job ran before secret staging completed")
			}
		})
	}
}
