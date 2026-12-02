package compiler

import (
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
	wide := strings.Replace(string(source), "os: [linux]", "os: [linux, windows, darwin, alpine]", 1)
	wide = strings.Replace(wide, `go: ["1-22", "1-23"]`, `go: ["1-22", "1-23", "1-24", "1-25", "1-26"]`, 1)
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
