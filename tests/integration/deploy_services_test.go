//go:build integration

package integration

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/executor"
)

func TestDeploymentSidecarsUseAttemptNetworkAndCleanUp(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	for _, image := range []string{"alpine:3.22", "postgres:18.7", "redis:7-alpine"} {
		if err := exec.CommandContext(ctx, "docker", "image", "inspect", image).Run(); err != nil {
			if output, err := exec.CommandContext(ctx, "docker", "pull", image).CombinedOutput(); err != nil {
				t.Fatalf("pull %s: %v %s", image, err, output)
			}
		}
	}

	owner := executor.Ownership{Instance: uuid.New(), Runner: uuid.New(), Attempt: uuid.New(), Lease: uuid.New()}
	docker := executor.Docker{Policy: executor.Policy{Network: "none"}}
	t.Cleanup(func() {
		if err := docker.CleanupOwned(context.Background(), owner); err != nil {
			t.Error(err)
		}
	})
	started, err := docker.Launch(ctx, owner, executor.Spec{
		AttemptID: owner.Attempt.String(),
		Image:     "alpine:3.22",
		Steps: []executor.Step{{Run: `
getent hosts db
getent hosts cache
printf 'PING\r\n' | nc -w 2 cache 6379 | grep -F +PONG
`}},
		Services: []executor.Service{
			{
				Name: "postgres", Image: "postgres:18.7", Aliases: []string{"db"},
				Env:           map[string]string{"POSTGRES_PASSWORD": "disposable-fixture"},
				HealthCommand: []string{"pg_isready", "-h", "127.0.0.1", "-U", "postgres"}, StartupTimeout: 45 * time.Second,
			},
			{
				Name: "redis", Image: "redis:7-alpine", Aliases: []string{"cache"},
				HealthCommand: []string{"redis-cli", "ping"}, StartupTimeout: 20 * time.Second,
			},
		},
	})
	if err != nil || !started {
		t.Fatalf("launch %t: %v", started, err)
	}
	job := "aflow-job-" + owner.Attempt.String()
	exit, err := exec.CommandContext(ctx, "docker", "wait", job).CombinedOutput()
	if err != nil || strings.TrimSpace(string(exit)) != "0" {
		output, _ := exec.CommandContext(ctx, "docker", "logs", job).CombinedOutput()
		t.Fatalf("sidecar job: %v %s\n%s", err, exit, output)
	}
	network := "aflow-net-" + owner.Attempt.String()
	internal, err := exec.CommandContext(ctx, "docker", "network", "inspect", "--format", "{{.Internal}}", network).CombinedOutput()
	if err != nil || strings.TrimSpace(string(internal)) != "true" {
		t.Fatalf("runner policy enabled external connectivity: %v %s", err, internal)
	}
	if err := docker.CleanupOwned(ctx, owner); err != nil {
		t.Fatal(err)
	}
	for _, resource := range []string{"container", "network", "volume"} {
		output, err := exec.CommandContext(ctx, "docker", resource, "ls", "--filter", "label=aflow.attempt="+owner.Attempt.String(), "--format", "{{.ID}}").CombinedOutput()
		if err != nil || len(strings.TrimSpace(string(output))) != 0 {
			t.Fatalf("remaining %s: %v %s", resource, err, output)
		}
	}
}
