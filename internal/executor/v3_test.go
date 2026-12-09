package executor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/runctx"
)

func TestPlanHooksAndShellBoundary(t *testing.T) {
	root := t.TempDir()
	secret := t.TempDir()
	local := &runctx.Local{Root: root, Secret: secret}
	t.Cleanup(func() { _ = local.Cleanup(context.Background()) })
	snapshot := compileJob(t, `
version: 3
name: Hooks
defaults:
  image: alpine:3.22
  before:
    - name: before
      run: echo before > marker
  after:
    - name: after
      run: echo after >> marker
  finally:
    - name: finally
      run: echo finally >> marker
jobs:
  work:
    steps:
      - name: write
        run: echo main >> marker
      - name: exported
        env:
          FOO: from-env
        run: echo "$FOO" > foo
      - name: isolated
        run: printf %s "$FOO" > isolated
      - name: file
        run: cat foo
`)
	report := RunPlan(context.Background(), local, Plan{Steps: snapshot.Jobs[0].Steps, Shell: "sh", FinallyTimeout: time.Second})
	if report.Status != "succeeded" {
		t.Fatalf("status %s %s records %+v", report.Status, report.Error, report.Records)
	}
	body, err := os.ReadFile(filepath.Join(root, "marker"))
	if err != nil || string(body) != "before\nmain\nafter\nfinally\n" {
		t.Fatalf("marker %q %v", body, err)
	}
	foo, _ := os.ReadFile(filepath.Join(root, "foo"))
	isolated, _ := os.ReadFile(filepath.Join(root, "isolated"))
	if string(foo) != "from-env\n" || string(isolated) != "" {
		t.Fatalf("env crossed a process: foo %q isolated %q", foo, isolated)
	}
	if !hasEvent(report, "hook.started") || !hasEvent(report, "step.completed") {
		t.Fatalf("events %+v", report.Events)
	}
}

func TestPlanFinallyOnFailureCancelAndTimeout(t *testing.T) {
	root := t.TempDir()
	local := &runctx.Local{Root: root, Secret: t.TempDir()}
	failed := compileJob(t, `
version: 3
jobs:
  work:
    image: alpine:3.22
    steps:
      - name: fail
        run: echo no && exit 1
    finally:
      - name: finally
        run: echo cleaned > cleaned
`)
	report := RunPlan(context.Background(), local, Plan{Steps: failed.Jobs[0].Steps, FinallyTimeout: time.Second})
	if report.Status != "failed" || !stringsContains(report.Error, "command failed") {
		t.Fatalf("failure %+v", report)
	}
	if _, err := os.Stat(filepath.Join(root, "cleaned")); err != nil {
		t.Fatal("finally did not run after failure")
	}
	phases := map[string]bool{}
	for _, record := range report.Records {
		if record.Phase == "after" {
			t.Fatal("after ran after a failure")
		}
		phases[record.Phase] = true
	}
	if !phases["finally"] {
		t.Fatal("finally record missing")
	}

	root = t.TempDir()
	local = &runctx.Local{Root: root, Secret: t.TempDir()}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	canceled := compileJob(t, `
version: 3
jobs:
  work:
    image: alpine:3.22
    steps:
      - name: main
        run: echo main
    finally:
      - name: finally
        run: echo still > still
`)
	report = RunPlan(ctx, local, Plan{Steps: canceled.Jobs[0].Steps, FinallyTimeout: time.Second})
	if report.Status != "canceled" {
		t.Fatalf("cancel %s %s", report.Status, report.Error)
	}
	if _, err := os.Stat(filepath.Join(root, "still")); err != nil {
		t.Fatal("finally did not run after cancel")
	}

	root = t.TempDir()
	local = &runctx.Local{Root: root, Secret: t.TempDir()}
	timeout := compileJob(t, `
version: 3
jobs:
  work:
    image: alpine:3.22
    steps:
      - name: main
        run: echo ok
    finally:
      - name: slow
        run: sleep 5
`)
	report = RunPlan(context.Background(), local, Plan{Steps: timeout.Jobs[0].Steps, FinallyTimeout: 200 * time.Millisecond})
	if report.Status != "failed" || !stringsContains(report.Error, "finally failed") {
		t.Fatalf("finally timeout %s %s", report.Status, report.Error)
	}
}

