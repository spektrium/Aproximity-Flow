package engine

import "testing"

func TestTrustDecisionRequiresProof(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	base := trustFacts{
		Ref: "refs/heads/main", SHA: sha, Repository: "https://git.example/ada/flow.git",
		Clone: "https://git.example/ada/flow.git", Status: "active", Bound: true,
		Refs: []string{"refs/heads/main"}, Verified: true, ActorCanProtect: true, ScheduleAuthorized: true,
	}
	cases := []struct {
		name   string
		change func(*trustFacts)
		want   bool
		reason string
	}{
		{name: "manual protected branch", change: func(in *trustFacts) { in.Trigger = "manual" }, want: true, reason: "manual_protected_ref"},
		{name: "manual without ref", change: func(in *trustFacts) { in.Trigger = "manual"; in.Ref = "" }, reason: "manual_without_ref"},
		{name: "manual writer", change: func(in *trustFacts) { in.Trigger = "manual"; in.ActorCanProtect = false }, reason: "actor_not_authorized"},
		{name: "manual unverified sha", change: func(in *trustFacts) { in.Trigger = "manual"; in.Verified = false }, reason: "ref_unresolved"},
		{name: "named branch is not enough", change: func(in *trustFacts) {
			in.Trigger = "manual"
			in.SHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
			in.Verified = false
		}, reason: "ref_unresolved"},
		{name: "ref not listed", change: func(in *trustFacts) { in.Trigger = "manual"; in.Refs = nil }, reason: "ref_not_protected"},
		{name: "clone mismatch", change: func(in *trustFacts) { in.Trigger = "manual"; in.Repository = "https://evil.example/flow.git" }, reason: "repository_mismatch"},
		{name: "inactive integration", change: func(in *trustFacts) { in.Trigger = "manual"; in.Status = "disabled" }, reason: "integration_inactive"},
		{name: "schedule by admin", change: func(in *trustFacts) { in.Trigger = "schedule" }, want: true, reason: "schedule_protected_ref"},
		{name: "schedule without ref", change: func(in *trustFacts) { in.Trigger = "schedule"; in.Ref = "" }, reason: "schedule_without_ref"},
		{name: "schedule author demoted", change: func(in *trustFacts) { in.Trigger = "schedule"; in.ActorCanProtect = false }, reason: "schedule_actor"},
		{name: "schedule not authorized at save", change: func(in *trustFacts) { in.Trigger = "schedule"; in.ScheduleAuthorized = false }, reason: "schedule_actor"},
		{name: "schedule lookup failed", change: func(in *trustFacts) { in.Trigger = "schedule"; in.Verified = false }, reason: "ref_unresolved"},
		{name: "webhook", change: func(in *trustFacts) { in.Trigger = "webhook"; in.ActorCanProtect = false }, want: true, reason: "webhook_protected_ref"},
		{name: "webhook unsigned", change: func(in *trustFacts) { in.Trigger = "webhook"; in.Verified = false }, reason: "webhook_unverified"},
		{name: "moved tag is not protected", change: func(in *trustFacts) {
			in.Trigger = "webhook"
			in.Ref = "refs/tags/v1"
			in.Refs = []string{"refs/tags/v1"}
			in.TagMoved = true
		}, reason: "tag_moved"},
		{name: "new tag on a protected name", change: func(in *trustFacts) {
			in.Trigger = "webhook"
			in.Ref = "refs/tags/v1"
			in.Refs = []string{"refs/tags/v1"}
		}, want: true, reason: "webhook_protected_ref"},
		{name: "pull request", change: func(in *trustFacts) { in.Trigger = "pull_request" }, reason: "pull_request"},
		{name: "pull ref", change: func(in *trustFacts) { in.Trigger = "manual"; in.Ref = "refs/pull/4/head" }, reason: "pull_request"},
		{name: "rerun of pull request", change: func(in *trustFacts) { in.Trigger = "rerun"; in.Original = "pull_request" }, reason: "pull_request"},
		{name: "rerun still on branch", change: func(in *trustFacts) { in.Trigger = "rerun"; in.Original = "webhook" }, want: true, reason: "rerun_protected_ref"},
		{name: "rerun by writer", change: func(in *trustFacts) { in.Trigger = "rerun"; in.Original = "webhook"; in.ActorCanProtect = false }, reason: "actor_not_authorized"},
		{name: "rerun commit left the ref", change: func(in *trustFacts) { in.Trigger = "rerun"; in.Verified = false }, reason: "commit_not_verified"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := base
			tc.change(&in)
			got, reason := trustDecision(in)
			if got != tc.want || reason != tc.reason {
				t.Fatalf("got %v %s, want %v %s", got, reason, tc.want, tc.reason)
			}
		})
	}
}

func TestRequestedRefRejectsAPullRequest(t *testing.T) {
	if !validRequestedRef("refs/heads/main") || !validRequestedRef("refs/tags/v1.2.3") {
		t.Fatal("branch and tag refs are lookup keys")
	}
	for _, ref := range []string{"refs/pull/1/head", "main", "refs/heads/../main", "refs/heads/main.lock", ""} {
		if validRequestedRef(ref) {
			t.Fatalf("accepted %s", ref)
		}
	}
}
