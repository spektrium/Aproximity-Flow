package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func logsCommand(args []string, stdout, stderr io.Writer) int {
	lines := 80
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == "--lines" && i+1 < len(args) {
			value, err := strconv.Atoi(args[i+1])
			if err != nil || value < 1 || value > 10000 {
				fmt.Fprintln(stderr, "logs --lines must be between 1 and 10000")
				return 2
			}
			lines = value
			i++
			continue
		}
		rest = append(rest, args[i])
	}
	if _, err := exec.LookPath("journalctl"); err == nil {
		cmd := exec.Command("journalctl", "-u", "aproximity-runner", "-n", strconv.Itoa(lines), "--no-pager")
		cmd.Stdout = stdout
		cmd.Stderr = stderr
		if err := cmd.Run(); err == nil {
			return 0
		}
	}
	opts, err := parseOptions("status", rest)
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
