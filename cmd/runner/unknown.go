package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/executor"
)

func unknownArchivePath(dataDir string, attempt uuid.UUID) string {
	return filepath.Join(dataDir, "unknown-"+attempt.String()+".json")
}

func listUnknownArchives(dataDir string) ([]string, error) {
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []string{}, nil
		}
		return nil, err
	}
	names := []string{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, "unknown-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		names = append(names, name)
	}
	return names, nil
}

// quarantineLostAssignment stops a fenced attempt, keeps an operator record, and
// lets this process take a later job. It never retries the unknown job.
func quarantineLostAssignment(cfg configFile, path string, rec *execution, stderr io.Writer) error {
	if rec == nil || rec.Attempt == uuid.Nil {
		return nil
	}
	owner := executor.Ownership{Instance: rec.Instance, Runner: rec.Runner, Attempt: rec.Attempt, Lease: rec.Lease}
	docker := executor.Docker{Policy: runnerPolicy()}
	if rec.LaunchIntent {
		stopCtx, stop := context.WithTimeout(context.Background(), 20*time.Second)
		observed, stopErr := docker.Stop(stopCtx, owner)
		stop()
		if stopErr != nil || (observed != nil && observed.Running) {
			return errors.New("assignment ownership could not be confirmed and Docker could not stop the job")
		}
		cleanupCtx, cleanup := context.WithTimeout(context.Background(), 20*time.Second)
		cleanupErr := docker.CleanupOwned(cleanupCtx, owner)
		cleanup()
		if cleanupErr != nil {
			return errors.New("unowned execution stopped; Docker cleanup needs attention")
		}
	}
	archive := unknownArchivePath(cfg.DataDir, rec.Attempt)
	if err := rec.save(archive); err != nil {
		return errors.New("could not save the unknown assignment for operator inspection")
	}
	log := slog.New(slog.NewJSONHandler(stderr, nil)).With(
		"runner_id", rec.Runner, "pipeline_id", rec.Pipeline, "job_id", rec.Job, "attempt_id", rec.Attempt,
	)
	log.Warn("assignment ownership ended; job remains unknown until an operator confirms the outcome",
		"archive", archive,
		"action", "inspect the external system, then confirm retry in the UI; this runner will not repeat the job",
	)
	fmt.Fprintln(stderr, "assignment ownership ended; inspect unknown-"+rec.Attempt.String()+".json and confirm the job outcome before retry")
	return nil
}
