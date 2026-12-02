package identity

import "testing"

func TestDecideDisable(t *testing.T) {
	if DecideDisable("a", "a", true, 1) != DisableSelf {
		t.Fatal("self with another admin")
	}
	if DecideDisable("a", "b", true, 1) != DisableAllow {
		t.Fatal("other admin")
	}
	if DecideDisable("a", "a", true, 0) != DisableLast {
		t.Fatal("last admin")
	}
	if DecideDisable("a", "b", false, 0) != DisableAllow {
		t.Fatal("disabling a member")
	}
}

func TestOwnerChangeKeepsLastOwner(t *testing.T) {
	if OwnerChangeDecision("owner", "member", 1) {
		t.Fatal("removed last owner")
	}
	if !OwnerChangeDecision("owner", "member", 2) {
		t.Fatal("second owner should allow demotion")
	}
	if !OwnerChangeDecision("admin", "member", 1) {
		t.Fatal("admin is not the owner invariant")
	}
}

func TestProjectAccessIsDenyByDefault(t *testing.T) {
	if CanReadProject("", "") || CanReadProject("member", "") {
		t.Fatal("membership alone is not project access")
	}
	if !CanReadProject("owner", "") || !CanReadProject("admin", "") || !CanReadProject("member", "read") {
		t.Fatal("expected readers")
	}
	if CanWriteProject("member", "read") || CanWriteProject("", "") {
		t.Fatal("read is not write")
	}
	if !CanWriteProject("owner", "") || !CanWriteProject("member", "write") || !CanWriteProject("member", "admin") {
		t.Fatal("expected writers")
	}
	if CanAssignRole("admin", "owner") || CanAssignRole("member", "member") {
		t.Fatal("role assignment")
	}
	if !CanAssignRole("admin", "member") || !CanAssignRole("owner", "admin") {
		t.Fatal("expected assignment")
	}
}
