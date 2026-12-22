package main

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/executor"
	"aproximity.dev/flow/internal/platform/buildinfo"
)

type doctorCheck struct {
	Name        string `json:"check"`
	Status      string `json:"status"`
	Detail      string `json:"detail"`
	Remediation string `json:"remediation,omitempty"`
}

func doctor(ctx context.Context, opts options, cfg configFile, loadErr error, asJSON bool, out io.Writer) int {
	checks := []doctorCheck{
		{Name: "version", Status: "PASS", Detail: fmt.Sprintf("%s %s/%s protocol %d", buildinfo.Version, runtime.GOOS, runtime.GOARCH, engine.CurrentProtocolVersion)},
	}
	add := func(name, status, detail, remediation string) {
		checks = append(checks, doctorCheck{Name: name, Status: status, Detail: detail, Remediation: remediation})
	}
	if loadErr != nil {
		add("config", "FAIL", loadErr.Error(), "Create a private runner.json with aproximity-runner register")
		return writeDoctor(checks, asJSON, out)
	}
	add("config", "PASS", "Runner configuration loaded from "+opts.path, "")
	if info, err := os.Stat(opts.path); err != nil {
		add("config_permissions", "FAIL", "Configuration file is missing", "Register the runner and keep the file mode 0600")
	} else if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		add("config_permissions", "FAIL", fmt.Sprintf("Configuration mode is %04o", info.Mode().Perm()), "chmod 0600 "+opts.path)
	} else {
		add("config_permissions", "PASS", "Configuration permissions are private", "")
	}
	if cfg.AllowHTTP {
		add("cleartext_http", "WARN", "Cleartext HTTP is enabled", "Use HTTPS unless this is an isolated lab")
	} else {
		add("cleartext_http", "PASS", "Cleartext HTTP is disabled", "")
	}
	p, err := newProtocol(cfg)
	if err != nil {
		add("transport_config", "FAIL", err.Error(), "Fix the server URL, CA file, or HTTP opt-in")
	} else {
		defer p.http.CloseIdleConnections()
		mode := "HTTPS with certificate verification"
		if p.server.Scheme == "http" {
			mode = "Cleartext HTTP explicitly enabled"
		}
		add("transport_config", "PASS", mode, "")
		if serverUsesProxy(p.server) {
			add("dns", "SKIP", "Direct DNS is not used; the runner transport follows the HTTP proxy", "")
		} else {
			probe, stop := context.WithTimeout(ctx, 5*time.Second)
			_, err := net.DefaultResolver.LookupHost(probe, p.server.Hostname())
			stop()
			if err != nil {
				add("dns", "FAIL", "Server hostname did not resolve", "Check DNS or the HTTP proxy configuration")
			} else {
				add("dns", "PASS", "Server hostname resolved", "")
			}
		}
		probe, stop := context.WithTimeout(ctx, 8*time.Second)
		err = probeServerHTTP(probe, p)
		stop()
		if err != nil {
			add("http", "FAIL", diagnostic(err), "Check the server address, firewall, proxy, and CA file")
		} else {
			add("http", "PASS", "HTTP request reached the server through the runner transport", "")
		}
		if p.server.Scheme == "https" {
			switch {
			case err == nil:
				add("tls", "PASS", "TLS certificate verified", "")
			case certificateFailure(err):
				add("tls", "FAIL", "TLS certificate verification failed", "Install the issuing CA with --ca-file; do not disable verification")
			default:
				add("tls", "SKIP", "TLS was not verified because the HTTP request failed", "")
			}
		} else {
			add("tls", "SKIP", "TLS is not used for cleartext HTTP", "")
		}
		var rangeInfo struct {
			Min int `json:"protocol_min"`
			Max int `json:"protocol_max"`
		}
		probe, stop = context.WithTimeout(ctx, 8*time.Second)
		err = p.call(probe, "diagnose", nil, nil, true, uuid.Nil, &rangeInfo)
		stop()
		if err != nil {
			add("api_authentication", "FAIL", diagnostic(err), "Re-register if the credential was revoked")
			add("protocol", "SKIP", "Protocol range was not read", "")
		} else {
			add("api_authentication", "PASS", "Runner API accepted the credential", "")
			if rangeInfo.Min <= engine.CurrentProtocolVersion && engine.CurrentProtocolVersion <= rangeInfo.Max {
				add("protocol", "PASS", fmt.Sprintf("Server supports %d-%d; runner uses %d", rangeInfo.Min, rangeInfo.Max, engine.CurrentProtocolVersion), "")
			} else {
				add("protocol", "FAIL", fmt.Sprintf("Server supports %d-%d; runner uses %d", rangeInfo.Min, rangeInfo.Max, engine.CurrentProtocolVersion), "Upgrade the runner or the server")
			}
		}
	}
	if cfg.RunnerID == uuid.Nil {
		add("identity", "FAIL", "Runner identity is missing", "Register the runner")
		add("registration", "FAIL", "This configuration is not registered", "Run aproximity-runner register")
	} else {
		add("identity", "PASS", "Runner identity is present", "")
		add("registration", "PASS", "Runner identity "+cfg.RunnerID.String()+" is stored locally", "")
	}
	add("heartbeat", "SKIP", "Doctor does not send a heartbeat or claim a runner session", "Start aproximity-runner run and confirm last seen on the server")
	if free, err := diskFree(cfg.DataDir); err != nil {
		add("disk", "WARN", "Disk space could not be read", "Check the data directory mount")
	} else if free < 256<<20 {
		add("disk", "FAIL", "Less than 256 MiB available", "Free disk space on the runner host")
	} else {
		add("disk", "PASS", "Workspace disk has free space", "")
	}
	if dir, err := os.Stat(cfg.DataDir); err == nil && dir.IsDir() {
		if runtime.GOOS != "windows" && dir.Mode().Perm()&0o077 != 0 {
			add("data_directory", "FAIL", "Data directory permissions are too open", "chmod 0700 "+cfg.DataDir)
		} else {
			probeFile, err := os.CreateTemp(cfg.DataDir, ".doctor-*")
			if err != nil {
				add("data_directory", "FAIL", "Data directory cannot be written", "Fix ownership of "+cfg.DataDir)
			} else {
				probeFile.Close()
				_ = os.Remove(probeFile.Name())
				add("data_directory", "PASS", "Data directory writable", "")
			}
		}
	} else {
		add("data_directory", "FAIL", "Runner data directory is missing or inaccessible", "Create the private data directory")
	}
	if tmp := os.TempDir(); tmp != "" {
		if file, err := os.CreateTemp(tmp, ".aflow-doctor-*"); err != nil {
			add("temp_directory", "FAIL", "Temporary directory is not writable", "Fix TMPDIR permissions")
		} else {
			file.Close()
			_ = os.Remove(file.Name())
			add("temp_directory", "PASS", "Temporary directory is writable", "")
		}
	}
	probe, stop := context.WithTimeout(ctx, 5*time.Second)
	dockerOut, dockerErr := dockerEngine(probe)
	stop()
	if os.Geteuid() == 0 {
		if dockerAccessAs("aflow") {
			add("docker_service_account", "PASS", "aflow can reach the Docker daemon", "")
		} else {
			add("docker_service_account", "FAIL", "aflow cannot reach the Docker daemon", "Grant aflow access to the Docker socket; that access controls containers on this host")
		}
	}
	if dockerErr != nil {
		add("docker", "FAIL", "Docker engine or socket is unavailable", "Start Docker and grant this account access to the socket")
		add("docker_api", "SKIP", "Docker API version was not read", "")
	} else {
		add("docker", "PASS", "Docker engine reachable: "+dockerOut, "")
		add("docker_api", "PASS", "Docker API "+dockerOut, "")
	}
	if os.Getenv("AFLOW_TRUSTED_DOCKER") == "true" || os.Getenv("AFLOW_DOCKER_SOCKET") != "" {
		add("docker_socket_grant", "WARN", "This process is configured to mount the Docker socket into granted jobs", "Leave AFLOW_TRUSTED_DOCKER unset unless this runner is protected and dedicated to trusted builds")
	} else {
		add("docker_socket_grant", "PASS", "Job containers do not receive the Docker socket by default", "")
	}
	if skew, err := serverClockSkew(ctx, cfg); err != nil {
		add("clock", "SKIP", "Server clock could not be compared", "")
	} else if skew > 90*time.Second || skew < -90*time.Second {
		add("clock", "FAIL", fmt.Sprintf("Local clock differs from the server by %s", skew.Round(time.Second)), "Synchronize the host clock; leases last 120 seconds")
	} else if skew > 30*time.Second || skew < -30*time.Second {
		add("clock", "WARN", fmt.Sprintf("Local clock differs from the server by %s", skew.Round(time.Second)), "Synchronize the host clock")
	} else {
		add("clock", "PASS", "Local clock is within 30 seconds of the server", "")
	}
	helper := os.Getenv("AFLOW_CHECKOUT_IMAGE")
	if helper == "" {
		helper = "alpine:3.22"
	}
	probe, stop = context.WithTimeout(ctx, 5*time.Second)
	helperErr := exec.CommandContext(probe, "docker", "image", "inspect", "--format", "{{.Id}}", helper).Run()
	stop()
	if helperErr == nil {
		add("helper_image", "PASS", "Checkout image is present locally", "")
	} else {
		add("helper_image", "WARN", "Checkout image is not cached and will be pulled", "Pre-pull "+helper+" if the runner has no registry access")
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		add("systemd", "SKIP", "systemctl is not available", "")
	} else {
		probe, stop = context.WithTimeout(ctx, 5*time.Second)
		state, err := exec.CommandContext(probe, "systemctl", "is-active", "aproximity-runner").Output()
		stop()
		text := strings.TrimSpace(string(state))
		if err != nil && text == "" {
			add("systemd", "SKIP", "systemd unit status could not be read", "")
		} else if text == "active" {
			add("systemd", "PASS", "aproximity-runner.service is active", "")
		} else {
			add("systemd", "WARN", "aproximity-runner.service is "+text, "Start the unit after registration")
		}
	}
	if drainRequested(cfg.DataDir) {
		add("drain", "WARN", "A local drain request is present", "Run aproximity-runner resume when maintenance is finished")
	} else {
		add("drain", "PASS", "Runner is not locally draining", "")
	}
	state, err := loadExecution(filepath.Join(cfg.DataDir, "execution.json"))
	if err != nil {
		add("local_state", "FAIL", "Local execution state is invalid or inaccessible", "Inspect execution.json; do not replace it with an empty file")
	} else {
		add("local_state", "PASS", "Local execution state is readable", "")
	}
	if archives, archiveErr := listUnknownArchives(cfg.DataDir); archiveErr != nil {
		add("unknown_assignment", "FAIL", "Unknown assignment records could not be read", "Inspect the runner data directory")
	} else if len(archives) > 0 {
		add("unknown_assignment", "WARN", "A previous attempt lost ownership and remains unknown", "Inspect the job in the UI, check the external system, then confirm retry; do not start a second runner to repeat the job")
	} else {
		add("unknown_assignment", "PASS", "No quarantined unknown assignment", "")
	}
	if cfg.RunnerID != uuid.Nil {
		probe, stop = context.WithTimeout(ctx, 5*time.Second)
		containers, volumes, listErr := runnerJobResources(probe, cfg.RunnerID.String())
		stop()
		active := err == nil && state != nil && state.LaunchIntent && !state.Acknowledged
		owned := ""
		if active && state.Attempt != uuid.Nil {
			owned = state.Attempt.String()
		}
		leftover := leftoverRunnerResources(containers, volumes, owned)
		switch {
		case listErr != nil:
			add("job_containers", "SKIP", "Job containers and workspace volumes could not be listed", "")
		case len(leftover) == 0 && owned != "":
			add("job_containers", "PASS", "Owned job resources belong to the current assignment", "")
		case len(leftover) == 0:
			add("job_containers", "PASS", "No leftover job container or workspace volume for this runner", "")
		default:
			add("job_containers", "WARN", "Leftover job resources remain: "+strings.Join(leftover, ", "), "Inspect the unknown job, then remove only the labeled container and volume for that attempt; do not retry until the outcome is confirmed")
		}
	}
	if err == nil && state != nil && state.LaunchIntent {
		owner := executor.Ownership{Instance: state.Instance, Runner: state.Runner, Attempt: state.Attempt, Lease: state.Lease}
		probe, stop = context.WithTimeout(ctx, 5*time.Second)
		container, inspectErr := (executor.Docker{}).Inspect(probe, owner)
		stop()
		if container != nil {
			add("execution_resource", "PASS", "Owned Docker container: "+container.Status, "")
		} else if inspectErr == nil && state.Acknowledged {
			add("execution_resource", "PASS", "No inspectable owned execution container", "")
		} else {
			add("execution_resource", "WARN", "Owned execution container was not found", "Check Docker and the saved assignment")
		}
	}
	return writeDoctor(checks, asJSON, out)
}

