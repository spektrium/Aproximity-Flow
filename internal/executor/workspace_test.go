package executor

import (
	"strings"
	"testing"
)

func TestParseImageUser(t *testing.T) {
	cases := []struct {
		user, uid, gid string
		named          bool
	}{
		{"", "0", "0", false},
		{"root", "0", "0", false},
		{"65534:65534", "65534", "65534", false},
		{"10001", "10001", "0", false},
		{"flow", "", "", true},
	}
	for _, tc := range cases {
		uid, gid, named := parseImageUser(tc.user)
		if uid != tc.uid || gid != tc.gid || named != tc.named {
			t.Fatalf("%q -> %s %s %v", tc.user, uid, gid, named)
		}
	}
	uid, gid, err := parseIDOutput("uid=10001(flow) gid=10001(flow) groups=10001(flow)\n")
	if err != nil || uid != "10001" || gid != "10001" {
		t.Fatalf("id output: %s %s %v", uid, gid, err)
	}
}

func TestPrepareWorkspaceKeepsOnlyChown(t *testing.T) {
	args := prepareWorkspaceCommand("aflow-1", "65534", "65534")
	joined := strings.Join(args, "\n")
	for _, want := range []string{"--cap-drop\nALL", "--cap-add\nCHOWN", "chmod 0755 /workspace", `chown -Rh "$AFLOW_UID:$AFLOW_GID" /workspace`} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %s", want, joined)
		}
	}
	if strings.Contains(joined, "a+rwx") || strings.Contains(joined, "DAC_OVERRIDE") || strings.Contains(joined, "FOWNER") {
		t.Fatal(joined)
	}
	script := args[len(args)-1]
	if strings.Index(script, "chmod 0755") > strings.Index(script, "chown -Rh") {
		t.Fatal("chmod must run while the helper still owns the directory")
	}
}

func TestFileHelperRunsAsWorkspaceOwner(t *testing.T) {
	args := fileHelperPrefix("65534:65534", true)
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--cap-drop ALL") || !strings.Contains(joined, "--user 65534:65534") || !strings.Contains(joined, "-i") {
		t.Fatal(joined)
	}
	if strings.Contains(joined, "--cap-add") {
		t.Fatal(joined)
	}
	uid, gid, err := parseVolumeOwner("65534:65534\n")
	if err != nil || uid != "65534" || gid != "65534" {
		t.Fatal(err)
	}
	if _, _, err := parseVolumeOwner("root:root"); err == nil {
		t.Fatal("non-numeric owner accepted")
	}
}
