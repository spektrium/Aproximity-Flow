package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/platform/buildinfo"
)

const helpText = `Aproximity Flow runner

The runner opens outbound connections to the server and executes leased jobs with Docker.
Jobs use bridge networking unless AFLOW_JOB_NETWORK=none. AFLOW_DOCKER_SOCKET is mounted only into jobs tagged docker-socket.

Usage:
  aproximity-runner --help
  aproximity-runner version
  aproximity-runner enroll --server URL --token-stdin --config runner.json
  aproximity-runner register --server URL --token-stdin --config runner.json
  aproximity-runner run --config runner.json
  aproximity-runner verify --config runner.json
  aproximity-runner doctor --config runner.json [--json]
  aproximity-runner service install [--root DIR] [--print]
  aproximity-runner service start|stop|restart|status|uninstall
  aproximity-runner update --file FILE --sha256 HEX [--target PATH] [--data-dir DIR] [--wait]
  aproximity-runner update --rollback --target PATH
  aproximity-runner unregister --config runner.json

register is enroll. With no flags on a terminal it asks for the server URL and enrollment token.
Options: --allow-insecure-http, --ca-file FILE, --data-dir DIR
The existing --token option or AFLOW_RUNNER_ENROLLMENT_TOKEN also works.
A persistent credential is not accepted as a process argument.
`

type configFile struct {
	Server    string    `json:"server"`
	Token     string    `json:"token"`
	RunnerID  uuid.UUID `json:"runner_id,omitzero"`
	AllowHTTP bool      `json:"allow_insecure_http,omitempty"`
	CAFile    string    `json:"ca_file,omitempty"`
	DataDir   string    `json:"data_dir,omitempty"`
}

type options struct {
	path, server, token, caFile, dataDir string
	allowHTTP, tokenStdin, jsonOutput    bool
	allowHTTPSet                         bool
}

