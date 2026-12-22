package main

import (
	"io"
	"log/slog"
	"os"
	"strings"
)

func runnerLogHandler(stderr io.Writer) slog.Handler {
	level := slog.LevelInfo
	switch strings.ToLower(os.Getenv("AFLOW_RUNNER_LOG_LEVEL")) {
	case "debug":
		level = slog.LevelDebug
	case "warn", "warning":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}
	return slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: level})
}
