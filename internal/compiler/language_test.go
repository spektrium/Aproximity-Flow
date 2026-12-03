package compiler

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersion1DigestStaysPut(t *testing.T) {
	source, err := os.ReadFile("../../examples/pipeline.yaml")
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	const want = "c5f34ede8e059cb7ecf5a0ccd5b229ded7ba48c274a487da17bef9fd5564e30d"
	if snapshot.Digest != want {
		t.Fatalf("version 1 digest changed: %s", snapshot.Digest)
	}
}

func TestVersion2Examples(t *testing.T) {
	paths := []string{
		"hello/pipeline.yml",
		"dispatch/pipeline.yml",
		"cloudyconnect/release.yml",
		"infrastructure/opentofu.yml",
		"infrastructure/ansible.yml",
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			source, err := os.ReadFile(filepath.Join("../../examples", path))
			if err != nil {
				t.Fatal(err)
			}
			first, err := Compile(source)
			if invalid, ok := err.(*Invalid); ok {
				t.Fatalf("%s:%d %s %s", invalid.Failures[0].Field, invalid.Failures[0].Line, invalid.Failures[0].Code, invalid.Failures[0].Message)
			}
			if err != nil {
				t.Fatal(err)
			}
			second, err := Compile(source)
			if err != nil || second.Digest != first.Digest {
				t.Fatalf("digest changed %v", err)
			}
			if first.CompilerVersion != "2" || len(first.Jobs) == 0 {
				t.Fatalf("snapshot %+v", first)
			}
			if path == "dispatch/pipeline.yml" {
				if !first.ManualOnly {
					t.Fatal("dispatch must be manual only")
				}
				byName := map[string]Job{}
				for _, job := range first.Jobs {
					byName[job.Name] = job
				}
				if byName["build-prod"].Skip != true || byName["deploy-prod"].Skip != true {
					t.Fatal("production jobs should be skipped for the test default")
				}
				if byName["build-test"].Skip || strings.Join(byName["deploy-test"].Needs, ",") != "build-test" {
					t.Fatalf("test deploy %+v", byName["deploy-test"])
				}
			}
			if path == "cloudyconnect/release.yml" {
				byName := map[string]Job{}
				for _, job := range first.Jobs {
					byName[job.Name] = job
				}
				if strings.Join(byName["build-client-windows"].Needs, ",") != "build-client-linux,build-xwin,prepare" {
					t.Fatalf("windows needs %v", byName["build-client-windows"].Needs)
				}
				if byName["build-client-linux"].TimeoutSeconds != 8*60*60 {
					t.Fatalf("timeout %d", byName["build-client-linux"].TimeoutSeconds)
				}
			}
		})
	}
}

func TestManualOnlyDoesNotAdmitPush(t *testing.T) {
	source, err := os.ReadFile("../../examples/dispatch/pipeline.yml")
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.ManualOnly || AdmitWebhook(snapshot, "refs/heads/main") != "manual_only" {
		t.Fatalf("admission %+v", snapshot.Triggers)
	}
	push, err := Compile([]byte(`
version: 2
name: Push
on:
  push:
    branches: [main]
jobs:
  build:
    image: alpine:3.22
    run: echo build
`))
	if err != nil {
		t.Fatal(err)
	}
	if AdmitWebhook(push, "refs/heads/main") != "" || AdmitWebhook(push, "refs/heads/dev") != "branch_filtered" {
		t.Fatalf("push admission manual=%v triggers=%+v", push.ManualOnly, push.Triggers)
	}
	if reason := AdmitWebhook(push, "refs/heads/main"); reason == "" && push.Triggers.Paths {
		t.Fatal("paths were not declared")
	}
}

