package executor

import "testing"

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
