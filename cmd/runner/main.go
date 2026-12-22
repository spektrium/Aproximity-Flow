package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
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

type configFile struct {
	Server    string    `json:"server"`
	Token     string    `json:"token"`
	RunnerID  uuid.UUID `json:"runner_id,omitzero"`
	AllowHTTP bool      `json:"allow_insecure_http,omitempty"`
	CAFile    string    `json:"ca_file,omitempty"`
	DataDir   string    `json:"data_dir,omitempty"`
}

type options struct {
	path, server, token, tokenFile, caFile, dataDir string
	allowHTTP, tokenStdin, jsonOutput, force        bool
	allowHTTPSet                                    bool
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
		flags.StringVar(&opts.tokenFile, "token-file", os.Getenv("AFLOW_RUNNER_TOKEN_FILE"), "")
		flags.BoolVar(&opts.tokenStdin, "token-stdin", false, "")
		flags.BoolVar(&opts.force, "force", false, "")
		flags.BoolVar(&opts.jsonOutput, "json", false, "")
	case "doctor", "status", "config":
		flags.BoolVar(&opts.jsonOutput, "json", false, "")
	}
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return options{}, errors.New("invalid runner arguments")
	}
	opts, err := resolveCommandPath(command, opts)
	if err != nil {
		return options{}, err
	}
	flags.Visit(func(value *flag.Flag) {
		if value.Name == "allow-insecure-http" {
			opts.allowHTTPSet = true
		}
	})
	if command == "enroll" {
		if opts.server == "" {
			return options{}, errors.New("enrollment needs --server")
		}
		sources := 0
		if opts.token != "" {
			sources++
		}
		if opts.tokenStdin {
			sources++
		}
		if opts.tokenFile != "" {
			sources++
		}
		if sources > 1 {
			return options{}, errors.New("supply one enrollment token source")
		}
	}
	return opts, nil
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 {
		switch args[0] {
		case "--help", "-h":
			return writeHelp(stdout, "")
		case "help":
			return writeHelp(stdout, "")
		case "--version":
			fmt.Fprintln(stdout, buildinfo.Version)
			return 0
		}
	}
	if len(args) > 0 && (args[0] == "help" || args[0] == "--help") {
		command := ""
		if len(args) > 1 {
			command = args[1]
		}
		return writeHelp(stdout, command)
	}
	if len(args) > 1 && (args[len(args)-1] == "--help" || args[len(args)-1] == "-h") {
		return writeHelp(stdout, args[0])
	}
	if len(args) > 0 && args[0] == "version" {
		return versionCommand(args[1:], stdout, stderr)
	}
	if len(args) == 0 {
		return launchDefault(stdout, stderr)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	switch args[0] {
	case "service":
		return serviceCommand(args[1:], stdout, stderr)
	case "update":
		return updateCommand(ctx, args[1:], stdout, stderr)
	case "config":
		return configCommand(args[1:], stdout, stderr)
	case "logs":
		return logsCommand(args[1:], stdout, stderr)
	case "health":
		return healthCommand(ctx, args[1:], stdout, stderr)
	case "register":
		if !registerUsesAutomation(args[1:]) {
			return interactiveRegister(ctx, stdout, stderr)
		}
		args[0] = "enroll"
	case "unregister":
		return unregisterCommand(ctx, args[1:], stdout, stderr)
	case "status":
		return statusCommand(args[1:], stdout, stderr)
	case "drain", "resume":
		return drainCommand(args[0], args[1:], stdout, stderr)
	}
	if args[0] != "enroll" && args[0] != "run" && args[0] != "doctor" && args[0] != "verify" {
		fmt.Fprintf(stderr, "unknown command %q\nRun aproximity-runner help for usage.\n", args[0])
		return 2
	}
	command := args[0]
	if command == "verify" {
		command = "doctor"
	}
	opts, err := parseOptions(command, args[1:])
	if err != nil {
		if (args[0] == "doctor" || args[0] == "verify") && errors.Is(err, errConfigRequired) {
			return doctor(ctx, options{}, configFile{}, err, false, stdout)
		}
		fmt.Fprintln(stderr, err)
		return 2
	}
	if args[0] == "enroll" {
		err = enroll(ctx, opts, os.Stdin, stdout)
	} else {
		if args[0] == "doctor" || args[0] == "verify" {
			cfg, loadErr := loadConfig(opts)
			return doctor(ctx, opts, cfg, loadErr, opts.jsonOutput, stdout)
		}
		cfg, loadErr := loadConfig(opts)
		if loadErr != nil {
			fmt.Fprintln(stderr, loadErr)
			return 1
		}
		err = runAgent(ctx, cfg, stderr)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func hasEnrollFlags(args []string) bool {
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			return true
		}
	}
	return false
}

