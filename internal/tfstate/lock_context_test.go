package tfstate

import (
	"testing"
	"time"
)

func TestApplyLockContextKeepsSafeFields(t *testing.T) {
	item := State{}
	applyLockContext(&item, []byte(`{"ID":"11111111-1111-1111-1111-111111111111","Who":"runner@host","Operation":"OperationTypePlan","Created":"2026-12-22T10:00:00Z","Path":"secret/path","Info":"hidden"}`))
	if item.LockWho != "runner@host" || item.LockOperation != "OperationTypePlan" {
		t.Fatalf("%+v", item)
	}
	if item.LockCreated == nil || !item.LockCreated.Equal(time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("created %+v", item.LockCreated)
	}
}

func TestApplyLockContextIgnoresInvalidPayload(t *testing.T) {
	item := State{}
	applyLockContext(&item, []byte(`not-json`))
	if item.LockWho != "" || item.LockOperation != "" || item.LockCreated != nil {
		t.Fatalf("%+v", item)
	}
}
