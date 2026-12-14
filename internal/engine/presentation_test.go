package engine

import "testing"

func TestPresentationKeySeparatesStagesAndMatrix(t *testing.T) {
	if presentationKey("deploy", "backend", "api") != "deploy/backend" {
		t.Fatal("group should win over the logical name")
	}
	if presentationKey("build", "backend", "") == presentationKey("deploy", "backend", "") {
		t.Fatal("the same group name in another stage must stay distinct")
	}
	if presentationKey("test", "", "probe") != "test/matrix/probe" {
		t.Fatal("matrix instances cluster by logical name")
	}
	if presentationKey("test", "", "") != "" {
		t.Fatal("an ordinary job has no cluster key")
	}
}