func registerUsesAutomation(args []string) bool {
	if hasEnrollFlags(args) {
		return true
	}
	if os.Getenv("AFLOW_RUNNER_SERVER") == "" {
		return false
	}
	return os.Getenv("AFLOW_RUNNER_ENROLLMENT_TOKEN") != "" || os.Getenv("AFLOW_RUNNER_TOKEN_FILE") != ""
}

func launchDefault(stdout, stderr io.Writer) int {
	path := discoverConfigPath()
	if path != "" && !configFilePresent(path) {
		path = ""
	}
	interactive := stdinTerminal() && stderrTerminal()
	if path == "" {
		if !interactive {
			fmt.Fprintln(stderr, "runner is not configured; pass --config or run aproximity-runner register")
			return 2
		}
		writeBanner(stderr)
		fmt.Fprintln(stderr, "Aproximity Flow Runner "+buildinfo.Version)
		fmt.Fprintln(stderr, "This runner is not registered yet.")
		fmt.Fprintln(stderr, "Starting interactive registration.")
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		return interactiveRegister(ctx, stdout, stderr)
	}
	opts, err := resolveCommandPath("status", options{path: path})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if !interactive {
		return statusCommand([]string{"--config", opts.path}, stdout, stderr)
	}
	writeBanner(stderr)
	fmt.Fprintln(stderr, "Aproximity Flow Runner "+buildinfo.Version)
	fmt.Fprintln(stderr, "This runner is already registered. Registration was not repeated.")
	code := statusCommand([]string{"--config", opts.path}, stdout, stderr)
	fmt.Fprintln(stderr, "Next: aproximity-runner run")
	fmt.Fprintln(stderr, "      aproximity-runner doctor")
	fmt.Fprintln(stderr, "      aproximity-runner status")
	fmt.Fprintln(stderr, "      aproximity-runner service start")
	return code
}

