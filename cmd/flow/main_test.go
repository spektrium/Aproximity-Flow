package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestLintReportsMultipleFilesAndPaths(t *testing.T) {
	dir := t.TempDir()
	valid := filepath.Join(dir, "ok.yaml")
	invalid := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(valid, []byte(`version: 2
on: {manual: true}
jobs:
  verify:
    image: alpine:3.22
    run: [echo ready, echo done]
`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(invalid, []byte("version: 2\ninvalid_key: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := run([]string{"lint", "--json", valid, invalid}, &out, &stderr); code != 1 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	var results []result
	if err := json.Unmarshal(out.Bytes(), &results); err != nil || len(results) != 2 {
		t.Fatalf("invalid result %s: %v", out.String(), err)
	}
	if results[0].Jobs != 1 || results[0].Digest == "" || len(results[1].Failures) != 1 {
		t.Fatalf("unexpected validation results %+v", results)
	}
	if diagnostic := results[1].Failures[0]; diagnostic.File != invalid || diagnostic.Field != "source.invalid_key" || diagnostic.Line != 2 {
		t.Fatalf("missing source location %+v", diagnostic)
	}
}

func TestLintPrintsExpandedMatrix(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "matrix.yaml")
	source := []byte(`version: 2
jobs:
  build:
    image: alpine:3.22
    run: echo build
  deploy:
    image: alpine:3.22
    needs: [build]
    matrix:
      stand: [test-01, test-02]
    run: echo "$STAND"
`)
	if err := os.WriteFile(file, source, 0o600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := run([]string{"lint", file}, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	text := out.String()
	for _, line := range []string{"logical jobs: 2", "expanded jobs: 3", "build: 1", "deploy: 2"} {
		if !bytes.Contains(out.Bytes(), []byte(line)) {
			t.Fatalf("missing %q in %s", line, text)
		}
	}
}

func TestHelpDoesNotRequireAPipeline(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"-h"}, {"lint", "--help"}, {"compile", "-h"}} {
		var output bytes.Buffer
		if code := run(args, &output, &output); code != 0 || !bytes.Contains(output.Bytes(), []byte("flow compile")) || bytes.Contains(output.Bytes(), []byte("supply a pipeline")) {
			t.Fatalf("%v: exit %d: %s", args, code, output.String())
		}
	}
	for _, args := range [][]string{nil, {"lint"}, {"compile", "--invalid"}} {
		var output bytes.Buffer
		if code := run(args, &output, &output); code != 2 {
			t.Fatalf("%v: exit %d: %s", args, code, output.String())
		}
	}
}
