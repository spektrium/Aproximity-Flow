package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
)

func verifyRunner(ctx context.Context, cfg configFile, stdout io.Writer) int {
	p, err := newProtocol(cfg)
	if err != nil {
		fmt.Fprintln(stdout, "FAIL transport: "+err.Error())
		return 1
	}
	defer p.http.CloseIdleConnections()
	probe, stop := context.WithTimeout(ctx, 5*time.Second)
	_, err = net.DefaultResolver.LookupHost(probe, p.server.Hostname())
	stop()
	if err != nil {
		fmt.Fprintln(stdout, "FAIL dns")
		return 1
	}
	fmt.Fprintln(stdout, "OK dns")
	var info struct {
		Min int `json:"protocol_min"`
		Max int `json:"protocol_max"`
	}
	probe, stop = context.WithTimeout(ctx, 8*time.Second)
	err = p.call(probe, "diagnose", nil, nil, true, uuid.Nil, &info)
	stop()
	if err != nil {
		fmt.Fprintln(stdout, "FAIL authentication: "+diagnostic(err))
		return 1
	}
	fmt.Fprintln(stdout, "OK authentication")
	if info.Min > engine.CurrentProtocolVersion || engine.CurrentProtocolVersion > info.Max {
		fmt.Fprintf(stdout, "FAIL protocol: server %d-%d runner %d\n", info.Min, info.Max, engine.CurrentProtocolVersion)
		return 1
	}
	fmt.Fprintf(stdout, "OK protocol: %d\n", engine.CurrentProtocolVersion)
	return 0
}