func writeDoctor(checks []doctorCheck, asJSON bool, out io.Writer) int {
	failed := false
	if asJSON {
		_ = json.NewEncoder(out).Encode(checks)
	} else {
		palette := detectPalette(out)
		for _, check := range checks {
			fmt.Fprintf(out, "%s %s: %s\n", statusWord(palette, check.Status), check.Name, check.Detail)
			if check.Remediation != "" && (check.Status == "FAIL" || check.Status == "WARN") {
				fmt.Fprintf(out, "  %s\n", check.Remediation)
			}
		}
	}
	for _, check := range checks {
		if check.Status == "FAIL" {
			failed = true
		}
	}
	if failed {
		return 1
	}
	return 0
}

func dockerEngine(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, "docker", "version", "--format", "{{.Server.Version}} {{.Server.APIVersion}}").Output()
	if err == nil {
		return strings.TrimSpace(string(out)), nil
	}
	out, err = exec.CommandContext(ctx, "docker", "info", "--format", "{{.ServerVersion}}").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func runnerJobResources(ctx context.Context, runnerID string) ([]string, []string, error) {
	containers, err := dockerLines(ctx, "ps", "-a", "--filter", "label=aflow.resource=job", "--filter", "label=aflow.runner="+runnerID, "--format", "{{.Names}}")
	if err != nil {
		return nil, nil, err
	}
	volumes, err := dockerLines(ctx, "volume", "ls", "--filter", "label=aflow.runner="+runnerID, "--filter", "label=aflow.resource=workspace", "--format", "{{.Name}}")
	if err != nil {
		return nil, nil, err
	}
	return containers, volumes, nil
}

