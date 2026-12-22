package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func logsCommand(args []string, stdout, stderr io.Writer) int {
	lines := 80
	flags := flag.NewFlagSet("logs", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	configPath := flags.String("config", os.Getenv("AFLOW_RUNNER_CONFIG"), "")
	dataDir := flags.String("data-dir", os.Getenv("AFLOW_RUNNER_DATA_DIR"), "")
	flags.IntVar(&lines, "lines", 80, "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		fmt.Fprintln(stderr, "invalid logs arguments")
		return 2
	}
	if lines < 1 || lines > 10000 {
		fmt.Fprintln(stderr, "logs --lines must be between 1 and 10000")
		return 2
	}
	// A flag or AFLOW_RUNNER_CONFIG / AFLOW_RUNNER_DATA_DIR selects the local spool.
	// The unit journal is used only when no configuration was selected.
	if *configPath == "" && *dataDir == "" {
		if _, err := exec.LookPath("journalctl"); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			cmd := exec.CommandContext(ctx, "journalctl", "-u", "aproximity-runner", "-n", strconv.Itoa(lines), "--no-pager")
			cmd.Stdout = stdout
			cmd.Stderr = stderr
			err := cmd.Run()
			cancel()
			if err == nil {
				return 0
			}
		}
	}
	opts := options{path: *configPath, dataDir: *dataDir}
	var err error
	opts, err = resolveCommandPath("status", opts)
	if err != nil {
		fmt.Fprintln(stderr, "logs could not read the systemd journal and no runner configuration was found")
		return 1
	}
	cfg, err := loadConfig(opts)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	entries, err := os.ReadDir(cfg.DataDir)
	if err != nil {
		fmt.Fprintln(stderr, "could not read the runner data directory")
		return 1
	}
	found := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".log") {
			continue
		}
		fmt.Fprintln(stdout, filepath.Join(cfg.DataDir, entry.Name()))
		found++
	}
	if found == 0 {
		fmt.Fprintln(stdout, "no local runner log spool files")
	}
	if archives, archiveErr := listUnknownArchives(cfg.DataDir); archiveErr == nil {
		for _, name := range archives {
			fmt.Fprintln(stdout, filepath.Join(cfg.DataDir, name))
		}
	}
	return 0
}
