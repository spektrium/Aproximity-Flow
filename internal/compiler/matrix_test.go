package compiler

import (
	"fmt"
	"os"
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
	for _, count := range []int{10, 50, 100, 127, 128} {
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

func TestMatrixModuleArguments(t *testing.T) {
	const source = `version: 3
jobs:
  deploy:
    image: alpine:3.22
    matrix: {stand: [east, west]}
    steps:
      - uses: ansible.playbook@1
        with:
          playbook: site.yml
          limit: "${{ matrix.stand }}"
`
	snap, err := Compile([]byte(source))
	if err != nil {
		t.Fatalf("%+v", err.(*Invalid).Failures)
	}
	for _, job := range snap.Jobs {
		args := job.Steps[0].With
		if args["limit"] != job.InstanceKey || args["playbook"] != "site.yml" {
			t.Errorf("%s: %+v", job.Name, args)
		}
	}
	if _, err := Compile([]byte(strings.Replace(source, "matrix.stand", "matrix.typo", 1))); err == nil {
		t.Error("unresolved module argument accepted")
	}
}

func TestPinnedMatrix(t *testing.T) {
	compileWith := func(source []byte, count int) (Snapshot, error) {
		snap, err := Compile(source)
		if err != nil {
			t.Fatal(err)
		}
		var parent strings.Builder
		fmt.Fprintf(&parent, "version: 1\nstages: [test]\ninclude: [%s]\njobs:\n", snap.Digest)
		for i := 0; i < count; i++ {
			fmt.Fprintf(&parent, "  plain%d: {stage: test, image: alpine, steps: [{run: echo ok}]}\n", i)
		}
		return CompileWith([]byte(parent.String()), map[string][]byte{snap.Digest: source})
	}
	child := []byte(strings.Replace(string(matrixSource(128)), "    matrix:", "    group: stands\n    matrix:", 1))
	for _, count := range []int{31, 32, 33} {
		snap, err := compileWith(child, count)
		if count == 33 {
			if err == nil {
				t.Error("accepted 161 jobs")
			}
			continue
		}
		if err != nil || len(snap.Jobs) != 128+count {
			t.Fatalf("jobs=%d err=%v", len(snap.Jobs), err)
		}
		first := snap.Jobs[0]
		if first.Group != "stands" || first.LogicalName != "deploy" || first.InstanceKey != "s000" || first.Matrix["stand"] != "s000" {
			t.Error("included instance lost metadata")
		}
	}
	if _, err := compileWith([]byte("version: 2\njobs: {ship: {image: alpine, environment: staging, run: echo ok}}"), 1); err == nil {
		t.Error("v1 cannot retain v2 deployment policy")
	}
}

func TestMatrixInvalidCombinations(t *testing.T) {
	for _, matrix := range []string{
		"{}", "{a: []}", "{a: [x, x]}", "{a: [x], a: [y]}", "{a: [x], exclude: [{a: x}]}",
		"{a: [x,y], exclude: [{a: x}, {a: x}]}", "{a: [x], include: [{a: x}]}",
		"{a: [x], include: [{b: x}]}", "{a: [x], b: [y], include: [{a: z}]}",
		"{a: [a-b, a], b: [c, b-c]}", "{a: [white space]}", "{a: [город]}", "{a: [name!]}", "{a: [12345678901234567x]}",
		"{a: [true]}", "{a: [12]}", "{a: [null]}", "{a: [x], from: env}", "{a: [x], fail_fast: true}",
	} {
		_, err := Compile([]byte("version: 3\njobs:\n  demo:\n    image: alpine\n    matrix: " + matrix + "\n    steps: [{run: echo ok}]\n"))
		if err == nil {
			t.Errorf("accepted %s", matrix)
		}
	}
}

func BenchmarkMatrix128(b *testing.B) {
	source := matrixSource(128)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Compile(source); err != nil {
			b.Fatal(err)
		}
	}
}

func TestMatrixProductBudget(t *testing.T) {
	// 129 rows minus one valid exclude still fits. Do not reject on raw size.
	values := func(n int) string {
		var items []string
		for i := range n {
			items = append(items, fmt.Sprintf("v%d", i))
		}
		return "[" + strings.Join(items, ",") + "]"
	}
	for _, v := range []int{1, 2, 3} {
		check := func(body string) (Snapshot, error) {
			return Compile([]byte(fmt.Sprintf("version: %d\nstages: [test]\njobs:\n  probe:\n    stage: test\n    image: alpine\n    matrix: {%s}\n    steps: [{run: echo ok}]\n", v, body)))
		}
		matrix := "a: " + values(43) + ", b: " + values(3)
		if snap, err := check(matrix + ", exclude: [{a: v0, b: v2}]"); err != nil || len(snap.Jobs) != 128 {
			t.Fatalf("v%d expected 128 jobs: %v", v, err)
		}
		for _, body := range []string{matrix, fmt.Sprintf("a: %[1]s, b: %[1]s, c: %[1]s, d: %[1]s", values(128))} {
			_, err := check(body)
			inv, ok := err.(*Invalid)
			if !ok || inv.Failures[0].Code != "limit" || inv.Failures[0].Line != 7 {
				t.Fatalf("v%d product bound: %#v", v, err)
			}
		}
	}
}

func TestApprovedPlanHasOneTargetEnvironment(t *testing.T) {
	raw, err := os.ReadFile("../../examples/v3/approved-infrastructure-plan.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{
		strings.Replace(string(raw), "  plan:\n", "  plan:\n    environment: elsewhere\n", 1),
		strings.Replace(string(raw), "    environment: lab", "    matrix: {target: [east, west]}\n    environment: \"${{ matrix.target }}\"", 1),
	} {
		_, err := Compile([]byte(src))
		if inv, ok := err.(*Invalid); !ok || inv.Failures[0].Code != "infrastructure_plan" {
			t.Fatalf("expected a plan binding error: %#v", err)
		}
	}
}
