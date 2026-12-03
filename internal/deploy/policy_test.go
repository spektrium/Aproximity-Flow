package deploy

import (
	"testing"

	"github.com/google/uuid"
)

func TestGateOrder(t *testing.T) {
	base := Facts{
		Proposed: "queued", EnvironmentName: "production", EnvironmentFound: true,
		ProtectedEnv: true, RunProtected: true, RefAllowed: true, CanDeploy: true,
		ApprovalRequired: true, ApprovalState: "approved", ApprovalMatches: true,
		NetworkRequested: "isolated", NetworkAllowed: true, NetworkEnforceable: true,
	}
	if got := Decide(base); got.Status != "queued" || got.Network != "isolated" {
		t.Fatalf("ready %+v", got)
	}
	pending := base
	pending.ApprovalState = "pending"
	if got := Decide(pending); got.Status != "awaiting_approval" {
		t.Fatalf("approval %+v", got)
	}
	changed := base
	changed.ApprovalMatches = false
	if got := Decide(changed); got.Status != "awaiting_approval" {
		t.Fatalf("payload %+v", got)
	}
	expired := base
	expired.ApprovalState = "expired"
	if got := Decide(expired); got.Status != "approval_expired" {
		t.Fatalf("expired %+v", got)
	}
	rejected := base
	rejected.ApprovalState = "rejected"
	if got := Decide(rejected); got.Status != "approval_rejected" {
		t.Fatalf("rejected %+v", got)
	}
	manual := base
	manual.Proposed = "manual"
	manual.Manual = true
	if got := Decide(manual); got.Status != "manual" {
		t.Fatalf("manual waits after approval %+v", got)
	}
	locked := base
	locked.LockHeldByOther = true
	if got := Decide(locked); got.Status != "waiting_lock" {
		t.Fatalf("lock %+v", got)
	}
	unknown := base
	unknown.LockUnknown = true
	if got := Decide(unknown); got.Status != "waiting_lock" || got.Reason != "lock_unknown" {
		t.Fatalf("unknown lock %+v", got)
	}
	self := unknown
	self.LockHeldBySelf = true
	if got := Decide(self); got.Status != "queued" {
		t.Fatalf("the same job keeps its unknown lock %+v", got)
	}
	writer := base
	writer.CanDeploy = false
	if got := Decide(writer); got.Status != "failed" || got.Reason != "environment_forbidden" {
		t.Fatalf("permission %+v", got)
	}
	open := base
	open.RunProtected = false
	if got := Decide(open); got.Status != "failed" || got.Reason != "unprotected_run" {
		t.Fatalf("protected environment %+v", got)
	}
	missing := base
	missing.EnvironmentFound = false
	if got := Decide(missing); got.Status != "failed" || got.Reason != "environment_not_found" {
		t.Fatalf("missing %+v", got)
	}
	pr := base
	pr.Trigger = "pull_request"
	if got := Decide(pr); got.Status != "failed" || got.Reason != "untrusted_pull_request" {
		t.Fatalf("pull request %+v", got)
	}
	ci := Facts{Proposed: "queued", Trigger: "pull_request", NetworkRequested: "standard", NetworkAllowed: true, NetworkEnforceable: true}
	if got := Decide(ci); got.Status != "queued" || got.Network != "isolated" {
		t.Fatalf("untrusted CI %+v", got)
	}
	restricted := base
	restricted.NetworkRequested = "restricted"
	restricted.NetworkEnforceable = false
	if got := Decide(restricted); got.Status != "failed" || got.Reason != "network_profile_not_enforced" {
		t.Fatalf("restricted %+v", got)
	}
	early := base
	early.Proposed = "pending"
	early.ApprovalState = ""
	if got := Decide(early); got.Status != "pending" {
		t.Fatalf("pending does not take a slot %+v", got)
	}
}

func TestPayloadDigestChangesWhenThePlanChanges(t *testing.T) {
	env := uuid.New()
	first := PayloadDigest(env, "ship", "alpine:3", "abc", []byte("echo one"))
	second := PayloadDigest(env, "ship", "alpine:3", "abc", []byte("echo two"))
	if first == second || first == "" {
		t.Fatal(first, second)
	}
	if !TerminalResult("succeeded") || !TerminalResult("canceled") || TerminalResult("unknown") {
		t.Fatal("terminal results")
	}
}

func TestLockKeyOrderIsStable(t *testing.T) {
	project := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	env := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	keys := LockKeys(project, env, "production")
	if len(keys) != 2 || keys[0] > keys[1] {
		t.Fatal(keys)
	}
	if LockKeys(project, uuid.Nil, "") != nil {
		t.Fatal("no keys")
	}
}
