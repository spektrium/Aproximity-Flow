package engine

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/compiler"
)

// TickSchedules starts due version 2 schedules from the latest snapshot of each project.
// A missed minute is not replayed. The idempotency key stops a second start in the same minute.
func (s *Store) TickSchedules(ctx context.Context, log *slog.Logger) {
	rows, err := s.Pool.Query(ctx, `
		SELECT DISTINCT ON (project_id) project_id, created_by, compiled
		FROM pipeline_snapshots
		ORDER BY project_id, created_at DESC`)
	if err != nil {
		if log != nil && ctx.Err() == nil {
			log.Error("schedule", "error", err.Error())
		}
		return
	}
	defer rows.Close()
	type saved struct {
		project uuid.UUID
		actor   uuid.UUID
		raw     []byte
	}
	var items []saved
	for rows.Next() {
		var item saved
		if err := rows.Scan(&item.project, &item.actor, &item.raw); err != nil {
			if log != nil {
				log.Error("schedule", "error", err.Error())
			}
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		if log != nil {
			log.Error("schedule", "error", err.Error())
		}
		return
	}
	now := s.now()
	for _, item := range items {
		var snapshot compiler.Snapshot
		if json.Unmarshal(item.raw, &snapshot) != nil || snapshot.Triggers == nil {
			continue
		}
		for _, schedule := range snapshot.Triggers.Schedule {
			due, err := cronDue(schedule.Cron, schedule.Timezone, now)
			if err != nil || !due {
				continue
			}
			zone := now
			if location, err := time.LoadLocation(schedule.Timezone); err == nil {
				zone = now.In(location)
			}
			key := "schedule:" + item.project.String() + ":" + strings.ReplaceAll(schedule.Cron, " ", "_") + ":" + zone.Format("2006-01-02T15:04")
			if _, _, err := s.CreateRun(ctx, item.actor, item.project, key, "schedule", RunMeta{Trigger: "schedule"}); err != nil && log != nil && ctx.Err() == nil {
				log.Error("schedule", "project_id", item.project.String(), "error", err.Error())
			}
		}
	}
}

func cronDue(expr, timezone string, now time.Time) (bool, error) {
	if timezone == "" {
		timezone = "UTC"
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return false, err
	}
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return false, err
	}
	local := now.In(location)
	minute, err := matchCron(fields[0], local.Minute(), 0, 59)
	if err != nil || !minute {
		return minute, err
	}
	hour, err := matchCron(fields[1], local.Hour(), 0, 23)
	if err != nil || !hour {
		return hour, err
	}
	month, err := matchCron(fields[3], int(local.Month()), 1, 12)
	if err != nil || !month {
		return month, err
	}
	dom, err := matchCron(fields[2], local.Day(), 1, 31)
	if err != nil {
		return false, err
	}
	dow, err := matchCron(fields[4], int(local.Weekday()), 0, 6)
	if err != nil {
		return false, err
	}
	if fields[2] != "*" && fields[4] != "*" {
		return dom || dow, nil
	}
	return dom && dow, nil
}

func matchCron(field string, value, low, high int) (bool, error) {
	for _, part := range strings.Split(field, ",") {
		ok, err := matchCronPart(part, value, low, high)
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}

func matchCronPart(part string, value, low, high int) (bool, error) {
	step := 1
	base := part
	if left, right, ok := strings.Cut(part, "/"); ok {
		base = left
		parsed, err := strconv.Atoi(right)
		if err != nil || parsed < 1 {
			return false, err
		}
		step = parsed
	}
	start, end := low, high
	if base != "*" {
		if left, right, ok := strings.Cut(base, "-"); ok {
			var err error
			start, err = strconv.Atoi(left)
			if err != nil {
				return false, err
			}
			end, err = strconv.Atoi(right)
			if err != nil {
				return false, err
			}
		} else {
			parsed, err := strconv.Atoi(base)
			if err != nil {
				return false, err
			}
			start, end = parsed, parsed
		}
	}
	if start < low || end > high || start > end {
		return false, nil
	}
	if value < start || value > end {
		return false, nil
	}
	return (value-start)%step == 0, nil
}
