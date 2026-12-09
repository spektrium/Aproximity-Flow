package compiler

import "testing"

func TestPathGlobSemantics(t *testing.T) {
	cases := []struct {
		pattern string
		file    string
		want    bool
	}{
		{"*.go", "main.go", true},
		{"*.go", "cmd/main.go", true},
		{"*.go", "cmd/main.ts", false},
		{"/main.go", "cmd/main.go", false},
		{"/main.go", "main.go", true},
		{"cmd/*.go", "cmd/main.go", true},
		{"cmd/*.go", "cmd/internal/main.go", false},
		{"apps/**", "apps/api/main.go", true},
		{"apps/**", "other/main.go", false},
		{"**/*.sql", "db/migrations/00020_deployments.sql", true},
		{"docs/?", "docs/a", true},
		{"docs/?", "docs/ab", false},
		{"/cmd/*.go", "cmd/main.go", true},
	}
	for _, test := range cases {
		if got := MatchPath(test.pattern, test.file); got != test.want {
			t.Fatalf("MatchPath(%q, %q) = %v", test.pattern, test.file, got)
		}
	}
	filter := &PathFilter{Include: []string{"apps/**"}, Exclude: []string{"apps/**/*_test.go"}}
	if !PathSelected(filter, []string{"README.md", "apps/api/main.go"}) {
		t.Fatal("include should match one changed file")
	}
	if PathSelected(filter, []string{"apps/api/main_test.go"}) {
		t.Fatal("exclude wins")
	}
	if !PathSelected(filter, []string{"apps/old.go", "apps/new.go"}) {
		t.Fatal("rename supplies both paths")
	}
}

func TestMissingDiffStartsCIAndBlocksDeployment(t *testing.T) {
	ci, err := Compile([]byte(`
version: 2
on:
  push:
    branches: [main]
    paths:
      include: ["apps/**"]
jobs:
  build:
    image: alpine:3.22
    run: echo build
`))
	if err != nil {
		t.Fatal(err)
	}
	missing := AdmitDelivery(ci, "refs/heads/main", Diff{})
	if missing.Reason != "" || missing.Warning != "path_filter_unresolved" {
		t.Fatalf("ci admission %+v", missing)
	}
	selected := AdmitDelivery(ci, "refs/heads/main", Diff{Known: true, Files: []string{"apps/main.go"}, Source: "api"})
	if selected.Reason != "" || selected.Warning != "" {
		t.Fatalf("selected %+v", selected)
	}
	skipped := AdmitDelivery(ci, "refs/heads/main", Diff{Known: true, Files: []string{"docs/readme.md"}})
	if skipped.Reason != "path_filtered" {
		t.Fatalf("filtered %+v", skipped)
	}
	truncated := AdmitDelivery(ci, "refs/heads/main", Diff{Known: true, Truncated: true, Files: []string{"apps/main.go"}})
	if truncated.Reason != "" || truncated.Warning != "path_filter_unresolved" {
		t.Fatalf("truncated ci %+v", truncated)
	}

	deploy, err := Compile([]byte(`
version: 3
on:
  push:
    branches: [main]
    paths:
      include: ["apps/**"]
jobs:
  ship:
    image: alpine:3.22
    environment: production
    steps:
      - run: echo ship
`))
	if err != nil {
		t.Fatal(err)
	}
	blocked := AdmitDelivery(deploy, "refs/heads/main", Diff{})
	if blocked.Reason != "path_filter_unavailable" {
		t.Fatalf("deployment admission %+v", blocked)
	}
	if deploy.Jobs[0].Environment != "production" {
		t.Fatalf("environment name was not kept: %+v", deploy.Jobs[0])
	}
}

func TestPushPathFilterDoesNotGateTagTrigger(t *testing.T) {
	snapshot := Snapshot{CompilerVersion: "3", Triggers: &Triggers{
		Push: &PushTrigger{Paths: &PathFilter{Include: []string{"apps/**"}}},
		Tag:  &TagFilter{Patterns: []string{"v*"}},
	}, Jobs: []Job{{Environment: "staging"}}}
	if got := AdmitDelivery(snapshot, "refs/tags/v1", Diff{}); got != (Admission{}) {
		t.Fatalf("matched tag did not start: %+v", got)
	}
	if !PathSelected(snapshot.Triggers.Push.Paths, []string{"apps/range..test"}) {
		t.Fatal("a legal filename containing two dots was discarded")
	}
	if !MatchPath("apps/?.go", "apps/я.go") {
		t.Fatal("? should match one Unicode character")
	}
}
