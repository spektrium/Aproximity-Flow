package engine

import (
	"testing"
	"time"
)

func TestCronMatchesTheCurrentMinuteOnly(t *testing.T) {
	now := time.Date(2026, 12, 2, 3, 15, 40, 0, time.UTC)
	due, err := cronDue("15 3 * * *", "UTC", now)
	if err != nil || !due {
		t.Fatalf("due %v %v", due, err)
	}
	due, err = cronDue("16 3 * * *", "UTC", now)
	if err != nil || due {
		t.Fatalf("other minute %v %v", due, err)
	}
	due, err = cronDue("15 3 * * 1-5", "UTC", now)
	if err != nil || !due {
		t.Fatalf("weekday %v %v", due, err)
	}
	if _, err := cronDue("15 3 * * *", "Not/AZone", now); err == nil {
		t.Fatal("unknown timezone accepted")
	}
}