func parseOptions(command string, args []string) (options, error) {
	var opts options
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&opts.path, "config", os.Getenv("AFLOW_RUNNER_CONFIG"), "")
	flags.StringVar(&opts.dataDir, "data-dir", os.Getenv("AFLOW_RUNNER_DATA_DIR"), "")
	flags.StringVar(&opts.caFile, "ca-file", os.Getenv("AFLOW_RUNNER_CA_FILE"), "")
	if raw, found := os.LookupEnv("AFLOW_RUNNER_ALLOW_HTTP"); found && raw != "" {
		var err error
		opts.allowHTTP, err = strconv.ParseBool(raw)
		if err != nil {
			return options{}, errors.New("AFLOW_RUNNER_ALLOW_HTTP must be a boolean")
		}
		opts.allowHTTPSet = true
	}
	flags.BoolVar(&opts.allowHTTP, "allow-insecure-http", opts.allowHTTP, "")
	switch command {
	case "enroll":
		flags.StringVar(&opts.server, "server", os.Getenv("AFLOW_RUNNER_SERVER"), "")
		flags.StringVar(&opts.token, "token", os.Getenv("AFLOW_RUNNER_ENROLLMENT_TOKEN"), "")
		flags.BoolVar(&opts.tokenStdin, "token-stdin", false, "")
	case "doctor":
		flags.BoolVar(&opts.jsonOutput, "json", false, "")
	}
	if err := flags.Parse(args); err != nil || opts.path == "" || flags.NArg() != 0 {
		return options{}, errors.New("invalid runner arguments")
	}
	flags.Visit(func(value *flag.Flag) {
		if value.Name == "allow-insecure-http" {
			opts.allowHTTPSet = true
		}
	})
	if command == "enroll" && (opts.server == "" || (opts.token == "" && !opts.tokenStdin) || (opts.token != "" && opts.tokenStdin)) {
		return options{}, errors.New("supply a server URL and one enrollment token source")
	}
	return opts, nil
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 {
		switch args[0] {
		case "--help", "-h", "help":
			fmt.Fprint(stdout, helpText)
			return 0
		case "--version", "version":
			fmt.Fprintln(stdout, buildinfo.Version)
			return 0
		}
	}
	if len(args) == 0 {
		fmt.Fprint(stderr, helpText)
		return 2
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	switch args[0] {
	case "service":
		return serviceCommand(args[1:], stdout, stderr)
	case "update":
		return updateCommand(ctx, args[1:], stdout, stderr)
	case "register":
		if len(args) == 1 {
			if !stdinTerminal() {
				fmt.Fprintln(stderr, "register needs --server and --token-stdin when stdin is not a terminal")
				return 2
			}
			serverURL, token, err := promptRegistration(os.Stdin, stderr)
			if err != nil || serverURL == "" || token == "" {
				fmt.Fprintln(stderr, "registration was not completed")
				return 2
			}
			err = enroll(ctx, options{path: "runner.json", server: serverURL, token: token}, os.Stdin, stdout)
			if err != nil {
				fmt.Fprintln(stderr, err.Error())
				return 1
			}
			return 0
		}
		args[0] = "enroll"
	case "unregister":
		return unregisterCommand(ctx, args[1:], stdout, stderr)
	}
	if args[0] != "enroll" && args[0] != "run" && args[0] != "doctor" && args[0] != "verify" {
		fmt.Fprint(stderr, helpText)
		return 2
	}
	command := args[0]
	if command == "verify" {
		command = "doctor"
	}
	opts, err := parseOptions(command, args[1:])
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if args[0] == "enroll" {
		err = enroll(ctx, opts, os.Stdin, stdout)
	} else {
		cfg, loadErr := loadConfig(opts)
		if loadErr != nil {
			fmt.Fprintln(stderr, loadErr)
			return 1
		}
		if args[0] == "doctor" {
			return doctor(ctx, cfg, opts.jsonOutput, stdout)
		}
		if args[0] == "verify" {
			return verifyRunner(ctx, cfg, stdout)
		}
		err = runAgent(ctx, cfg, stderr)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func unregisterCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	opts, err := parseOptions("doctor", args)
	if err != nil {
		fmt.Fprintln(stderr, "unregister needs --config")
		return 2
	}
	cfg, err := loadConfig(opts)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}
	p, err := newProtocol(cfg)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}
	defer p.http.CloseIdleConnections()
	requestCtx, stop := context.WithTimeout(ctx, 20*time.Second)
	err = p.call(requestCtx, "unregister", nil, map[string]any{}, true, cfg.RunnerID, nil)
	stop()
	if err != nil && !errors.Is(err, errEmpty) {
		fmt.Fprintln(stderr, diagnostic(err))
		return 1
	}
	fmt.Fprintln(stdout, "unregistered")
	return 0
}

