package modules

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"aproximity.dev/flow/internal/runctx"
)

var imageRef = regexp.MustCompile(`^[a-z0-9][a-z0-9._:/-]{0,200}$`)

// Execute runs one built-in module or an allowlisted plugin.
// A validation error does not start the module.
func Execute(ctx context.Context, call Call) (Result, error) {
	if call.Context == nil {
		return Result{}, fail("context", "context", "The module has no execution context.")
	}
	if !Supports(call.Module, call.Context.Kind()) {
		return Result{}, fail("uses", "context", call.Module.ID()+" does not run in the "+call.Context.Kind()+" context.")
	}
	if err := Check(call.Module, call.Inputs); err != nil {
		return Result{}, err
	}
	for _, bin := range call.Module.Executables {
		if !call.Context.Has(ctx, bin) {
			if call.Module.Namespace == "ansible" {
				return Result{}, missingAnsibleExecutable(bin)
			}
			return Result{}, fail("uses", "executable", bin+" is not available in this execution context.")
		}
	}
	if call.Module.Namespace == "ext" {
		return runPlugin(ctx, call)
	}
	switch call.Module.ID() {
	case "ssh.setup":
		return sshSetup(ctx, call)
	case "ssh.exec":
		return sshExec(ctx, call)
	case "ssh.upload":
		return sshCopy(ctx, call, true)
	case "ssh.download":
		return sshCopy(ctx, call, false)
	case "docker.login":
		return dockerLogin(ctx, call)
	case "docker.logout":
		return dockerLogout(ctx, call)
	case "docker.build":
		return dockerBuild(ctx, call)
	case "docker.push", "docker.pull", "docker.tag", "docker.run", "docker.stop", "docker.remove", "docker.inspect":
		return dockerSimple(ctx, call)
	case "compose.validate", "compose.pull", "compose.build", "compose.up", "compose.down", "compose.restart", "compose.ps", "compose.logs":
		return composeRun(ctx, call)
	case "ansible.install", "ansible.collection_install", "ansible.inventory", "ansible.playbook", "ansible.lint":
		return ansibleRun(ctx, call)
	case "fs.mkdir", "fs.copy", "fs.remove", "fs.archive", "fs.extract", "fs.exists":
		return fsRun(ctx, call)
	case "http.request", "http.download", "http.healthcheck", "notify.webhook", "notify.telegram":
		return httpRun(ctx, call)
	case "notify.email":
		return emailRun(ctx, call)
	case "git.clone", "git.fetch", "git.tag", "git.push":
		return gitRun(ctx, call)
	case "secret.file", "secret.env":
		return secretRun(ctx, call)
	case "artifact.upload", "artifact.download", "artifact.verify":
		return artifactRun(ctx, call)
	default:
		if call.Module.Namespace == "tofu" || call.Module.Namespace == "terraform" {
			return iacRun(ctx, call)
		}
		return Result{}, fail("uses", "unsupported", "This module has no executor.")
	}
}

// Check applies rules that a field list cannot express.
func Check(module Descriptor, inputs map[string]any) error {
	switch module.Namespace {
	case "ansible":
		if module.Name == "collection_install" {
			id := text(inputs, "server_id")
			if id == "" && (inputs["server"] != nil || inputs["token"] != nil) {
				return fail("server_id", "required", "Add server_id when using a private collection server.")
			}
			if id != "" && !regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,39}$`).MatchString(id) {
				return fail("server_id", "invalid", "Use a Galaxy server identifier containing letters, digits and underscores.")
			}
		}
	case "ssh":
		if text(inputs, "pinned_host_key") == "" && inputs["known_hosts"] == nil {
			return fail("known_hosts", "required", "Add known_hosts or pinned_host_key. Host keys are not accepted automatically.")
		}
		if err := checkHost(text(inputs, "host")); err != nil {
			return err
		}
		if user := text(inputs, "user"); !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,31}$`).MatchString(user) {
			return fail("user", "invalid", "The SSH user contains unsupported characters.")
		}
		if module.Name == "setup" {
			auth, _ := inputs["auth"].(map[string]any)
			if auth["private_key"] == nil {
				return fail("auth.private_key", "required", "ssh.setup writes a key file for later steps. Use ssh.session for password authentication.")
			}
		}
	case "docker":
		if module.Name == "build" {
			if truth(inputs, "load") && len(stringList(inputs["platforms"])) > 1 {
				return fail("platforms", "context", "A multi-platform build cannot be loaded into the local image store.")
			}
			tags := stringList(inputs["tags"])
			if len(tags) == 0 {
				return fail("tags", "required", "Add at least one Docker image tag.")
			}
			for _, tag := range tags {
				if !imageRef.MatchString(tag) {
					return fail("tags", "invalid", "A tag contains unsupported characters.")
				}
			}
		}
		for _, key := range []string{"image", "source", "target", "registry"} {
			if value := text(inputs, key); value != "" && !imageRef.MatchString(value) && key != "target" {
				return fail(key, "invalid", "The image reference contains unsupported characters.")
			}
		}
	}
	return nil
}