func TestPlanDoesNotRepeatFinishedOrUnknownSteps(t *testing.T) {
	root := t.TempDir()
	local := &runctx.Local{Root: root, Secret: t.TempDir()}
	snapshot := compileJob(t, `
version: 3
jobs:
  work:
    image: alpine:3.22
    steps:
      - id: one
        name: one
        run: echo one >> count
      - id: two
        name: two
        run: echo two >> count
`)
	first := RunPlan(context.Background(), local, Plan{Steps: snapshot.Jobs[0].Steps})
	if first.Status != "succeeded" {
		t.Fatal(first.Error)
	}
	second := RunPlan(context.Background(), local, Plan{Steps: snapshot.Jobs[0].Steps, Prior: first.Records})
	body, _ := os.ReadFile(filepath.Join(root, "count"))
	if string(body) != "one\ntwo\n" {
		t.Fatalf("finished steps ran again: %q", body)
	}
	if second.Status != "succeeded" {
		t.Fatal(second.Status)
	}
	unknown := snapshot.Jobs[0].Steps
	report := RunPlan(context.Background(), local, Plan{Steps: unknown, Prior: []StepState{
		{ID: unknown[0].ExecutionID, Status: "succeeded"},
		{ID: unknown[1].ExecutionID, Status: "started", SideEffect: "unknown"},
	}})
	if report.Status != "unknown" {
		t.Fatalf("unknown restart %s", report.Status)
	}
	body, _ = os.ReadFile(filepath.Join(root, "count"))
	if string(body) != "one\ntwo\n" {
		t.Fatalf("unknown step was repeated: %q", body)
	}
}

func TestPlanOutputsAndSecretUnavailable(t *testing.T) {
	root := t.TempDir()
	local := &runctx.Local{Root: root, Secret: t.TempDir()}
	snapshot := compileJob(t, `
version: 3
jobs:
  work:
    image: alpine:3.22
    steps:
      - id: build
        name: build
        run: echo digest=abc > "$AFLOW_OUTPUT"
        outputs:
          digest:
            type: string
      - name: use
        env:
          DIGEST: ${{ steps.build.outputs.digest }}
        run: printf %s "$DIGEST" > got
`)
	report := RunPlan(context.Background(), local, Plan{Steps: snapshot.Jobs[0].Steps})
	if report.Status != "succeeded" {
		t.Fatalf("%s %s", report.Status, report.Error)
	}
	got, _ := os.ReadFile(filepath.Join(root, "got"))
	if string(got) != "abc" {
		t.Fatalf("output %q", got)
	}
	secret := compileJob(t, `
version: 3
jobs:
  work:
    image: alpine:3.22
    steps:
      - uses: secret.file@1
        with:
          value: ${{ secrets.TOKEN }}
          name: token
`)
	report = RunPlan(context.Background(), local, Plan{Steps: secret.Jobs[0].Steps})
	if report.Status != "failed" || !stringsContains(report.Error, "secret TOKEN") {
		t.Fatalf("secret %s %s", report.Status, report.Error)
	}
}

func compileJob(t *testing.T, source string) compiler.Snapshot {
	t.Helper()
	snapshot, err := compiler.Compile([]byte(source))
	if invalid, ok := err.(*compiler.Invalid); ok {
		t.Fatalf("%s %s", invalid.Failures[0].Code, invalid.Failures[0].Message)
	}
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func hasEvent(report Report, kind string) bool {
	for _, event := range report.Events {
		if event.Kind == kind {
			return true
		}
	}
	return false
}

func stringsContains(text, part string) bool {
	return len(text) >= len(part) && (text == part || len(part) == 0 || contains(text, part))
}

func contains(text, part string) bool {
	for i := 0; i+len(part) <= len(text); i++ {
		if text[i:i+len(part)] == part {
			return true
		}
	}
	return false
}

func TestRuntimeConditionDistinguishesFalseAndMissingOutput(t *testing.T) {
	for _, tc := range []struct {
		name, condition, jobStatus, stepStatus string
	}{
		{"false", "false", "succeeded", "skipped"},
		{"missing", "steps.prepare.outputs.value == 'ready'", "failed", "failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			local := &runctx.Local{Root: t.TempDir(), Secret: t.TempDir()}
			report := RunPlan(t.Context(), local, Plan{Steps: []compiler.Step{{
				ExecutionID: "guard", Action: "run", Run: "exit 2", IfRuntime: true, IfExpr: tc.condition,
			}}})
			if report.Status != tc.jobStatus || len(report.Records) != 1 || report.Records[0].Status != tc.stepStatus {
				t.Fatalf("unexpected report %+v", report)
			}
			if tc.stepStatus == "failed" && !strings.Contains(report.Error, "runtime condition") {
				t.Fatalf("missing condition diagnostic %q", report.Error)
			}
		})
	}
}
