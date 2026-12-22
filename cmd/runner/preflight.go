package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/runnerauth"
)

func preflightRegistration(prompt registrationPrompt, stderr io.Writer) error {
	cfg := configFile{Server: prompt.Server, AllowHTTP: prompt.AllowHTTP, CAFile: prompt.CAFile, Token: "preflight"}
	if _, err := runnerauth.ParseOrigin(prompt.Server); err != nil {
		return errInvalidRegistrationURL
	}
	p, err := newProtocol(cfg)
	if err != nil {
		return err
	}
	defer p.http.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := probeServerHTTP(ctx, p); err != nil {
		return fmt.Errorf("%s", diagnostic(err))
	}
	var rangeInfo struct {
		Min int `json:"protocol_min"`
		Max int `json:"protocol_max"`
	}
	probe, stop := context.WithTimeout(context.Background(), 8*time.Second)
	err = p.call(probe, "diagnose", nil, nil, false, uuid.Nil, &rangeInfo)
	stop()
	if err != nil {
		// diagnose without a credential may be rejected; protocol is checked again after enroll.
		fmt.Fprintln(stderr, "server accepted an HTTP request")
	} else if rangeInfo.Min > engine.CurrentProtocolVersion || engine.CurrentProtocolVersion > rangeInfo.Max {
		return fmt.Errorf("unsupported server protocol %d-%d", rangeInfo.Min, rangeInfo.Max)
	}
	dockerCtx, dockerStop := context.WithTimeout(context.Background(), 5*time.Second)
	dockerErr := exec.CommandContext(dockerCtx, "docker", "info", "--format", "{{.ServerVersion}}").Run()
	dockerStop()
	if dockerErr != nil {
		fmt.Fprintln(stderr, "warning: Docker daemon is unavailable; jobs will wait until Docker is reachable")
	}
	dir := filepath.Dir(prompt.ConfigPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return errorsPermission("could not create the configuration directory")
	}
	if !dirWritable(dir) {
		return errorsPermission("permission denied writing the runner configuration")
	}
	if prompt.DataDir != "" {
		if err := os.MkdirAll(prompt.DataDir, 0o700); err != nil {
			return errorsPermission("could not create the runner data directory")
		}
	}
	return nil
}

func probeServerHTTP(ctx context.Context, p *protocol) error {
	endpoint := *p.server
	endpoint.Path = "/readyz"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return err
	}
	result, err := p.http.Do(req)
	if err != nil {
		return err
	}
	defer result.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(result.Body, 4096))
	if result.StatusCode >= 500 {
		return fmt.Errorf("server returned HTTP %d", result.StatusCode)
	}
	return nil
}

func errorsPermission(text string) error {
	return fmt.Errorf("%s", text)
}
