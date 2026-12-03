package engine

import (
	"testing"
	"time"

	"github.com/google/uuid"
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

func TestRepeatedDSTMinuteIsTwoUTCOccurrences(t *testing.T) {
	// Europe/Berlin falls back on 2026-10-25. 02:30 happens twice.
	first := time.Date(2026, 10, 25, 0, 30, 0, 0, time.UTC)
	second := time.Date(2026, 10, 25, 1, 30, 0, 0, time.UTC)
	for _, instant := range []time.Time{first, second} {
		due, err := cronDue("30 2 * * *", "Europe/Berlin", instant)
		if err != nil || !due {
			t.Fatalf("%s due %v %v", instant, due, err)
		}
	}
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	location, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	left := occurrenceKey(id, first.In(location).Truncate(time.Minute))
	right := occurrenceKey(id, second.In(location).Truncate(time.Minute))
	if left == right || left != "schedule:"+id.String()+":2026-10-25T00:30:00Z" || right != "schedule:"+id.String()+":2026-10-25T01:30:00Z" {
		t.Fatalf("keys %s %s", left, right)
	}
}
