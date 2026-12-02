package compiler

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestGoldenExample(t *testing.T) {
	source, err := os.ReadFile("../../examples/pipeline.yaml")
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.CompilerVersion != Version || snapshot.Name != "Example" || snapshot.Digest == "" {
		t.Fatalf("snapshot %+v", snapshot)
	}
	if strings.Join(snapshot.Stages, ",") != "build,test,deploy" {
		t.Fatalf("stages %v", snapshot.Stages)
	}
	if len(snapshot.Jobs) != 3 || snapshot.Jobs[0].Name != "build" || len(snapshot.Jobs[0].Needs) != 0 {
		t.Fatalf("build %+v", snapshot.Jobs[0])
	}
	if snapshot.Jobs[1].Name != "test" || strings.Join(snapshot.Jobs[1].Needs, ",") != "build" {
		t.Fatalf("test %+v", snapshot.Jobs[1])
	}
	deploy := snapshot.Jobs[2]
	if deploy.Name != "deploy" || !deploy.Manual || deploy.Optional || strings.Join(deploy.Needs, ",") != "test" {
		t.Fatalf("deploy %+v", deploy)
	}
	if deploy.TimeoutSeconds != 3600 || deploy.Image != "alpine:3.22" || deploy.Steps[0].Run != "echo deploy-demo" {
		t.Fatalf("defaults %+v", deploy)
	}
	again, err := Compile(source)
	if err != nil || again.Digest != snapshot.Digest {
		t.Fatalf("digest changed %s %s %v", snapshot.Digest, again.Digest, err)
	}
}

func TestExplicitEmptyNeedsReplaceImplicitStageEdges(t *testing.T) {
	snapshot, err := Compile([]byte(`
version: 1
stages: [build, test]
jobs:
  build:
    stage: build
    image: alpine:3.22
    steps: [{run: echo build}]
  test:
    stage: test
    needs: []
    image: alpine:3.22
    steps: [{run: echo test}]
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Jobs[1].Needs) != 0 {
		t.Fatalf("needs %+v", snapshot.Jobs[1].Needs)
	}
}

func TestImplicitNeedsUseThePreviousStage(t *testing.T) {
	snapshot, err := Compile([]byte(`
version: 1
defaults:
  image: alpine:3.22
stages: [build, test]
jobs:
  beta:
    stage: build
    steps: [{run: echo b}]
  alpha:
    stage: build
    steps: [{run: echo a}]
  check:
    stage: test
    steps: [{run: echo c}]
`))
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Jobs[0].Name != "alpha" || snapshot.Jobs[1].Name != "beta" {
		t.Fatalf("order %+v %+v", snapshot.Jobs[0].Name, snapshot.Jobs[1].Name)
	}
	if strings.Join(snapshot.Jobs[2].Needs, ",") != "alpha,beta" {
		t.Fatalf("needs %v", snapshot.Jobs[2].Needs)
	}
}

func TestDuplicateKey(t *testing.T) {
	_, err := Compile([]byte(`
version: 1
version: 1
stages: [build]
jobs:
  build:
    stage: build
    image: alpine:3.22
    steps: [{run: echo}]
`))
	invalid, ok := err.(*Invalid)
	if !ok || invalid.Failures[0].Code != "duplicate" {
		t.Fatalf("%v", err)
	}
}

func TestAliasLimit(t *testing.T) {
	var body strings.Builder
	body.WriteString("version: 1\nstages: [build]\ndefaults:\n  image: alpine:3.22\njobs:\n  j0: &job\n    stage: build\n    steps: [{run: echo}]\n")
	for i := 1; i <= MaxAliases+1; i++ {
		body.WriteString(fmt.Sprintf("  j%d: *job\n", i))
	}
	_, err := Compile([]byte(body.String()))
	invalid, ok := err.(*Invalid)
	if !ok || invalid.Failures[0].Code != "too_many_aliases" {
		t.Fatalf("%v", err)
	}
}

func TestCycle(t *testing.T) {
	_, err := Compile([]byte(`
version: 1
stages: [build]
defaults:
  image: alpine:3.22
jobs:
  alpha:
    stage: build
    needs: [beta]
    steps: [{run: echo a}]
  beta:
    stage: build
    needs: [alpha]
    steps: [{run: echo b}]
`))
	invalid, ok := err.(*Invalid)
	if !ok || invalid.Failures[0].Code != "cycle" || !strings.Contains(invalid.Failures[0].Message, "alpha") {
		t.Fatalf("%v", err)
	}
}

func TestOptionalManualCannotBlockARequiredJob(t *testing.T) {
	_, err := Compile([]byte(`
version: 1
stages: [build, test]
defaults:
  image: alpine:3.22
jobs:
  gate:
    stage: build
    when: manual
    optional: true
    steps: [{run: echo gate}]
  ship:
    stage: test
    steps: [{run: echo ship}]
`))
	invalid, ok := err.(*Invalid)
	if !ok || invalid.Failures[0].Code != "optional_manual" {
		t.Fatalf("%v", err)
	}
	snapshot, err := Compile([]byte(`
version: 1
stages: [build, test]
defaults:
  image: alpine:3.22
jobs:
  gate:
    stage: build
    when: manual
    optional: true
    steps: [{run: echo gate}]
  ship:
    stage: test
    needs: []
    steps: [{run: echo ship}]
`))
	if err != nil || len(snapshot.Jobs[1].Needs) != 0 || !snapshot.Jobs[0].Optional {
		t.Fatalf("detached optional %+v %v", snapshot, err)
	}
}

func TestAllowFailureWarns(t *testing.T) {
	snapshot, err := Compile([]byte(`
version: 1
stages: [build, test]
defaults:
  image: alpine:3.22
jobs:
  build:
    stage: build
    allow_failure: true
    steps: [{run: echo build}]
  test:
    stage: test
    needs: [build]
    steps: [{run: echo test}]
`))
	if err != nil || len(snapshot.Warnings) != 1 || snapshot.Warnings[0].Code != "allow_failure_satisfies" {
		t.Fatalf("%+v %v", snapshot.Warnings, err)
	}
}

func TestUnknownKeyAndDepthAndSize(t *testing.T) {
	_, err := Compile([]byte("version: 1\nscript: echo\nstages: [build]\njobs: {}\n"))
	invalid, ok := err.(*Invalid)
	if !ok || invalid.Failures[0].Code != "unknown" {
		t.Fatalf("%v", err)
	}
	nested := "version: 1\n"
	for i := 0; i < MaxDepth+2; i++ {
		nested += strings.Repeat(" ", i) + "a:\n"
	}
	if _, err := Compile([]byte(nested)); err == nil {
		t.Fatal("deep document accepted")
	}
	if _, err := Compile(bytesRepeat(MaxSource + 1)); err == nil {
		t.Fatal("large document accepted")
	}
}

func bytesRepeat(n int) []byte {
	return []byte(strings.Repeat("a", n))
}
