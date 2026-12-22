package main

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"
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
		fmt.Fprintln(stderr, err)
		return 2
	}
	cfg, err := loadConfig(opts)
	if err != nil {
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
	probe, stop = context.WithTimeout(ctx, 8*time.Second)
	err = p.call(probe, "diagnose", nil, nil, true, uuid.Nil, &struct {
		Min int `json:"protocol_min"`
		Max int `json:"protocol_max"`
	}{})
	stop()
	if err != nil {
		fmt.Fprintln(stderr, diagnostic(err))
		return 1
	}
	fmt.Fprintln(stdout, "ready")
	return 0
}