func leftoverRunnerResources(containers, volumes []string, ownedAttempt string) []string {
	leftover := []string{}
	for _, name := range containers {
		if ownedAttempt != "" && strings.Contains(name, ownedAttempt) {
			continue
		}
		leftover = append(leftover, name)
	}
	for _, name := range volumes {
		if ownedAttempt != "" && name == "aflow-"+ownedAttempt {
			continue
		}
		leftover = append(leftover, name)
	}
	return leftover
}

func dockerLines(ctx context.Context, args ...string) ([]string, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			names = append(names, line)
		}
	}
	return names, nil
}

func serverUsesProxy(server *url.URL) bool {
	if server == nil {
		return false
	}
	proxy, err := http.ProxyFromEnvironment(&http.Request{URL: server})
	return err == nil && proxy != nil
}

func certificateFailure(err error) bool {
	var unknown x509.UnknownAuthorityError
	var hostname x509.HostnameError
	var invalid x509.CertificateInvalidError
	return errors.As(err, &unknown) || errors.As(err, &hostname) || errors.As(err, &invalid) || strings.Contains(err.Error(), "x509:")
}

func serverClockSkew(ctx context.Context, cfg configFile) (time.Duration, error) {
	p, err := newProtocol(cfg)
	if err != nil {
		return 0, err
	}
	defer p.http.CloseIdleConnections()
	probe, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	req, err := http.NewRequestWithContext(probe, http.MethodGet, strings.TrimRight(cfg.Server, "/")+"/readyz", nil)
	if err != nil {
		return 0, err
	}
	result, err := p.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer result.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(result.Body, 4096))
	stamp, err := http.ParseTime(result.Header.Get("Date"))
	if err != nil {
		return 0, err
	}
	return time.Since(stamp), nil
}
