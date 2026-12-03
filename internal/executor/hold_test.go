package executor

import (
	"strings"
	"testing"
)

func TestHeldContainerDoesNotEmbedTheStepScript(t *testing.T) {
	spec := Spec{
		Image: "alpine:3.22", AttemptID: "attempt", Hold: true,
		Steps: []Step{{Name: "secret", Run: "echo super-secret-command"}},
	}
	args := configuredJobArgs("job", "volume", spec, nil, "exec 2>&1\nwhile [ ! -f /tmp/aflow-stop ]; do sleep 1; done\n", Policy{})
	joined := strings.Join(args, "\n")
	if strings.Contains(joined, "super-secret-command") {
		t.Fatal("held container command contains the step script")
	}
	if !strings.Contains(joined, "/tmp/aflow-stop") {
		t.Fatal(joined)
	}
	plain := configuredJobArgs("job", "volume", Spec{Image: "alpine:3.22", AttemptID: "attempt", Steps: spec.Steps}, nil, "exec 2>&1\n"+script(spec.Steps), Policy{})
	if !strings.Contains(strings.Join(plain, "\n"), "super-secret-command") {
		t.Fatal("version 1 script lost the command")
	}
}
