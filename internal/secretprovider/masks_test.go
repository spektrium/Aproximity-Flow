package secretprovider

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestAttemptMasksSurviveLongJobs(t *testing.T) {
	store := &Store{}
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	store.Now = func() time.Time { return now }
	id := uuid.New()
	store.RememberMasks(id, []string{"external-canary-value"})
	now = now.Add(16 * time.Minute)
	got := store.AttemptMasks(id)
	if len(got) != 1 || got[0] != "external-canary-value" {
		t.Fatalf("masks expired while the attempt was still live: %#v", got)
	}
	store.ForgetAttempt(id)
	if got := store.AttemptMasks(id); len(got) != 0 {
		t.Fatalf("masks remained after the attempt closed: %#v", got)
	}
}