func TestPathFilterDoesNotMatchAMissingDiff(t *testing.T) {
	snapshot, err := Compile([]byte(`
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
	admission := AdmitDelivery(snapshot, "refs/heads/main", Diff{})
	if admission.Reason != "" || admission.Warning != "path_filter_unresolved" {
		t.Fatalf("admission %+v triggers %+v", admission, snapshot.Triggers)
	}
}

func TestExpressionIsNotPastedIntoTheShell(t *testing.T) {
	_, err := Compile([]byte(`
version: 2
inputs:
  name:
    type: string
    default: '"; touch /tmp/owned'
jobs:
  build:
    image: alpine:3.22
    run: echo ${{ inputs.name }}
`))
	invalid, ok := err.(*Invalid)
	if !ok || invalid.Failures[0].Code != "expression_in_script" {
		t.Fatalf("%v", err)
	}
	snapshot, err := Compile([]byte(`
version: 2
inputs:
  name:
    type: string
    default: '"; touch /tmp/owned'
jobs:
  build:
    image: alpine:3.22
    env:
      NAME: "${{ inputs.name }}"
    run: echo "$NAME"
`))
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Jobs[0].Steps[0].Run != `echo "$NAME"` || snapshot.Jobs[0].Steps[0].Env["NAME"] != `"; touch /tmp/owned` {
		t.Fatalf("%+v", snapshot.Jobs[0].Steps[0])
	}
}

func TestBooleanInputStaysBoolean(t *testing.T) {
	snapshot, err := Compile([]byte(`
version: 2
inputs:
  publish:
    type: boolean
    default: false
jobs:
  ship:
    image: alpine:3.22
    if: inputs.publish == true
    run: echo ship
`))
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Inputs[0].Value != false {
		t.Fatalf("value %#v", snapshot.Inputs[0].Value)
	}
	if !snapshot.Jobs[0].Skip || snapshot.Jobs[0].SkipReason != "condition" {
		t.Fatalf("job %+v", snapshot.Jobs[0])
	}
	again, err := CompileResolved([]byte(`
version: 2
inputs:
  publish:
    type: boolean
    default: false
jobs:
  ship:
    image: alpine:3.22
    if: inputs.publish == true
    run: echo ship
`), map[string]json.RawMessage{"publish": []byte("true")})
	if err != nil {
		t.Fatal(err)
	}
	if again.Jobs[0].Skip || again.Inputs[0].Value != true || again.Digest == snapshot.Digest {
		t.Fatalf("override %+v %s %s", again.Jobs[0], again.Digest, snapshot.Digest)
	}
	_, err = CompileResolved([]byte(`
version: 2
inputs:
  publish:
    type: boolean
    default: false
jobs:
  ship:
    image: alpine:3.22
    run: echo ship
`), map[string]json.RawMessage{"publish": []byte(`"true"`)})
	invalid, ok := err.(*Invalid)
	if !ok || invalid.Failures[0].Code != "invalid" {
		t.Fatalf("%v", err)
	}
}

func TestOptionalSkippedDependencyIsRemoved(t *testing.T) {
	snapshot, err := Compile([]byte(`
version: 2
inputs:
  build:
    type: boolean
    default: false
jobs:
  build:
    image: alpine:3.22
    if: inputs.build == true
    run: echo build
  deploy:
    image: alpine:3.22
    needs:
      - job: build
        optional: true
    run: echo deploy
`))
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.Jobs[0].Skip || len(snapshot.Jobs[1].Needs) != 0 {
		t.Fatalf("%+v %+v", snapshot.Jobs[0], snapshot.Jobs[1])
	}
}

func TestRequiredSkippedDependencyRemains(t *testing.T) {
	snapshot, err := Compile([]byte(`
version: 2
inputs:
  build:
    type: boolean
    default: false
jobs:
  build:
    image: alpine:3.22
    if: inputs.build == true
    run: echo build
  deploy:
    image: alpine:3.22
    needs: [build]
    run: echo deploy
`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(snapshot.Jobs[1].Needs, ",") != "build" {
		t.Fatalf("needs %+v", snapshot.Jobs[1])
	}
}

func TestMatrixKeepsSourceOrderAndSkipsCells(t *testing.T) {
	snapshot, err := Compile([]byte(`
version: 2
jobs:
  compile:
    image: alpine:3.22
    matrix:
      os: [linux, windows]
      arch: [amd64]
    if: matrix.os == "linux"
    env:
      OS: "${{ matrix.os }}"
    run: echo "$OS"
  pack:
    image: alpine:3.22
    needs: [compile]
    run: echo pack
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Jobs) != 3 || snapshot.Jobs[0].Name != "compile-linux-amd64" || snapshot.Jobs[1].Name != "compile-windows-amd64" {
		t.Fatalf("order %+v %+v", snapshot.Jobs[0], snapshot.Jobs[1])
	}
	if snapshot.Jobs[1].Skip != true || strings.Join(snapshot.Jobs[2].Needs, ",") != "compile-linux-amd64" {
		t.Fatalf("pack needs %+v skip %+v", snapshot.Jobs[2].Needs, snapshot.Jobs[1])
	}
	if snapshot.Jobs[0].Steps[0].Env["OS"] != "linux" {
		t.Fatalf("env %+v", snapshot.Jobs[0].Steps[0].Env)
	}
}

func TestOnIsAStringKey(t *testing.T) {
	snapshot, err := Compile([]byte("version: 2\non:\n  manual: true\njobs:\n  hello:\n    image: alpine:3.22\n    run: echo hello\n"))
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Triggers == nil || !snapshot.Triggers.Manual || !snapshot.ManualOnly {
		t.Fatalf("%+v", snapshot.Triggers)
	}
}

func TestUnknownVersionAndUnsupportedSecret(t *testing.T) {
	_, err := Compile([]byte("version: 9\njobs: {}\n"))
	invalid, ok := err.(*Invalid)
	if !ok || invalid.Failures[0].Code != "unknown_version" {
		t.Fatalf("%v", err)
	}
	_, err = Compile([]byte("version: 2\nsecrets: {}\njobs:\n  a:\n    image: alpine:3.22\n    run: echo a\n"))
	invalid, ok = err.(*Invalid)
	if !ok || invalid.Failures[0].Code != "unsupported" {
		t.Fatalf("%v", err)
	}
}

func TestAllIsNotAChoiceList(t *testing.T) {
	_, err := Compile([]byte(`
version: 2
inputs:
  components:
    type: multi_choice
    options: [api, web]
    default: all
jobs:
  build:
    image: alpine:3.22
    run: echo build
`))
	invalid, ok := err.(*Invalid)
	if !ok || invalid.Failures[0].Code != "invalid" || !strings.Contains(invalid.Failures[0].Message, "all") {
		t.Fatalf("%v", err)
	}
}

func TestStepEnvAndArtifactCollisionsAreRejected(t *testing.T) {
	_, err := Compile([]byte(`
version: 2
jobs:
  build:
    image: alpine:3.22
    steps:
      - run: echo build
        env:
          COLOR: red
`))
	invalid, ok := err.(*Invalid)
	if !ok || invalid.Failures[0].Field != "jobs.build.steps[0].env" {
		t.Fatalf("%v", err)
	}
	_, err = Compile([]byte(`
version: 2
jobs:
  one:
    image: alpine:3.22
    artifacts:
      paths: [out/file]
    run: echo one
  two:
    image: alpine:3.22
    artifacts:
      paths: [out/file]
    run: echo two
  pack:
    image: alpine:3.22
    needs: [one, two]
    run: echo pack
`))
	invalid, ok = err.(*Invalid)
	if !ok || invalid.Failures[0].Code != "artifact_collision" {
		t.Fatalf("%v", err)
	}
	_, err = Compile([]byte(`
version: 2
on:
  schedule:
    - cron: "15 3 * * *"
    - cron: "15 3 * * *"
jobs:
  tick:
    image: alpine:3.22
    run: echo tick
`))
	invalid, ok = err.(*Invalid)
	if !ok || invalid.Failures[0].Code != "duplicate" {
		t.Fatalf("%v", err)
	}
}

func TestRunAndStepsAreAmbiguous(t *testing.T) {
	_, err := Compile([]byte(`
version: 2
jobs:
  build:
    image: alpine:3.22
    run: echo build
    steps:
      - run: echo other
`))
	invalid, ok := err.(*Invalid)
	if !ok || invalid.Failures[0].Code != "ambiguous" {
		t.Fatalf("%v", err)
	}
}

func TestScheduleRefIsALookup(t *testing.T) {
	snapshot, err := Compile([]byte(`
version: 2
on:
  schedule:
    - cron: "15 3 * * *"
      ref: refs/heads/main
    - cron: "15 3 * * *"
      timezone: Europe/Moscow
      ref: refs/heads/main
jobs:
  tick:
    image: alpine:3.22
    run: echo tick
`))
	if err != nil || len(snapshot.Triggers.Schedule) != 2 || snapshot.Triggers.Schedule[0].Ref != "refs/heads/main" {
		t.Fatalf("%+v %v", snapshot.Triggers, err)
	}
	_, err = Compile([]byte(`
version: 2
on:
  schedule:
    - cron: "15 3 * * *"
      ref: refs/pull/1/head
jobs:
  tick:
    image: alpine:3.22
    run: echo tick
`))
	invalid, ok := err.(*Invalid)
	if !ok || invalid.Failures[0].Field != "on.schedule[0].ref" {
		t.Fatalf("%v", err)
	}
}

func FuzzCompile(f *testing.F) {
	f.Add([]byte("version: 1\n"))
	f.Add([]byte("version: 2\njobs:\n  a:\n    image: alpine:3.22\n    run: echo a\n"))
	f.Add([]byte("version: 2\non: true\n"))
	f.Fuzz(func(t *testing.T, source []byte) {
		if len(source) > 4096 {
			return
		}
		first, err := Compile(source)
		if err != nil {
			return
		}
		second, err := Compile(source)
		if err != nil || second.Digest != first.Digest {
			t.Fatalf("unstable %v", err)
		}
	})
}

func FuzzExpr(f *testing.F) {
	f.Add("inputs.publish == true")
	f.Add(`contains(inputs.components, "api")`)
	env := exprEnv{inputs: map[string]exprValue{
		"publish":    {kind: "bool", b: true},
		"components": {kind: "list", list: []string{"api"}},
	}}
	f.Fuzz(func(t *testing.T, source string) {
		if len(source) > 256 {
			return
		}
		_, _, _ = evalExpr(source, env)
	})
}
