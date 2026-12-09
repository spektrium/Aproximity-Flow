//go:build integration

package integration

import (
	"fmt"
	"testing"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
)

func TestRunnerProtectionSelection(t *testing.T) {
	tests := []struct {
		name, selection, tag                          string
		protectedRef, verified, protectedRunner, want bool
	}{
		{"ordinary-default", "", "", false, true, false, true},
		{"protected-default", "", "", true, true, true, true},
		{"ordinary-default-refuses-protected-runner", "", "verified-refs", false, true, true, false},
		{"protected-default-refuses-ordinary-runner", "", "protected-refs", true, true, false, false},
		{"protected-ref-explicit-ordinary-runner", "ordinary", "protected-refs", true, true, false, true},
		{"protected-ref-requires-admin-opt-in", "ordinary", "", true, true, false, false},
		{"verified-ref-explicit-protected-runner", "protected", "verified-refs", false, true, true, true},
		{"unverified-ref-refuses-protected-runner", "protected", "verified-refs", false, false, true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			selector := ""
			if tc.selection != "" {
				selector = fmt.Sprintf("    runner: {protection: %s}\n", tc.selection)
			}
			queue, actor, project, _ := engineFixture(t, "version: 3\njobs:\n  probe:\n    image: alpine:3.22\n"+selector+"    steps: [{run: 'echo ready'}]\n")
			run, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{Protected: tc.protectedRef})
			if err != nil {
				t.Fatal(err)
			}
			if !tc.protectedRef && tc.verified {
				// Set the authority's verified-source verdict in the isolated fixture.
				if _, err := queue.Pool.Exec(ctx, "UPDATE pipeline_runs SET trust_reason = 'ref_not_protected' WHERE id = $1", run.ID); err != nil {
					t.Fatal(err)
				}
			}
			var org uuid.UUID
			if err := queue.Pool.QueryRow(ctx, "SELECT organization_id FROM projects WHERE id = $1", project).Scan(&org); err != nil {
				t.Fatal(err)
			}
			var tags []string
			if tc.tag != "" {
				tags = []string{tc.tag}
			}
			_, enrollment := mustRunner(t, queue, actor, org.String(), tags, tc.protectedRunner)
			token, _, err := queue.Enroll(ctx, enrollment, "test", engine.ProtocolVersion)
			if err != nil {
				t.Fatal(err)
			}
			abi := 2
			if err := queue.HeartbeatSession(ctx, token, "test", engine.ProtocolVersion, false, nil, &abi, nil); err != nil {
				t.Fatal(err)
			}
			grant, err := queue.Acquire(ctx, token)
			if err != nil || (grant != nil) != tc.want {
				t.Fatalf("assignment %t, want %t: %v", grant != nil, tc.want, err)
			}
			if grant != nil && grant.UseDocker {
				t.Fatal("runner selection enabled the Docker socket")
			}
		})
	}
}
