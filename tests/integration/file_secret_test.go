//go:build integration

package integration

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/executor"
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
	spec := executor.Spec{
		AttemptID: owner.Attempt.String(), Image: image,
		Env: map[string]string{name: executor.ProjectSecretPath(name)}, SecretFiles: map[string]string{name: secret},
		Steps: []executor.Step{{Run: `test "$(id -u)" = 65534
test "$(stat -c '%u:%a' "$TF_VAR_private_key")" = 65534:600
test ! -e /workspace/aflow-secrets
cat "$TF_VAR_private_key"`}},
	}
	if _, err := docker.Launch(ctx, owner, spec); err != nil {
		t.Fatal(err)
	}
	container, err := docker.Inspect(ctx, owner)
	if err != nil || container == nil {
		t.Fatal(fmt.Errorf("inspect the test job: %w", err))
	}
	var output bytes.Buffer
	if err := docker.Stream(ctx, *container, &output); err != nil {
		t.Fatal(err)
	}
	container, err = docker.Inspect(ctx, owner)
	if err != nil || container == nil || container.ExitCode != 0 || output.String() != secret {
		t.Fatal("file secret did not preserve bytes, ownership or permissions")
	}
	if err := docker.CleanupOwned(ctx, owner); err != nil {
		t.Fatal(err)
	}
	if container, err := docker.Inspect(ctx, owner); err != nil || container != nil {
		t.Fatal("the test container still exists")
	}
}
