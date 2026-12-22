package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/platform/buildinfo"
)

func versionCommand(args []string, stdout, stderr io.Writer) int {
	asJSON := false
	for _, arg := range args {
		if arg == "--json" {
			asJSON = true
			continue
		}
		fmt.Fprintln(stderr, "invalid version arguments")
		return 2
	}
	info := buildinfo.Current()
	if asJSON {
		payload := map[string]any{
			"version": info.Version, "revision": info.Revision, "channel": info.Channel,
			"created": info.Created, "protocol": engine.CurrentProtocolVersion,
			"protocol_min": engine.ProtocolVersion, "os": runtime.GOOS, "arch": runtime.GOARCH,
		}
		if err := json.NewEncoder(stdout).Encode(payload); err != nil {
			return 1
		}
		return 0
	}
	fmt.Fprintln(stdout, info.Version)
	return 0
}

func statusCommand(args []string, stdout, stderr io.Writer) int {
	opts, err := parseOptions("status", args)
	if err != nil {
		fmt.Fprintln(stderr, "status needs --config")
		return 2
	}
	cfg, err := loadConfig(opts)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}
	busy, busyErr := runnerBusy(cfg.DataDir)
	unknown, unknownErr := listUnknownArchives(cfg.DataDir)
	body := map[string]any{
		"version":             buildinfo.Version,
		"revision":            buildinfo.Revision,
		"runner_id":           cfg.RunnerID.String(),
		"server":              cfg.Server,
		"draining":            drainRequested(cfg.DataDir),
		"data_dir":            cfg.DataDir,
		"unknown_assignments": len(unknown),
		"unknown_archives":    unknown,
	}
	if busyErr != nil {
		body["busy"] = nil
		body["busy_error"] = "could not read runner execution state"
	} else {
		body["busy"] = busy
	}
	if unknownErr != nil {
		body["unknown_assignments"] = -1
	}
	if opts.jsonOutput {
		if err := json.NewEncoder(stdout).Encode(body); err != nil {
			return 1
		}
		if busyErr != nil {
			fmt.Fprintln(stderr, "could not read runner execution state")
			return 1
		}
		return 0
	}
	if busyErr != nil {
		fmt.Fprintf(stdout, "version %s\nrunner %s\nserver %s\ndraining %t\nbusy unknown\nunknown_assignments %d\n", body["version"], body["runner_id"], body["server"], body["draining"], body["unknown_assignments"])
		fmt.Fprintln(stderr, "could not read runner execution state")
		return 1
	}
	fmt.Fprintf(stdout, "version %s\nrunner %s\nserver %s\ndraining %t\nbusy %t\nunknown_assignments %d\n", body["version"], body["runner_id"], body["server"], body["draining"], body["busy"], body["unknown_assignments"])
	if len(unknown) > 0 {
		fmt.Fprintln(stdout, "inspect the unknown job in the UI and confirm retry only after checking the external system")
		for _, name := range unknown {
			fmt.Fprintln(stdout, name)
		}
	}
	return 0
}

func drainCommand(action string, args []string, stdout, stderr io.Writer) int {
	opts, err := parseOptions("doctor", args)
	if err != nil {
		fmt.Fprintln(stderr, action+" needs --config")
		return 2
	}
	cfg, err := loadConfig(opts)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}
	if _, err := os.Stat(cfg.DataDir); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
			fmt.Fprintln(stderr, "could not create the runner data directory")
			return 1
		}
	}
	path := filepath.Join(cfg.DataDir, "drain")
	if action == "resume" {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(stderr, "could not clear the drain request")
			return 1
		}
		fmt.Fprintln(stdout, "resumed")
		return 0
	}
	if err := writePrivate(path, []byte("drain\n")); err != nil {
		fmt.Fprintln(stderr, "could not record the drain request")
		return 1
	}
	fmt.Fprintln(stdout, "draining")
	return 0
}

func drainRequested(dir string) bool {
	if dir == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(dir, "drain"))
	return err == nil && info.Mode().IsRegular()
}
