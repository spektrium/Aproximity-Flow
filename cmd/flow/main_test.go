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