func cli(ctx context.Context, call Call, argv []string, stdin []byte, env map[string]string) (Result, error) {
	result, err := cliCaptured(ctx, call, argv, stdin, env)
	if call.ExecuteLogged != nil {
		result.Logs = ""
	}
	return result, err
}

func cliCaptured(ctx context.Context, call Call, argv []string, stdin []byte, env map[string]string) (Result, error) {
	var reader io.Reader
	if stdin != nil {
		reader = bytes.NewReader(stdin)
	}
	ran, err := call.execute(ctx, call.Context, runctx.Exec{Argv: argv, Dir: call.Workdir, Env: commandEnv(call, env), Stdin: reader}, true)
	return cliResult(call, ran, err)
}

func cliResult(call Call, ran runctx.Result, err error) (Result, error) {
	result := Result{ExitCode: ran.ExitCode, Unknown: ran.Unknown, Logs: mask(string(ran.Stdout)+string(ran.Stderr), call.Secrets)}
	if err != nil && ran.Unknown {
		return result, err
	}
	if result.ExitCode != 0 {
		return result, fail("uses", "exit", call.Module.ID()+" exited "+strconv.Itoa(result.ExitCode)+".")
	}
	return result, err
}

func commandEnv(call Call, env map[string]string) map[string]string {
	merged := make(map[string]string, len(call.Env)+len(env))
	if call.Context.Kind() == "local" {
		for key, value := range call.Env {
			merged[key] = value
		}
	}
	for key, value := range env {
		merged[key] = value
	}
	return merged
}

func text(inputs map[string]any, key string) string {
	value, _ := inputs[key].(string)
	return value
}

func truth(inputs map[string]any, key string) bool {
	value, _ := inputs[key].(bool)
	return value
}

func integer(inputs map[string]any, key string) int {
	switch value := inputs[key].(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	default:
		return 0
	}
}

func stringAny(value any) []any {
	items, _ := value.([]any)
	return items
}

func stringList(value any) []string {
	switch typed := value.(type) {
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			text, _ := item.(string)
			if text != "" {
				out = append(out, text)
			}
		}
		return out
	case []string:
		return typed
	default:
		return nil
	}
}

func stringMap(value any) map[string]string {
	typed, _ := value.(map[string]any)
	out := map[string]string{}
	for key, item := range typed {
		text, _ := item.(string)
		out[key] = text
	}
	return out
}

func secretValue(call Call, value any) (string, error) {
	ref, _ := value.(map[string]any)
	name, _ := ref["$secret"].(string)
	if name == "" {
		return "", fail("secrets", "secret_reference", "A secret reference is missing.")
	}
	got, ok := call.Secrets[name]
	if !ok {
		return "", fail("secrets."+name, "secret_unavailable", "Secret "+name+" is not available for this run. A protected secret requires a protected run.")
	}
	return got, nil
}

func checkHost(host string) error {
	if host == "" || len(host) > 253 || strings.ContainsAny(host, " \t\r\n'\"`$\\;") {
		return fail("host", "invalid", "The host contains unsupported characters.")
	}
	return nil
}

