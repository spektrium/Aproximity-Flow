package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/sysenv"
)

func TestGitConditionWaitsForTheRun(t *testing.T) {
	source := []byte(`
version: 3
name: release
jobs:
  publish:
    image: alpine:3.22
    if: git.ref_type == "tag"
    env:
      VERSION: ${{ git.tag }}
    steps:
      - name: Pack
        if: git.ref_type == "tag"
        run: test -n "$VERSION"
    artifacts:
      paths:
        - dist/${{ git.short_sha }}/app
  staging:
    image: alpine:3.22
    if: git.ref_type == "branch"
    steps:
      - name: Note
        run: "true"
`)
	snapshot, err := Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	publish := findJob(t, snapshot.Jobs, "publish")
	if !publish.IfRuntime || publish.Skip || publish.Steps[0].Skip || !publish.Steps[0].IfRuntime {
		t.Fatalf("compile decided the tag condition: %+v step %+v", publish, publish.Steps[0])
	}
	if !strings.Contains(publish.Env["VERSION"], "git.tag") || !strings.Contains(publish.Artifacts[0], "git.short_sha") {
		t.Fatalf("templates were baked into the snapshot: %#v", publish)
	}
	sha := "0123456789abcdef0123456789abcdef01234567"
	tag := sysenv.Context{
		Ref: "refs/tags/0.5.0", SHA: sha, Trigger: "webhook", Protected: true,
		RunID: uuid.New().String(), RunNumber: 4,
	}
	if err := ApplyConditions(snapshot.Jobs, ConditionEnv(snapshot.Inputs, tag.Runtime())); err != nil {
		t.Fatal(err)
	}
	publish = findJob(t, snapshot.Jobs, "publish")
	staging := findJob(t, snapshot.Jobs, "staging")
	if publish.Skip || !staging.Skip || staging.SkipReason != "condition" {
		t.Fatalf("publish skip=%v staging skip=%v reason=%s", publish.Skip, staging.Skip, staging.SkipReason)
	}
	env, _, paths, _, err := FinishTemplates(publish.Env, nil, publish.Artifacts, nil, tag.Runtime())
	if err != nil {
		t.Fatal(err)
	}
	if env["VERSION"] != "0.5.0" || paths[0] != "dist/"+sha[:sysenv.ShortSHALength]+"/app" {
		t.Fatalf("env %q path %q", env["VERSION"], paths[0])
	}
	ok, err := RuntimeConditionWith(publish.Steps[0].IfExpr, nil, RuntimeFromShell(tag.Shell()), nil, nil)
	if err != nil || !ok {
		t.Fatalf("step condition %v %v", ok, err)
	}
}

func TestSkippedConditionDropsOptionalEdge(t *testing.T) {
	jobs := []Job{
		{Name: "publish", IfRuntime: true, IfExpr: `git.ref_type == "tag"`},
		{Name: "notice", Needs: []string{"publish"}, OptionalNeeds: []string{"publish"}},
	}
	branch := sysenv.Context{Ref: "refs/heads/main", Trigger: "webhook"}
	if err := ApplyConditions(jobs, ConditionEnv(nil, branch.Runtime())); err != nil {
		t.Fatal(err)
	}
	if !jobs[0].Skip || len(jobs[1].Needs) != 0 {
		t.Fatalf("%+v %+v", jobs[0], jobs[1])
	}
	jobs[1].OptionalNeeds = nil
	jobs[1].Needs = []string{"publish"}
	jobs[0].Skip = false
	if err := ApplyConditions(jobs, ConditionEnv(nil, branch.Runtime())); err != nil {
		t.Fatal(err)
	}
	if !jobs[1].Skip || jobs[1].SkipReason != "condition" {
		t.Fatalf("required edge did not propagate: %+v", jobs[1])
	}
}

func TestAssignmentFactsStayOutOfThePlan(t *testing.T) {
	_, err := Compile([]byte(`
version: 3
jobs:
  build:
    image: alpine:3.22
    if: job.attempt > 0
    steps:
      - run: "true"
`))
	if codeOf(err) != "expression" {
		t.Fatalf("%v", err)
	}
	_, err = Compile([]byte(`
version: 3
jobs:
  build:
    image: alpine:3.22
    steps:
      - run: "true"
    artifacts:
      paths: ["dist/${{ job.id }}"]
`))
	if codeOf(err) != "expression" {
		t.Fatalf("%v", err)
	}
}

func TestFinishTemplatesKeepsStepOutputs(t *testing.T) {
	sha := "0123456789abcdef0123456789abcdef01234567"
	pinned := sysenv.Context{Ref: "refs/tags/0.5.0", SHA: sha, Trigger: "webhook"}.Runtime()
	env, steps, _, _, err := FinishTemplates(
		map[string]string{"VERSION": "${{ git.tag }}"},
		[]Step{{Env: map[string]string{"DIGEST": "${{ steps.prepared.outputs.digest }}"}}},
		nil, nil, pinned,
	)
	if err != nil {
		t.Fatal(err)
	}
	if env["VERSION"] != "0.5.0" || steps[0].Env["DIGEST"] != "${{ steps.prepared.outputs.digest }}" {
		t.Fatalf("%v %v", env, steps[0].Env)
	}
}

func TestReleaseExamplesCompile(t *testing.T) {
	paths, err := filepath.Glob("../../examples/release/*.yaml")
	if err != nil || len(paths) < 4 {
		t.Fatal(err, paths)
	}
	for _, path := range paths {
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Compile(source); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
}

func findJob(t *testing.T, jobs []Job, name string) Job {
	t.Helper()
	for _, job := range jobs {
		if job.Name == name {
			return job
		}
	}
	t.Fatalf("missing %s", name)
	return Job{}
}
