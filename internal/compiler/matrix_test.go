package compiler

import (
	"fmt"
	"strings"
	"testing"
)

func TestMatrixExpandsInSortedAxisOrder(t *testing.T) {
	source := []byte(`version: 1
stages: [build]
defaults:
  image: alpine:3.22
jobs:
  compile:
    stage: build
    matrix:
      os: [linux]
      go: ["1-22", "1-23"]
    steps: [{run: echo hi}]
  pack:
    stage: build
    needs: [compile]
    steps: [{run: echo pack}]
`)
	snapshot, err := Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, job := range snapshot.Jobs {
		names = append(names, job.Name)
	}
	got := strings.Join(names, ",")
	if got != "compile-1-22-linux,compile-1-23-linux,pack" {
		t.Fatalf("names %s", got)
	}
	again, err := Compile(source)
	if err != nil || again.Digest != snapshot.Digest {
		t.Fatalf("digest %s %s %v", snapshot.Digest, again.Digest, err)
	}
	var osValues, goValues []string
	for i := 0; i < 16; i++ {
		osValues = append(osValues, fmt.Sprintf("o%02d", i))
		goValues = append(goValues, fmt.Sprintf("g%02d", i))
	}
	wide := strings.Replace(string(source), "os: [linux]", "os: ["+strings.Join(osValues, ", ")+"]", 1)
	wide = strings.Replace(wide, `go: ["1-22", "1-23"]`, "go: ["+strings.Join(goValues, ", ")+"]", 1)
	if _, err := Compile([]byte(wide)); err == nil {
		t.Fatal("oversized matrix accepted")
	}
}

func TestIncludeRejectsABranch(t *testing.T) {
	_, err := IncludeDigests([]byte("version: 1\ninclude: [main]\nstages: [build]\njobs: {}\n"))
	if err == nil {
		t.Fatal("branch accepted")
	}
}

func TestGroupsDoNotChangeEdges(t *testing.T) {
	snapshot, err := Compile([]byte(`version: 1
stages: [build, deploy]
defaults:
  image: alpine:3.22
jobs:
  api:
    stage: build
    group: backend
    steps: [{run: echo api}]
  web:
    stage: build
    group: frontend
    steps: [{run: echo web}]
  ship-api:
    stage: deploy
    group: backend
    needs: [api]
    steps: [{run: echo ship}]
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Jobs) != 3 {
		t.Fatalf("jobs %d", len(snapshot.Jobs))
	}
	byName := map[string]Job{}
	for _, job := range snapshot.Jobs {
		byName[job.Name] = job
	}
	if byName["api"].Group != "backend" || byName["web"].Group != "frontend" || byName["ship-api"].Group != "backend" {
		t.Fatalf("groups %+v", byName)
	}
	if len(byName["api"].Needs) != 0 || len(byName["web"].Needs) != 0 {
		t.Fatalf("group created edges %+v %+v", byName["api"].Needs, byName["web"].Needs)
	}
	if strings.Join(byName["ship-api"].Needs, ",") != "api" {
		t.Fatalf("needs %+v", byName["ship-api"].Needs)
	}
	if byName["api"].Stage == byName["ship-api"].Stage {
		t.Fatal("same group name collapsed two stages")
	}
}

func TestMatrixIncludeExcludeAndManualMetadata(t *testing.T) {
	snapshot, err := Compile([]byte(`version: 2
jobs:
  build:
    image: alpine:3.22
    run: echo build
  deploy:
    image: alpine:3.22
    needs: [build]
    group: stands
    manual: {blocking: false}
    environment: "${{ matrix.stand }}"
    concurrency: "${{ matrix.stand }}"
    name: "Stand ${{ matrix.stand }}"
    matrix:
      stand: [test-01, test-02]
      exclude:
        - stand: test-02
      include:
        - stand: test-03
    env:
      STAND: "${{ matrix.stand }}"
    run: echo "$STAND"
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Jobs) != 3 {
		t.Fatalf("jobs %d", len(snapshot.Jobs))
	}
	var got []string
	for _, job := range snapshot.Jobs {
		if job.LogicalName != "deploy" {
			continue
		}
		got = append(got, job.Name+"="+job.InstanceKey+"/"+job.Environment+"/"+job.Concurrency+"/"+job.Display+"/"+job.Matrix["stand"])
		if job.Group != "stands" || !job.Manual || !job.Optional {
			t.Fatalf("manual group %+v", job)
		}
		if job.Steps[0].Env["STAND"] != job.InstanceKey {
			t.Fatalf("env %+v", job.Steps[0].Env)
		}
		if strings.Join(job.Needs, ",") != "build" {
			t.Fatalf("needs %+v", job.Needs)
		}
	}
	want := "deploy-test-01=test-01/test-01/test-01/Stand test-01/test-01,deploy-test-03=test-03/test-03/test-03/Stand test-03/test-03"
	if strings.Join(got, ",") != want {
		t.Fatalf("instances %s", strings.Join(got, ","))
	}
}

func TestMatrixRejectsEmptyDuplicateDynamicAndPartialRows(t *testing.T) {
	cases := []struct {
		name string
		yaml string
		code string
	}{
		{"empty", "version: 2\njobs:\n  t:\n    image: alpine:3.22\n    matrix:\n      os: [linux]\n      exclude: [{os: linux}]\n    run: echo t\n", "invalid"},
		{"duplicate", "version: 2\njobs:\n  t:\n    image: alpine:3.22\n    matrix:\n      os: [linux]\n      include: [{os: linux}]\n    run: echo t\n", "duplicate"},
		{"dynamic", "version: 2\njobs:\n  t:\n    image: alpine:3.22\n    matrix:\n      from: environments\n    run: echo t\n", "unsupported"},
		{"axes", "version: 2\njobs:\n  t:\n    image: alpine:3.22\n    matrix:\n      axes: {os: [linux]}\n    run: echo t\n", "unsupported"},
		{"partial", "version: 2\njobs:\n  t:\n    image: alpine:3.22\n    matrix:\n      os: [linux]\n      arch: [amd64]\n      exclude: [{os: linux}]\n    run: echo t\n", "invalid"},
		{"parallel", "version: 2\njobs:\n  t:\n    image: alpine:3.22\n    matrix:\n      os: [linux]\n      max_parallel: 1\n    run: echo t\n", "unsupported"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Compile([]byte(tc.yaml))
			invalid, ok := err.(*Invalid)
			if !ok || len(invalid.Failures) == 0 || invalid.Failures[0].Code != tc.code {
				t.Fatalf("%v", err)
			}
		})
	}
}