func interactiveRegister(ctx context.Context, stdout, stderr io.Writer) int {
	if !stdinTerminal() {
		fmt.Fprintln(stderr, "register needs --server and --token-stdin when stdin is not a terminal")
		return 2
	}
	prompt, err := promptRegistration(ctx, os.Stdin, stderr)
	if err != nil || prompt.Server == "" || prompt.Token == "" {
		fmt.Fprintln(stderr)
		if err != nil {
			fmt.Fprintln(stderr, err.Error())
		} else {
			fmt.Fprintln(stderr, "registration needs a server URL and an enrollment token")
		}
		return 2
	}
	path := prompt.ConfigPath
	if path == "" {
		path = defaultEnrollConfigPath()
	}
	dataDir := prompt.DataDir
	if dataDir == "" {
		dataDir = defaultDataDir(path)
	}
	if prompt.InstallService && (path != packagedConfigPath || dataDir != packagedDataDir) {
		fmt.Fprintln(stderr, "the systemd service uses /etc/aflow/runner.json and /var/lib/aflow; registration was not started")
		return 2
	}
	err = enroll(ctx, options{path: path, server: prompt.Server, token: prompt.Token, caFile: prompt.CAFile, dataDir: dataDir, allowHTTP: prompt.AllowHTTP, allowHTTPSet: prompt.AllowHTTP}, os.Stdin, stdout)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}
	if prompt.InstallService {
		if code := serviceCommand([]string{"install"}, stdout, stderr); code != 0 {
			fmt.Fprintln(stderr, "registration succeeded, but the service was not installed")
			return 1
		}
		if err := enableAndStartService(); err != nil {
			fmt.Fprintln(stderr, "registration succeeded, but the service was not enabled and started")
			fmt.Fprintln(stderr, err.Error())
			return 1
		}
		fmt.Fprintln(stdout, "service enabled and started")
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
	if !opts.force {
		if _, err := os.Stat(opts.path); err == nil {
			existing, err := loadConfig(options{path: opts.path})
			if err != nil {
				return err
			}
			if existing.RunnerID != uuid.Nil {
				if opts.server != "" && !sameOrigin(existing.Server, opts.server) {
					return errors.New("this configuration is already enrolled with another server")
				}
				return reportEnrollment(stdout, "already_enrolled", existing, engine.Runner{ID: existing.RunnerID}, opts.jsonOutput)
			}
		}
	}
	token := opts.token
	if opts.tokenFile != "" {
		var err error
		token, err = readTokenFile(opts.tokenFile)
		if err != nil {
			return err
		}
	}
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
	if err := os.MkdirAll(filepath.Dir(opts.path), 0o700); err != nil {
		return errors.New("could not create the configuration directory")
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
		recovery := filepath.Join(cfg.DataDir, "runner.recovered.json")
		if writePrivateJSON(recovery, cfg) == nil {
			return fmt.Errorf("server registered this runner, but %s could not be saved; credentials are in %s; copy that file to the config path or retry the same register command with the same token", opts.path, recovery)
		}
		return errors.New("server registered this runner, but local credentials could not be saved; retry the same register command with the same token and the same data directory; do not create a second runner")
	}
	if err := os.Remove(pendingPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("credentials saved but pending enrollment could not be removed")
	}
	_ = os.Remove(filepath.Join(cfg.DataDir, "runner.recovered.json"))
	if err := adoptPackagedIdentity(opts.path, cfg.DataDir); err != nil {
		return err
	}
	return reportEnrollment(stdout, "enrolled", cfg, reply.Runner, opts.jsonOutput)
}

func reportEnrollment(stdout io.Writer, status string, cfg configFile, runner engine.Runner, asJSON bool) error {
	if asJSON {
		payload := map[string]any{
			"status": status, "runner_id": cfg.RunnerID.String(), "name": runner.Name,
			"executor": runner.Executor, "tags": runner.Tags, "protected": runner.Protected, "concurrency": runner.Concurrency,
		}
		return json.NewEncoder(stdout).Encode(payload)
	}
	fmt.Fprintln(stdout, status)
	if runner.Name != "" || runner.Executor != "" {
		fmt.Fprintf(stdout, "name %s\nexecutor %s\nprotected %t\nconcurrency %d\n", runner.Name, runner.Executor, runner.Protected, runner.Concurrency)
		if len(runner.Tags) > 0 {
			fmt.Fprintf(stdout, "tags %s\n", strings.Join(runner.Tags, ","))
		}
	}
	return nil
}

func sameOrigin(left, right string) bool {
	a, errA := url.Parse(left)
	b, errB := url.Parse(right)
	if errA != nil || errB != nil || a.Host == "" || b.Host == "" {
		return strings.TrimRight(left, "/") == strings.TrimRight(right, "/")
	}
	return a.Scheme == b.Scheme && strings.EqualFold(a.Host, b.Host)
}

func readTokenFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 || len(data) > 4096 {
		return "", errors.New("could not read the enrollment token file")
	}
	token := strings.TrimSpace(string(data))
	if token == "" || strings.ContainsAny(token, "\r\n") {
		return "", errors.New("could not read the enrollment token file")
	}
	return token, nil
}

func loadConfig(opts options) (configFile, error) {
	data, err := readPrivateLimit(opts.path, 64<<10, true)
	if errors.Is(err, os.ErrNotExist) {
		return configFile{}, errors.New("runner is not configured")
	}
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
	} else if value := os.Getenv("AFLOW_RUNNER_DATA_DIR"); value != "" {
		cfg.DataDir = value
	}
	if cfg.DataDir == "" {
		if fallback := defaultDataDir(opts.path); fallback != "" {
			cfg.DataDir = fallback
		} else {
			cfg.DataDir = opts.path + ".data"
		}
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
	link, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if link.Mode()&os.ModeSymlink != 0 || !link.Mode().IsRegular() {
		return nil, errors.New("expected a regular file with safe permissions")
	}
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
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