func mask(logs string, secrets map[string]string) string {
	for _, value := range secrets {
		if len(value) >= 4 {
			logs = strings.ReplaceAll(logs, value, "***")
		}
	}
	return logs
}

func digestText(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func credentialFile(ctx context.Context, call Call, input any, filename string) (string, error) {
	if call.Context.Kind() == "local" {
		ref, _ := input.(map[string]any)
		name, _ := ref["$secret"].(string)
		if path := call.SecretPaths[name]; path != "" {
			return path, nil
		}
	}
	value, err := secretValue(call, input)
	if err != nil {
		return "", err
	}
	return writeSecret(ctx, call, filename, []byte(value))
}

func writeSecret(ctx context.Context, call Call, name string, body []byte) (string, error) {
	dest, err := call.Context.SecretPath(name)
	if err != nil {
		return "", err
	}
	if err := call.Context.WriteFile(ctx, dest, body, 0o600); err != nil {
		return "", err
	}
	return dest, nil
}

func runPlugin(ctx context.Context, call Call) (Result, error) {
	if call.Context.Kind() != "local" {
		return Result{}, fail("uses", "context", "External plugins run only in the local context in this release.")
	}
	if call.Plugins == "" {
		return Result{}, fail("uses", "plugin_unavailable", "This runner has no plugin directory.")
	}
	path := call.Plugins + "/" + call.Module.Name + "/" + call.Module.Version + "/plugin"
	body, err := os.ReadFile(path)
	if err != nil {
		return Result{}, fail("uses", "plugin_unavailable", "The pinned plugin is not installed on this runner.")
	}
	if digestText(string(body)) != call.Module.Pin() {
		return Result{}, fail("uses", "plugin_digest", "The installed plugin does not match the pinned digest.")
	}
	payload, _ := json.Marshal(map[string]any{"module": call.Module.ID(), "version": call.Module.Version, "inputs": call.Inputs})
	ran, err := call.execute(ctx, call.Context, runctx.Exec{
		Argv: []string{path}, Stdin: bytes.NewReader(payload),
		Env: map[string]string{"AFLOW_PLUGIN": "1", "PATH": os.Getenv("PATH")},
	}, false)
	logs := string(ran.Stderr)
	if call.ExecuteLogged != nil {
		logs = ""
	}
	if err != nil && ran.Unknown {
		return Result{Unknown: true, Logs: logs}, err
	}
	var decoded struct {
		Outputs  map[string]string `json:"outputs"`
		ExitCode int               `json:"exit_code"`
	}
	if json.Unmarshal(ran.Stdout, &decoded) != nil {
		return Result{ExitCode: ran.ExitCode, Logs: logs}, fail("uses", "plugin", "The plugin did not return a JSON result.")
	}
	if decoded.ExitCode != 0 {
		return Result{ExitCode: decoded.ExitCode, Logs: logs}, fail("uses", "exit", "The plugin failed.")
	}
	return Result{Outputs: decoded.Outputs, Logs: logs}, nil
}

// Doer is implemented by a context that can perform HTTP itself.
type Doer interface {
	Do(ctx context.Context, method, rawURL string, headers map[string]string, body []byte, timeout time.Duration, limit int64) (int, []byte, error)
}

func httpCall(ctx context.Context, call Call, method, rawURL string, headers map[string]string, body []byte, limit int64) (int, []byte, error) {
	if doer, ok := call.Context.(Doer); ok {
		return doer.Do(ctx, method, rawURL, headers, body, 30*time.Second, limit)
	}
	argv := []string{"curl", "--silent", "--show-error", "--fail-with-body", "--max-time", "30", "-X", method, "--output", "-"}
	for key, value := range headers {
		argv = append(argv, "-H", key+": "+value)
	}
	argv = append(argv, rawURL)
	ran, err := call.Context.Execute(ctx, runctx.Exec{Argv: argv, Stdin: bytes.NewReader(body)})
	if err != nil {
		return 0, nil, err
	}
	if ran.ExitCode != 0 {
		return 0, ran.Stdout, fail("url", "http", "The remote HTTP command failed.")
	}
	return 200, ran.Stdout, nil
}