func TestMatrixProductOrderAndVersion3Context(t *testing.T) {
	snapshot, err := Compile([]byte(`version: 3
jobs:
  test:
    image: alpine:3.22
    matrix:
      os: [ubuntu-22, ubuntu-24]
      database: [postgres-16, postgres-17]
      exclude:
        - os: ubuntu-22
          database: postgres-17
      include:
        - os: debian-12
          database: postgres-16
    runner:
      tags: ["db-${{ matrix.database }}"]
    workdir: "src/${{ matrix.os }}"
    steps:
      - run: echo "$OS $DATABASE"
        workdir: "cases/${{ matrix.database }}"
`))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, job := range snapshot.Jobs {
		names = append(names, job.Name)
		if job.Tags[0] != "db-"+job.Matrix["database"] || job.Workdir != "src/"+job.Matrix["os"] {
			t.Fatalf("context %+v", job)
		}
		if job.Steps[0].Workdir != "cases/"+job.Matrix["database"] {
			t.Fatalf("step %+v", job.Steps[0])
		}
		if job.Env["OS"] != job.Matrix["os"] || job.Env["DATABASE"] != job.Matrix["database"] {
			t.Fatalf("shell %+v", job.Env)
		}
	}
	want := "test-debian-12-postgres-16,test-ubuntu-22-postgres-16,test-ubuntu-24-postgres-16,test-ubuntu-24-postgres-17"
	if strings.Join(names, ",") != want {
		t.Fatalf("names %s", strings.Join(names, ","))
	}
	again, err := Compile([]byte(`version: 3
jobs:
  test:
    image: alpine:3.22
    matrix:
      os: [ubuntu-22, ubuntu-24]
      database: [postgres-16, postgres-17]
      exclude:
        - os: ubuntu-22
          database: postgres-17
      include:
        - os: debian-12
          database: postgres-16
    runner:
      tags: ["db-${{ matrix.database }}"]
    workdir: "src/${{ matrix.os }}"
    steps:
      - run: echo "$OS $DATABASE"
        workdir: "cases/${{ matrix.database }}"
`))
	if err != nil || again.Digest != snapshot.Digest {
		t.Fatalf("digest %v", err)
	}
}

func TestMatrixSizeLimits(t *testing.T) {
	for _, count := range []int{10, 50, 100} {
		t.Run(fmt.Sprintf("%d", count), func(t *testing.T) {
			snapshot, err := Compile(matrixSource(count))
			if err != nil {
				t.Fatal(err)
			}
			if len(snapshot.Jobs) != count {
				t.Fatalf("jobs %d", len(snapshot.Jobs))
			}
			if snapshot.Jobs[0].Name != "deploy-s000" || snapshot.Jobs[count-1].InstanceKey != fmt.Sprintf("s%03d", count-1) {
				t.Fatalf("ends %s %s", snapshot.Jobs[0].Name, snapshot.Jobs[count-1].InstanceKey)
			}
		})
	}
	if _, err := Compile(matrixSource(200)); err == nil {
		t.Fatal("200 combinations accepted")
	}
}

func TestMatrixCycleAndFanIn(t *testing.T) {
	_, err := Compile([]byte(`version: 1
stages: [test]
defaults: {image: alpine:3.22}
jobs:
  loop:
    stage: test
    matrix: {os: [linux]}
    needs: [loop]
    steps: [{run: echo loop}]
`))
	if err == nil {
		t.Fatal("cycle accepted")
	}
	snapshot, err := Compile([]byte(`version: 1
stages: [test]
defaults: {image: alpine:3.22}
jobs:
  probe:
    stage: test
    matrix:
      os: [linux, windows]
    steps: [{run: echo probe}]
  join:
    stage: test
    needs: [probe]
    steps: [{run: echo join}]
`))
	if err != nil {
		t.Fatal(err)
	}
	var join Job
	for _, job := range snapshot.Jobs {
		if job.Name == "join" {
			join = job
		}
	}
	if strings.Join(join.Needs, ",") != "probe-linux,probe-windows" {
		t.Fatalf("fan-in %+v", join.Needs)
	}
}

func matrixSource(count int) []byte {
	var b strings.Builder
	b.WriteString("version: 1\nstages: [test]\ndefaults:\n  image: alpine:3.22\njobs:\n  deploy:\n    stage: test\n    matrix:\n      stand:\n")
	for i := 0; i < count; i++ {
		fmt.Fprintf(&b, "        - s%03d\n", i)
	}
	b.WriteString("    steps: [{run: echo hi}]\n")
	return []byte(b.String())
}
