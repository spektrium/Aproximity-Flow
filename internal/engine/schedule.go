package engine

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// TickSchedules starts due active schedules. Identity is the schedule row, not whichever
// snapshot was saved last. A missed minute is not replayed (misfire skip). The occurrence
// key includes the schedule id, so two schedules in the same minute do not share a run.
func (s *Store) TickSchedules(ctx context.Context, log *slog.Logger) {
	rows, err := s.Pool.Query(ctx, `
		SELECT sch.id, sch.xmin::text, sch.project_id, sch.snapshot_id, sch.cron, sch.timezone, sch.actor_id, sch.git_ref, sch.trust_authorized,
		       coalesce(sch.definition_id, '00000000-0000-0000-0000-000000000000'::uuid),
		       coalesce(d.source_kind, ''), coalesce(d.path, ''), coalesce(d.enabled, true), coalesce(d.missing, false)
		FROM pipeline_schedules sch
		LEFT JOIN pipeline_definitions d ON d.id = sch.definition_id
		WHERE sch.active AND NOT sch.paused`)
	if err != nil {
		if log != nil && ctx.Err() == nil {
			log.Error("schedule", "error", err.Error())
		}
		return
	}
	defer rows.Close()
	type saved struct {
		id         uuid.UUID
		revision   string
		project    uuid.UUID
		snapshot   uuid.UUID
		cron       string
		timezone   string
		actor      uuid.UUID
		ref        string
		authorized bool
		definition uuid.UUID
		source     string
		path       string
		enabled    bool
		missing    bool
	}
	var items []saved
	for rows.Next() {
		var item saved
		if err := rows.Scan(&item.id, &item.revision, &item.project, &item.snapshot, &item.cron, &item.timezone, &item.actor, &item.ref, &item.authorized, &item.definition, &item.source, &item.path, &item.enabled, &item.missing); err != nil {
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
		due, err := cronDue(item.cron, item.timezone, now)
		if err != nil || !due {
			continue
		}
		location, err := time.LoadLocation(item.timezone)
		if err != nil {
			continue
		}
		minute := now.In(location).Truncate(time.Minute)
		var nextAt any
		if next, err := nextCron(item.cron, item.timezone, minute); err == nil {
			nextAt = next
		}
		// The occurrence id is the schedule row and the UTC instant. Local time
		// is only used to decide whether the cron matches and to display it.
		// Reserving the minute and inserting the run share one transaction.
		meta := RunMeta{
			Trigger:    "schedule",
			scheduleID: item.id, scheduleRevision: item.revision,
			SnapshotID:         item.snapshot,
			Ref:                item.ref,
			ScheduleAuthorized: item.authorized,
			occurrence:         &scheduleOccurrence{id: item.id, minute: minute.UTC(), snapshot: item.snapshot, next: nextAt},
		}
		if item.ref != "" && s.Resolve != nil {
			sha, repository, err := s.resolveSource(ctx, item.project, item.ref, &meta)
			if err == nil && exactSHA(sha) && repository != "" {
				meta.SHA = sha
				meta.Repository = repository
				meta.Verified = true
			} else {
				s.recordScheduleSkip(ctx, item.id, "pipeline_file_unavailable")
				continue
			}
		}
		if item.missing || !item.enabled {
			s.recordScheduleSkip(ctx, item.id, "definition_unavailable")
			continue
		}
		if err := s.bindScheduleSource(ctx, item.actor, item.project, item.definition, item.source, item.path, &meta); err != nil {
			reason := "start_failed"
			if errors.Is(err, errScheduleFile) {
				reason = "pipeline_file_unavailable"
			}
			s.recordScheduleSkip(ctx, item.id, reason)
			if log != nil && ctx.Err() == nil {
				log.Error("schedule", "project_id", item.project.String(), "schedule_id", item.id.String(), "error", err.Error())
			}
			continue
		}
		if meta.occurrence != nil {
			meta.occurrence.snapshot = meta.SnapshotID
		}
		if s.ScheduleBeforeReserve != nil {
			s.ScheduleBeforeReserve(ctx, item.id)
		}
		_, _, err = s.CreateRun(ctx, item.actor, item.project, occurrenceKey(item.id, minute), "schedule", meta)
		if errors.Is(err, errOccurrenceHeld) || err == nil {
			continue
		}
		s.recordScheduleSkip(ctx, item.id, "start_failed")
		if log != nil && ctx.Err() == nil {
			log.Error("schedule", "project_id", item.project.String(), "schedule_id", item.id.String(), "error", err.Error())
		}
	}
}

// scheduleOccurrence is claimed in the same transaction as the pipeline run.
type scheduleOccurrence struct {
	id       uuid.UUID
	minute   time.Time
	snapshot uuid.UUID
	next     any
}

func occurrenceKey(id uuid.UUID, minute time.Time) string {
	return "schedule:" + id.String() + ":" + minute.UTC().Format(time.RFC3339)
}

func (s *Store) recordScheduleSkip(ctx context.Context, id uuid.UUID, reason string) {
	_, _ = s.Pool.Exec(ctx, `UPDATE pipeline_schedules SET last_skip_reason=$2, last_skip_at=$3 WHERE id=$1`, id, reason, s.now())
}

var errScheduleFile = errors.New("pipeline file unavailable")

// bindScheduleSource resolves a Git-backed definition at the already verified
// commit and stores that source through the existing launch contract.
func (s *Store) bindScheduleSource(ctx context.Context, actor, project, definition uuid.UUID, source, path string, meta *RunMeta) error {
	if source == "git" && path != "" {
		if meta.Ref == "" && s.Resolve != nil {
			// Resolve the catalog branch without granting a protected ref to a ref-less cron.
			var branch string
			if err := s.Pool.QueryRow(ctx, "SELECT default_branch FROM repositories WHERE project_id=$1", project).Scan(&branch); err != nil || branch == "" {
				return errScheduleFile
			}
			sha, repo, err := s.resolveSource(ctx, project, "refs/heads/"+branch, meta)
			if err != nil || !exactSHA(sha) || repo == "" {
				return errScheduleFile
			}
			meta.SHA, meta.Repository, meta.Verified = sha, repo, true
		}
		if !meta.Verified || s.ReadFile == nil || s.Documents == nil {
			return errScheduleFile
		}
		body, err := s.ReadFile(WithGitSource(ctx, meta.GitSource), project, meta.SHA, path)
		if err != nil {
			return errScheduleFile
		}
		doc, err := s.Documents.CompileExecution(ctx, actor, project, path, body)
		if err != nil {
			return err
		}
		meta.Document = doc
		meta.DefinitionID = definition
		return nil
	}
	if definition != uuid.Nil {
		meta.DefinitionID = definition
	}
	return nil
}

func nextCron(expr, timezone string, after time.Time) (time.Time, error) {
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return time.Time{}, err
	}
	start := after.In(location).Truncate(time.Minute).Add(time.Minute)
	for i := 0; i < 48*60; i++ {
		candidate := start.Add(time.Duration(i) * time.Minute)
		due, err := cronDue(expr, timezone, candidate)
		if err != nil {
			return time.Time{}, err
		}
		if due {
			return candidate.UTC(), nil
		}
	}
	return time.Time{}, errors.New("no occurrence within 48 hours")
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
