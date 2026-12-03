package git

import "testing"

func TestProtectedRefPolicyRejectsBroadAndPullRefs(t *testing.T) {
	ok := []string{"refs/heads/main", "refs/tags/v1.2.3", "refs/heads/release/1"}
	normalized, err := normalizeProtectedRefs(ok)
	if err != nil || len(normalized) != len(ok) {
		t.Fatalf("%v %v", normalized, err)
	}
	for _, ref := range []string{
		"refs/pull/1/head",
		"refs/heads/../main",
		"refs/heads/a//b",
		"refs/heads/main/",
		"refs/heads/main.lock",
		"main",
		"refs/heads/",
		"",
	} {
		if _, err := normalizeProtectedRefs([]string{ref}); err == nil {
			t.Fatalf("accepted %s", ref)
		}
	}
	if _, err := normalizeProtectedRefs([]string{"refs/heads/main", "refs/heads/main"}); err == nil {
		t.Fatal("duplicate accepted")
	}
	cleared, err := normalizeProtectedRefs(nil)
	if err != nil || len(cleared) != 0 {
		t.Fatalf("clear %v %v", cleared, err)
	}
}
