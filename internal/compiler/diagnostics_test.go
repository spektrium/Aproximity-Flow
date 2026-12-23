package compiler

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestFailureJSONUsesPublicFieldNames(t *testing.T) {
	raw, err := json.Marshal(Failure{Field: "jobs.configure_after_apply", File: ".flow/pipelines/configure.yaml", Line: 12, Column: 3, Code: "invalid", Message: "Job ids use lowercase letters, digits, and hyphens.", Suggestion: "Use configure-after-apply."})
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"field", "file", "line", "column", "code", "message", "suggestion"} {
		if _, ok := body[key]; !ok {
			t.Fatalf("missing %s in %s", key, raw)
		}
	}
	if _, ok := body["Field"]; ok {
		t.Fatalf("exported Go name leaked: %s", raw)
	}
}

func TestFieldErrorsKeepLocation(t *testing.T) {
	fields := FieldErrors([]Failure{{Field: "jobs.plan.storage", Line: 8, Code: "duplicate", Message: "A storage path must be separate from other job data and artifacts."}})
	if len(fields) != 1 || fields[0].Line != 8 || fields[0].Message == "" {
		t.Fatalf("%+v", fields)
	}
}

func TestWithFileNamesTheDocument(t *testing.T) {
	err := WithFile(&Invalid{Failures: []Failure{{Field: "jobs.plan.storage", Line: 9, Code: "duplicate", Message: "A storage path must be separate from other job data and artifacts."}}}, ".flow/pipelines/duplicate-storage.yaml")
	var invalid *Invalid
	if !errors.As(err, &invalid) || invalid.Failures[0].File != ".flow/pipelines/duplicate-storage.yaml" {
		t.Fatalf("%v", err)
	}
}
