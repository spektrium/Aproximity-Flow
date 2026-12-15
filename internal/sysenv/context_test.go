package sysenv

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestClassifyDoesNotGuessABranchFromSHA(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	if got := ClassifyRef(sha); got.Type != "commit" || got.Branch != "" || got.Tag != "" {
		t.Fatalf("sha %+v", got)
	}
	if got := ClassifyRef("refs/pull/4/head"); got.Type != "unknown" || got.Branch != "" {
		t.Fatalf("pull %+v", got)
	}
	if got := ClassifyRef("main"); got.Type != "unknown" {
		t.Fatalf("bare name %+v", got)
	}
	tag := ClassifyRef("refs/tags/0.5.0")
	if tag.Type != "tag" || tag.Tag != "0.5.0" || tag.Branch != "" || tag.Name != "0.5.0" {
		t.Fatalf("tag %+v", tag)
	}
	branch := ClassifyRef("refs/heads/release/1")
	if branch.Type != "branch" || branch.Branch != "release/1" || branch.Tag != "" {
		t.Fatalf("branch %+v", branch)
	}
}

func TestSameSHAKeepsDistinctRefs(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	push := Context{Ref: "refs/heads/main", SHA: sha, Trigger: "webhook"}
	tag := Context{Ref: "refs/tags/0.5.0", SHA: sha, Trigger: "webhook"}
	if push.Shell()["AFLOW_GIT_SHA"] != tag.Shell()["AFLOW_GIT_SHA"] {
		t.Fatal("sha")
	}
	if push.Shell()["AFLOW_GIT_REF"] == tag.Shell()["AFLOW_GIT_REF"] || push.Shell()["AFLOW_TRIGGER"] == tag.Shell()["AFLOW_TRIGGER"] {
		t.Fatal("refs collapsed")
	}
	if push.Shell()["AFLOW_TRIGGER"] != "push" || tag.Shell()["AFLOW_TRIGGER"] != "tag" {
		t.Fatalf("%s %s", push.Shell()["AFLOW_TRIGGER"], tag.Shell()["AFLOW_TRIGGER"])
	}
	if push.Shell()["AFLOW_GIT_TAG"] != "" || tag.Shell()["AFLOW_GIT_BRANCH"] != "" {
		t.Fatal("cross-filled")
	}
}

func TestShellAndTypedNulls(t *testing.T) {
	when := time.Date(2026, 12, 14, 15, 4, 5, 0, time.FixedZone("EET", 2*3600))
	runID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	ctx := Context{
		Ref: "refs/tags/0.5.0;$(id)", SHA: "0123456789abcdef0123456789abcdef01234567",
		Trigger: "webhook", Protected: false, RunID: runID.String(), RunNumber: 7,
		CreatedAt: when, RepositoryURL: "https://git:secret@git.example/ada/flow.git?token=1",
		Provider: "forgejo", ActorName: "ada",
	}
	shell := ctx.Shell()
	for _, name := range Names() {
		if _, ok := shell[name]; !ok {
			t.Fatalf("missing %s", name)
		}
		if !IsPublic(name) || IsPublic("AFLOW_SHA") || IsPublic("AFLOW_OUTPUT") || IsPublic("AFLOW_REPO") {
			t.Fatalf("allowlist %s", name)
		}
	}
	if shell["AFLOW_GIT_TAG"] != "0.5.0;$(id)" {
		t.Fatalf("tag was rewritten: %s", shell["AFLOW_GIT_TAG"])
	}
	if shell["AFLOW_GIT_SHORT_SHA"] != "0123456789ab" || len(shell["AFLOW_GIT_SHORT_SHA"]) != ShortSHALength {
		t.Fatalf("short %s", shell["AFLOW_GIT_SHORT_SHA"])
	}
	if shell["AFLOW_REF_PROTECTED"] != "false" || shell["AFLOW_GIT_BRANCH"] != "" || shell["AFLOW_GIT_PR_NUMBER"] != "" {
		t.Fatalf("shell %#v", shell)
	}
	if shell["AFLOW_GIT_REPOSITORY_URL"] != "https://git.example/ada/flow.git" {
		t.Fatalf("url %s", shell["AFLOW_GIT_REPOSITORY_URL"])
	}
	if shell["AFLOW_RUN_CREATED_AT"] != "2026-12-14T13:04:05Z" {
		t.Fatalf("time %s", shell["AFLOW_RUN_CREATED_AT"])
	}
	git := ctx.Runtime()["git"]
	if git["branch"].Kind != "null" || git["tag"].Kind != "string" || git["ref_type"].S != "tag" {
		t.Fatalf("git %#v", git)
	}
	if ctx.Runtime()["run"]["protected"].Kind != "bool" || ctx.Runtime()["run"]["protected"].B {
		t.Fatal("protection was raised")
	}
	if ctx.Runtime()["job"]["attempt"].Kind != "null" || ctx.Runtime()["runner"]["id"].Kind != "null" {
		t.Fatal("assignment facts were invented")
	}
	if PublicTrigger("api", "") != "" || PublicTrigger("cross_project", "") != "" {
		t.Fatal("future sources were simulated")
	}
	if PublicTrigger("rerun", "refs/tags/0.5.0") != "rerun" {
		t.Fatal("rerun trigger")
	}
}

func TestMissingDefinitionStaysEmpty(t *testing.T) {
	shell := Context{PipelineID: uuid.Nil.String(), ProjectID: uuid.Nil.String(), RunID: uuid.Nil.String()}.Shell()
	if shell["AFLOW_PIPELINE_ID"] != "" || shell["AFLOW_PROJECT_ID"] != "" || shell["AFLOW_RUN_ID"] != "" {
		t.Fatalf("nil identifiers leaked: %#v", shell)
	}
	if shell["AFLOW_RUN_URL"] != "" || shell["AFLOW_SERVER_URL"] != "" {
		t.Fatalf("empty origin produced a URL: %#v", shell)
	}
}

func TestUnknownProviderAndUnsafeRefStayEmpty(t *testing.T) {
	ctx := Context{Ref: "refs/heads/../main", SHA: "0000000000000000000000000000000000000000", Provider: "gitlab", Trigger: "webhook"}
	shell := ctx.Shell()
	if shell["AFLOW_GIT_REF"] != "" || shell["AFLOW_GIT_REF_TYPE"] != "unknown" || shell["AFLOW_GIT_SHA"] != "" || shell["AFLOW_GIT_PROVIDER"] != "" || shell["AFLOW_TRIGGER"] != "webhook" {
		t.Fatalf("%#v", shell)
	}
	if strings.Contains(shell["AFLOW_ACTOR_NAME"], "@") {
		t.Fatal("email")
	}
}