func enroll(ctx context.Context, opts options, stdin io.Reader, stdout io.Writer) error {
	token := opts.token
	if opts.tokenStdin {
		data, err := io.ReadAll(io.LimitReader(stdin, 4097))
		if err != nil || len(data) > 4096 {
			return errors.New("could not read enrollment token")
		}
		token = strings.TrimSpace(string(data))
	}
	if token == "" {
		return errors.New("enrollment token is required")
	}
	cfg, err := resolveConfigPaths(opts, configFile{Server: opts.server})
	if err != nil {
		return err
	}
	p, err := newProtocol(cfg)
	if err != nil {
		return err
	}
	cfg.Server = p.server.String()
	lock, err := openRunnerLock(cfg.DataDir)
	if err != nil {
		return err
	}
	defer lock.Close()
	pendingPath := filepath.Join(cfg.DataDir, "enrollment.json")
	pending := struct {
		Server    string    `json:"server"`
		TokenHash string    `json:"token_hash"`
		RequestID uuid.UUID `json:"registration_request_id"`
		Proof     string    `json:"registration_proof"`
	}{}
	if data, err := readPrivateLimit(pendingPath, 8192, true); err == nil {
		if json.Unmarshal(data, &pending) != nil || pending.RequestID == uuid.Nil || pending.Proof == "" {
			return errors.New("invalid pending enrollment state")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return errors.New("could not read pending enrollment state")
	}
	if pending.Server != cfg.Server || pending.TokenHash != identity.TokenHash(token) {
		pending.Server, pending.TokenHash, pending.RequestID = cfg.Server, identity.TokenHash(token), uuid.New()
		pending.Proof, err = identity.RandomToken(32)
		if err != nil || writePrivateJSON(pendingPath, pending) != nil {
			return errors.New("could not save pending enrollment state")
		}
	}
	var reply struct {
		Token  string        `json:"token"`
		Runner engine.Runner `json:"runner"`
	}
	enrollmentCtx, stop := context.WithTimeout(ctx, 40*time.Second)
	defer stop()
	err = p.call(enrollmentCtx, "enroll", nil, map[string]any{
		"token": token, "protocol": engine.CurrentProtocolVersion, "version": buildinfo.Version,
		"registration_request_id": pending.RequestID, "registration_proof": pending.Proof,
	}, false, uuid.Nil, &reply)
	if err != nil {
		return fmt.Errorf("enrollment: %s", diagnostic(err))
	}
	if reply.Token == "" || reply.Runner.ID == uuid.Nil {
		return errors.New("enrollment response did not contain an identity")
	}
	cfg.Token, cfg.RunnerID = reply.Token, reply.Runner.ID
	if err := writePrivateJSON(opts.path, cfg); err != nil {
		return errors.New("could not persist runner credentials")
	}
	if err := os.Remove(pendingPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("credentials saved but pending enrollment could not be removed")
	}
	fmt.Fprintln(stdout, "enrolled")
	return nil
}

func loadConfig(opts options) (configFile, error) {
	data, err := readPrivateLimit(opts.path, 64<<10, true)
	if err != nil {
		return configFile{}, errors.New("could not read runner config with private permissions (0600)")
	}
	var cfg configFile
	if json.Unmarshal(data, &cfg) != nil || cfg.Server == "" || cfg.Token == "" {
		return configFile{}, errors.New("the runner config is not valid")
	}
	return resolveConfigPaths(opts, cfg)
}

func resolveConfigPaths(opts options, cfg configFile) (configFile, error) {
	if opts.allowHTTPSet {
		cfg.AllowHTTP = opts.allowHTTP
	}
	if opts.dataDir != "" {
		cfg.DataDir = opts.dataDir
	}
	if cfg.DataDir == "" {
		cfg.DataDir = opts.path + ".data"
	}
	if opts.caFile != "" {
		cfg.CAFile = opts.caFile
	}
	var err error
	cfg.DataDir, err = filepath.Abs(cfg.DataDir)
	if err == nil && cfg.CAFile != "" {
		cfg.CAFile, err = filepath.Abs(cfg.CAFile)
	}
	if err != nil {
		return configFile{}, errors.New("invalid runner configuration path")
	}
	return cfg, nil
}

func readPrivateLimit(path string, limit int64, private bool) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || (private && runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0) {
		return nil, errors.New("expected a regular file with safe permissions")
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if len(data) > int(limit) {
		return nil, errors.New("file is too large")
	}
	return data, err
}

func writePrivateJSON(path string, val any) error {
	data, err := json.MarshalIndent(val, "", "  ")
	if err != nil {
		return err
	}
	return writePrivate(path, append(data, '\n'))
}

func writePrivate(path string, data []byte) error {
	return writeAtomic(path, data, 0o600)
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	file, err := os.CreateTemp(dir, ".aflow-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err = file.Chmod(mode); err == nil {
		_, err = file.Write(data)
	}
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		return nil
	}
	parent, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer parent.Close()
	return parent.Sync()
}

func openRunnerLock(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, errors.New("could not create runner data directory")
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() || (runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0) {
		return nil, errors.New("runner data directory must be private (0700)")
	}
	file, err := os.OpenFile(filepath.Join(dir, "runner.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, errors.New("could not open runner process lock")
	}
	if err := tryLock(file); err != nil {
		file.Close()
		return nil, errors.New("runner data directory is locked by another process")
	}
	return file, nil
}
