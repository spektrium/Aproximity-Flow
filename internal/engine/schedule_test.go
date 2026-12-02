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

func TestCronSkipsTheSpringForwardGap(t *testing.T) {
	gap := time.Date(2026, 3, 29, 0, 30, 0, 0, time.UTC)
	due, err := cronDue("30 2 * * *", "Europe/Berlin", gap)
	if err != nil || due {
		t.Fatalf("gap hour %v %v", due, err)
	}
	spring := time.Date(2026, 3, 29, 1, 0, 0, 0, time.UTC)
	due, err = cronDue("0 3 * * *", "Europe/Berlin", spring)
	if err != nil || !due {
		t.Fatalf("after spring forward %v %v", due, err)
	}
	winter := time.Date(2026, 1, 2, 1, 30, 0, 0, time.UTC)
	due, err = cronDue("30 2 * * *", "Europe/Berlin", winter)
	if err != nil || !due {
		t.Fatalf("winter %v %v", due, err)
	}
	next, err := nextCron("15 3 * * *", "UTC", time.Date(2026, 12, 2, 3, 15, 0, 0, time.UTC))
	if err != nil || !next.Equal(time.Date(2026, 12, 3, 3, 15, 0, 0, time.UTC)) {
		t.Fatalf("next %v %v", next, err)
	}
}
