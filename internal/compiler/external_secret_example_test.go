package compiler

import (
	"os"
	"testing"
)

func TestExternalSecretExampleCompiles(t *testing.T) {
	source, err := os.ReadFile("../../examples/docs/external-secret.yaml")
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.CompilerVersion != "3" || len(snapshot.Jobs) != 1 {
		t.Fatalf("%s jobs=%d", snapshot.CompilerVersion, len(snapshot.Jobs))
	}
}
