package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRecoverRequiresConfirmation(t *testing.T) {
	stderr := &bytes.Buffer{}
	if code := recoverCommand(nil, &bytes.Buffer{}, stderr, nil); code != 2 {
		t.Fatalf("code %d", code)
	}
	if !strings.Contains(stderr.String(), "--username") {
		t.Fatalf("stderr %s", stderr.String())
	}
}
