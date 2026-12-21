package secretprovider

import "testing"

func TestNormalizePathRejectsTraversalAndEncoding(t *testing.T) {
	if _, err := NormalizePath("/infrastructure/../prod"); err == nil {
		t.Fatal("parent segment")
	}
	if _, err := NormalizePath("/infrastructure/%2e%2e/prod"); err == nil {
		t.Fatal("encoded parent")
	}
	if _, err := NormalizePath("/infrastructure//ssh"); err == nil {
		t.Fatal("repeated separators")
	}
	got, err := NormalizePath("/infrastructure/ssh")
	if err != nil || got != "/infrastructure/ssh" {
		t.Fatalf("clean path: %q %v", got, err)
	}
}

func TestPathAllowedUsesSegmentPrefix(t *testing.T) {
	prefixes := []string{"/infrastructure"}
	if !PathAllowed("/infrastructure/ssh", prefixes) || !PathAllowed("/infrastructure", prefixes) {
		t.Fatal("allowed descendants")
	}
	if PathAllowed("/infrastructure-prod", prefixes) || PathAllowed("/other", prefixes) {
		t.Fatal("string prefix must not grant a sibling path")
	}
	if PathAllowed("/infrastructure/ssh", nil) {
		t.Fatal("empty mapping denies")
	}
}
