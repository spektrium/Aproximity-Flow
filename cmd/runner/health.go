package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
)

func healthCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	ready := false
	filtered := make([]string, 0, len(args))
	for _, arg := range args {
		switch arg {
		case "--ready":
			ready = true
		case "--live":
			ready = false
		default:
			filtered = append(filtered, arg)
		}
	}
	opts, err := parseOptions("status", filtered)
	if err != nil {
		if errors.Is(err, errConfigRequired) {
			fmt.Fprintln(stderr, "runner is not registered")
			return 1
		}
		fmt.Fprintln(stderr, err)
		return 2
	}
	cfg, err := loadConfig(opts)
	if err != nil {
		if err.Error() == "runner is not configured" {
			fmt.Fprintln(stderr, "runner is not registered")
			return 1
		}
		fmt.Fprintln(stderr, err)
		return 1
	}
	probe, stop := context.WithTimeout(ctx, 5*time.Second)
	_, err = dockerEngine(probe)
	stop()
	if err != nil {
		fmt.Fprintln(stderr, "docker daemon unavailable")
		return 1
	}
	if !runnerProcessAlive(cfg.DataDir) {
		fmt.Fprintln(stderr, "runner process is not running")
		return 1
	}
	if !ready {
		fmt.Fprintln(stdout, "live")
		return 0
	}
	if cfg.RunnerID == uuid.Nil {
		fmt.Fprintln(stderr, "runner is not registered")
		return 1
	}
	p, err := newProtocol(cfg)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer p.http.CloseIdleConnections()
	var rangeInfo struct {
		Min int `json:"protocol_min"`
		Max int `json:"protocol_max"`
	}
	probe, stop = context.WithTimeout(ctx, 8*time.Second)
	err = p.call(probe, "diagnose", nil, nil, true, uuid.Nil, &rangeInfo)
	stop()
	if err != nil {
		fmt.Fprintln(stderr, "server connectivity lost: "+diagnostic(err))
		return 1
	}
	if rangeInfo.Min > engine.CurrentProtocolVersion || engine.CurrentProtocolVersion > rangeInfo.Max {
		fmt.Fprintf(stderr, "incompatible protocol %d-%d\n", rangeInfo.Min, rangeInfo.Max)
		return 1
	}
	fmt.Fprintln(stdout, "ready")
	return 0
}

func runnerProcessAlive(dataDir string) bool {
	if dataDir == "" {
		return false
	}
	file, err := os.OpenFile(filepath.Join(dataDir, "runner.lock"), os.O_RDWR, 0)
	if err != nil {
		return false
	}
	defer file.Close()
	if err := tryLock(file); err != nil {
		return true
	}
	_ = unlockFile(file)
	return false
}
