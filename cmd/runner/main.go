package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/platform/buildinfo"
)

const helpText = `Aproximity Flow runner

The runner opens outbound connections to the server and executes leased jobs
with Docker. It does not open inbound ports.

Usage:
  aproximity-runner --help
  aproximity-runner --version
  aproximity-runner enroll --server URL --token TOKEN --config runner.json
  aproximity-runner run --config runner.json
`

type configFile struct {
	Server string `json:"server"`
	Token  string `json:"token"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, helpText)
		return 2
	}
	switch args[0] {
	case "--help", "-h", "help":
		fmt.Fprint(stdout, helpText)
		return 0
	case "--version", "version":
		fmt.Fprintln(stdout, buildinfo.Version)
		return 0
	case "enroll":
		return enroll(args[1:], stdout, stderr)
	case "run":
		return runAgent(args[1:], stderr)
	default:
		fmt.Fprintf(stderr, "unknown argument %q\n", args[0])
		fmt.Fprint(stderr, helpText)
		return 2
	}
}

func enroll(args []string, stdout, stderr io.Writer) int {
	server, token, path := flagValue(args, "--server"), flagValue(args, "--token"), flagValue(args, "--config")
	if server == "" || token == "" || path == "" {
		fmt.Fprint(stderr, helpText)
		return 2
	}
	body, _ := json.Marshal(map[string]any{"token": token, "version": buildinfo.Version, "protocol": engine.ProtocolVersion})
	response, err := http.Post(strings.TrimRight(server, "/")+"/runner/v1/enroll", "application/json", bytes.NewReader(body))
	if err != nil {
		fmt.Fprintln(stderr, "enrollment failed")
		return 1
	}
	defer response.Body.Close()
	payload, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if response.StatusCode != http.StatusCreated {
		fmt.Fprintln(stderr, "enrollment rejected")
		return 1
	}
	var parsed struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(payload, &parsed); err != nil || parsed.Token == "" {
		fmt.Fprintln(stderr, "enrollment rejected")
		return 1
	}
	encoded, _ := json.MarshalIndent(configFile{Server: server, Token: parsed.Token}, "", "  ")
	if err := os.WriteFile(path, append(encoded, '\n'), 0o600); err != nil {
		fmt.Fprintln(stderr, "could not write the config")
		return 1
	}
	fmt.Fprintln(stdout, "enrolled")
	return 0
}

func runAgent(args []string, stderr io.Writer) int {
	path := flagValue(args, "--config")
	if path == "" {
		fmt.Fprint(stderr, helpText)
		return 2
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(stderr, "could not read the config")
		return 1
	}
	var cfg configFile
	if err := json.Unmarshal(raw, &cfg); err != nil || cfg.Server == "" || cfg.Token == "" {
		fmt.Fprintln(stderr, "the config is not valid")
		return 1
	}
	client := &protocol{server: strings.TrimRight(cfg.Server, "/"), token: cfg.Token, http: &http.Client{Timeout: 40 * time.Second}}
	if err := client.loop(); err != nil {
		fmt.Fprintln(stderr, "runner stopped")
		return 1
	}
	return 0
}

func flagValue(args []string, name string) string {
	for i := 0; i < len(args)-1; i++ {
		if args[i] == name {
			return args[i+1]
		}
	}
	return ""
}

type protocol struct {
	server string
	token  string
	http   *http.Client
}

func (p *protocol) loop() error {
	for {
		if err := p.heartbeat(); err != nil {
			return err
		}
		grant, err := p.acquire()
		if err != nil {
			return err
		}
		if grant == nil {
			continue
		}
		if err := executeGrant(p, *grant); err != nil {
			return err
		}
	}
}

func (p *protocol) heartbeat() error {
	return p.call(http.MethodPost, "/runner/v1/heartbeat", map[string]any{"version": buildinfo.Version, "protocol": engine.ProtocolVersion}, true, nil)
}

func (p *protocol) acquire() (*engine.Grant, error) {
	var grant engine.Grant
	err := p.call(http.MethodPost, "/runner/v1/acquire?wait=20", nil, true, &grant)
	if err == errEmpty {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if grant.AttemptID == uuid.Nil {
		return nil, nil
	}
	return &grant, nil
}

func (p *protocol) Start(attemptID string, epoch int64) error {
	id, err := uuid.Parse(attemptID)
	if err != nil {
		return err
	}
	return p.call(http.MethodPost, "/runner/v1/start", map[string]any{"attempt_id": id, "fencing_epoch": epoch}, true, nil)
}

func (p *protocol) Renew(leaseID string, epoch int64) (engine.Renewal, error) {
	id, err := uuid.Parse(leaseID)
	if err != nil {
		return engine.Renewal{}, err
	}
	var renewal engine.Renewal
	err = p.call(http.MethodPost, "/runner/v1/renew", map[string]any{"lease_id": id, "fencing_epoch": epoch}, true, &renewal)
	return renewal, err
}

func (p *protocol) Upload(attemptID string, epoch, sequence int64, payload []byte) error {
	id, err := uuid.Parse(attemptID)
	if err != nil {
		return err
	}
	return p.call(http.MethodPost, "/runner/v1/logs", map[string]any{
		"attempt_id": id, "fencing_epoch": epoch, "sequence": sequence, "data": base64.StdEncoding.EncodeToString(payload),
	}, true, nil)
}

func (p *protocol) Finish(attemptID string, epoch int64, result string) error {
	id, err := uuid.Parse(attemptID)
	if err != nil {
		return err
	}
	return p.call(http.MethodPost, "/runner/v1/finish", map[string]any{"attempt_id": id, "fencing_epoch": epoch, "result": result}, true, nil)
}

var errEmpty = fmt.Errorf("empty")

func (p *protocol) call(method, path string, body any, auth bool, dest any) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequest(method, p.server+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if auth {
		request.Header.Set("Authorization", "Bearer "+p.token)
	}
	response, err := p.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	payload, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if response.StatusCode == http.StatusNoContent {
		if dest != nil {
			return errEmpty
		}
		return nil
	}
	if response.StatusCode >= 300 {
		return fmt.Errorf("status %d", response.StatusCode)
	}
	if dest != nil && len(payload) > 0 {
		return json.Unmarshal(payload, dest)
	}
	return nil
}
