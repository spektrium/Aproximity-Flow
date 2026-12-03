package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/executor"
)

func doctor(ctx context.Context, cfg configFile, asJSON bool, out io.Writer) int {
	type check struct {
		Name   string `json:"check"`
		OK     bool   `json:"ok"`
		Detail string `json:"detail"`
	}
	checks := []check{{"config", true, "Runner configuration loaded"}}
	record := func(name string, err error, ok, failed string) {
		if err == nil {
			checks = append(checks, check{name, true, ok})
		} else {
			checks = append(checks, check{name, false, failed})
		}
	}
	p, err := newProtocol(cfg)
	if err != nil {
		record("transport_config", err, "Valid server origin", err.Error())
	} else {
		defer p.http.CloseIdleConnections()
		mode := "HTTPS with certificate verification"
		if p.server.Scheme == "http" {
			mode = "Cleartext HTTP explicitly enabled"
		}
		record("transport_config", nil, mode, "")
		probe, stop := context.WithTimeout(ctx, 5*time.Second)
		_, err := net.DefaultResolver.LookupHost(probe, p.server.Hostname())
		stop()
		record("dns", err, "Server hostname resolved", "Resolution failed. When using an HTTP proxy, the proxy may resolve the server.")
		port := p.server.Port()
		if port == "" {
			port = strconv.Itoa(443)
			if p.server.Scheme == "http" {
				port = strconv.Itoa(80)
			}
		}
		probe, stop = context.WithTimeout(ctx, 5*time.Second)
		var dialer net.Dialer
		conn, err := dialer.DialContext(probe, "tcp", net.JoinHostPort(p.server.Hostname(), port))
		stop()
		if conn != nil {
			conn.Close()
		}
		record("direct_tcp", err, "Direct TCP connection succeeded", "Direct connection failed. Check the API result when a proxy is configured.")
		var rangeInfo struct {
			Min int `json:"protocol_min"`
			Max int `json:"protocol_max"`
		}
		probe, stop = context.WithTimeout(ctx, 8*time.Second)
		err = p.call(probe, "diagnose", nil, nil, true, uuid.Nil, &rangeInfo)
		stop()
		if err != nil {
			record("api_authentication", err, "", diagnostic(err))
		} else {
			record("api_authentication", nil, "Runner API accepted the credential", "")
			ok := rangeInfo.Min <= engine.CurrentProtocolVersion && engine.CurrentProtocolVersion <= rangeInfo.Max
			checks = append(checks, check{"protocol", ok, fmt.Sprintf("Server supports %d–%d; runner uses %d", rangeInfo.Min, rangeInfo.Max, engine.CurrentProtocolVersion)})
		}
	}
	if free, err := diskFree(cfg.DataDir); err != nil {
		record("disk", err, "", "Disk space could not be read")
	} else if free < 256<<20 {
		checks = append(checks, check{"disk", false, "Less than 256 MiB available"})
	} else {
		checks = append(checks, check{"disk", true, "Workspace disk has free space"})
	}
	if dir, err := os.Stat(cfg.DataDir); err == nil && dir.IsDir() {
		probeFile, err := os.CreateTemp(cfg.DataDir, ".doctor-*")
		record("data_directory", err, "Data directory writable", "Data directory cannot be written")
		if probeFile != nil {
			probeFile.Close()
			_ = os.Remove(probeFile.Name())
		}
	} else {
		checks = append(checks, check{"data_directory", false, "Runner data directory is missing or inaccessible"})
	}
	probe, stop := context.WithTimeout(ctx, 5*time.Second)
	err = exec.CommandContext(probe, "docker", "info", "--format", "{{.ServerVersion}}").Run()
	stop()
	record("docker", err, "Docker engine reachable", "Docker engine or socket is unavailable")
	helper := os.Getenv("AFLOW_CHECKOUT_IMAGE")
	if helper == "" {
		helper = "alpine:3.22"
	}
	probe, stop = context.WithTimeout(ctx, 5*time.Second)
	helperErr := exec.CommandContext(probe, "docker", "image", "inspect", "--format", "{{.Id}}", helper).Run()
	stop()
	if helperErr == nil {
		checks = append(checks, check{"helper_image", true, "Checkout image is present locally"})
	} else {
		checks = append(checks, check{"helper_image", true, "Checkout image is not cached and will be pulled"})
	}
	if os.Getenv("HTTP_PROXY") != "" || os.Getenv("HTTPS_PROXY") != "" || os.Getenv("http_proxy") != "" || os.Getenv("https_proxy") != "" {
		checks = append(checks, check{"proxy", true, "An HTTP proxy is configured"})
	} else {
		checks = append(checks, check{"proxy", true, "No HTTP proxy is configured"})
	}
	if cfg.RunnerID == uuid.Nil {
		checks = append(checks, check{"identity", false, "Runner identity is missing"})
	} else {
		checks = append(checks, check{"identity", true, "Runner identity is present"})
	}
	state, err := loadExecution(filepath.Join(cfg.DataDir, "execution.json"))
	record("local_state", err, "Local execution state is readable", "Local execution state is invalid or inaccessible")
	if err == nil && state != nil && state.LaunchIntent {
		owner := executor.Ownership{Instance: state.Instance, Runner: state.Runner, Attempt: state.Attempt, Lease: state.Lease}
		probe, stop = context.WithTimeout(ctx, 5*time.Second)
		container, inspectErr := (executor.Docker{}).Inspect(probe, owner)
		stop()
		if container != nil {
			record("execution_resource", nil, "Owned Docker container: "+container.Status, "")
		} else {
			checks = append(checks, check{"execution_resource", inspectErr == nil && state.Acknowledged, "No inspectable owned execution container"})
		}
	}
	if asJSON {
		_ = json.NewEncoder(out).Encode(checks)
	} else {
		for _, c := range checks {
			marker := "OK"
			if !c.OK {
				marker = "FAIL"
			}
			fmt.Fprintf(out, "%s %s: %s\n", marker, c.Name, c.Detail)
		}
	}
	for _, c := range checks {
		if !c.OK && c.Name != "dns" && c.Name != "direct_tcp" {
			return 1
		}
	}
	return 0
}
