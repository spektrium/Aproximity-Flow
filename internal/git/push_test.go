package git

import "testing"

func TestPinTagCommitDereferencesAndFailsClosed(t *testing.T) {
	const commit = "0123456789abcdef0123456789abcdef01234567"
	const object = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	lightweight := pinTagCommit(commit, commit, commit, true)
	if lightweight.SHA != commit || lightweight.Unresolved || lightweight.Raced {
		t.Fatalf("lightweight %+v", lightweight)
	}
	annotated := pinTagCommit(object, "", commit, false)
	if annotated.SHA != commit || annotated.Unresolved || annotated.Raced {
		t.Fatalf("annotated %+v", annotated)
	}
	if pin := pinTagCommit(object, "", "", false); !pin.Unresolved || pin.SHA != "" {
		t.Fatalf("unresolved %+v", pin)
	}
	raced := pinTagCommit(commit, commit, object, true)
	if raced.SHA != object || !raced.Raced {
		t.Fatalf("race %+v", raced)
	}
	if !zeroSHA(strings40()) || zeroSHA(commit) {
		t.Fatal("deletion marker")
	}
}

func strings40() string {
	return "0000000000000000000000000000000000000000"
}
