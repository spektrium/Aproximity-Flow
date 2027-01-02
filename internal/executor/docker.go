// Package executor runs a leased job in a short-lived container.
package executor

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"aproximity.dev/flow/internal/runctx"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	imagePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._:/-]{0,200}$`)
	shaPattern   = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// Step is one shell command inside the job container.
type Step struct {
	Name string
	Run  string
}

// WorkspaceFile is written into the job workspace after checkout and before the job starts.
type WorkspaceFile struct {
	Private bool
	Path    string
	Body    []byte
	From    string
	Size    int64
}

// Spec is the work for one attempt. The container does not see the host filesystem
// except for a Docker socket the runner itself was configured to offer.
type Spec struct {
	AttemptID      string
	Image          string
	Steps          []Step
	Timeout        time.Duration
	Repository     string
	SHA            string
	Env            map[string]string
	SecretFiles    map[string]string
	SecretEnv      map[string]string
	Files          []WorkspaceFile
	UseDocker      bool
	CheckoutUser   string
	CheckoutSecret string
	// Hold keeps the container alive so version 3 can run one process per step.
	// Version 1 and 2 leave it false and keep a single shell script.
	Hold bool
	// Services run on this attempt's network and are not shared with other jobs.
	Services []Service
	// NetworkMode is internal when the server enforced an internal profile.
	// NetworkName is the attempt network the job joins. Empty keeps the runner policy.
	NetworkMode string
	NetworkName string
	DNS         []string
	CAPath      string
	KnownHosts  string
}

// Service is one container that exists only for this attempt.
type Service struct {
	SecretNames    []string
	Name           string
	Image          string
	Env            map[string]string
	Command        []string
	Entrypoint     []string
	HealthCommand  []string
	StartupTimeout time.Duration
	CPUs           string
	Memory         string
	Pids           string
	Aliases        []string
}

// Policy is the operator's limit for every job on this runner.
// A zero policy keeps the historical locked-down command.
type Policy struct {
	Network     string
	CPUs        string
	Memory      string
	Pids        string
	BuildMemory string
	BuildPids   string
	Socket      string
}

// Docker drives the local Docker CLI.
type Docker struct {
	Bin    string
	Policy Policy
}

func (d Docker) bin() string {
	if d.Bin != "" {
		return d.Bin
	}
	return "docker"
}

// Run creates a workspace volume, checks out the requested SHA, and runs the steps.
func (d Docker) Run(ctx context.Context, spec Spec, output io.Writer) (int, error) {
	if err := Validate(spec); err != nil {
		return 0, err
	}
	if spec.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, spec.Timeout)
		defer cancel()
	}
	volume := "aflow-" + spec.AttemptID
	name := "aflow-job-" + spec.AttemptID
	if err := d.exec(ctx, "volume", "create", "--label", "aflow.attempt="+spec.AttemptID, volume); err != nil {
		return 0, err
	}
	if label, err := d.output(ctx, "volume", "inspect", "--format", `{{index .Labels "aflow.attempt"}}`, volume); err != nil || strings.TrimSpace(string(label)) != spec.AttemptID {
		return 0, ErrResourceOwnership
	}
	defer d.Cleanup(context.Background(), spec.AttemptID)
	if spec.Repository != "" {
		if err := d.ensureImage(ctx, spec.Image); err != nil {
			return 0, err
		}
		uid, gid, err := d.workspaceOwner(ctx, spec.Image)
		if err != nil {
			return 0, err
		}
		if err := d.execStdin(ctx, checkoutInput(spec), checkoutArgs(volume, spec.Repository, spec.SHA, uid, gid)...); err != nil {
			return 1, err
		}
	}
	if output == nil {
		output = io.Discard
	}
	// Let Docker settle create even if cancellation arrives. Killing an in-flight
	// docker run can leave a newly created container behind after cleanup finishes.
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	err := d.createJob(ctx, spec.Image, jobArgs(name, volume, spec)[1:])
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if err != nil {
		return 1, err
	}
	if spec.Repository == "" {
		if err := d.prepareEmptyWorkspace(ctx, volume, spec.Image); err != nil {
			return 1, err
		}
	}
	if spec.NeedsSecretBootstrap() {
		if err := d.exec(ctx, "container", "start", name); err != nil {
			return 1, err
		}
		if err := d.materializeSecrets(ctx, name, spec); err != nil {
			return 1, err
		}
		if err := d.exec(ctx, "container", "wait", name); err != nil {
			return 1, err
		}
		cmd := exec.CommandContext(ctx, d.bin(), "logs", name)
		cmd.Stdout, cmd.Stderr, cmd.WaitDelay = output, output, 2*time.Second
		if err := cmd.Run(); err != nil {
			return 1, err
		}
		raw, err := d.output(ctx, "inspect", "--format", "{{.State.ExitCode}}", name)
		if err != nil {
			return 1, err
		}
		return strconv.Atoi(strings.TrimSpace(string(raw)))
	}
	cmd := exec.CommandContext(ctx, d.bin(), "start", "--attach", name)
	cmd.Stdout = output
	cmd.Stderr = output
	cmd.WaitDelay = 2 * time.Second
	err = cmd.Run()
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if err == nil {
		return 0, nil
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return exit.ExitCode(), nil
	}
	return 1, err
}

// Cleanup removes the job container and its volume.
func (d Docker) Cleanup(ctx context.Context, attemptID string) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	container := "aflow-job-" + attemptID
	if raw, err := d.output(ctx, "container", "inspect", "--format", "{{json .}}", container); err == nil {
		var resource struct {
			ID     string
			Config struct{ Labels map[string]string }
		}
		if json.Unmarshal(raw, &resource) == nil && len(resource.ID) == 64 && resource.Config.Labels["aflow.attempt"] == attemptID && resource.Config.Labels["aflow.cleanup"] == "1" {
			_ = d.exec(ctx, "container", "rm", "-f", resource.ID)
		}
	}
	volume := "aflow-" + attemptID
	if label, err := d.output(ctx, "volume", "inspect", "--format", `{{index .Labels "aflow.attempt"}}`, volume); err == nil && strings.TrimSpace(string(label)) == attemptID {
		_ = d.exec(ctx, "volume", "rm", volume)
	}
}

func (d Docker) ensureImage(ctx context.Context, image string) error {
	if err := d.exec(ctx, "image", "inspect", image); err == nil {
		return nil
	}
	return d.exec(ctx, "pull", image)
}

func (d Docker) createJob(ctx context.Context, image string, args []string) error {
	if err := d.ensureImage(ctx, image); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	creation, stop := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer stop()
	return d.exec(creation, append([]string{"create", "--pull", "never"}, args...)...)
}

func (d Docker) exec(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, d.bin(), args...)
	cmd.WaitDelay = 2 * time.Second
	return cmd.Run()
}

// Validate rejects images, repositories, and revisions the executor will not pass to Docker.
func Validate(spec Spec) error {
	if !imagePattern.MatchString(spec.Image) || spec.AttemptID == "" || strings.Contains(spec.AttemptID, "/") {
		return fmt.Errorf("invalid job spec")
	}
	for name, value := range spec.Env {
		if !namePattern.MatchString(name) || strings.ContainsRune(value, 0) {
			return fmt.Errorf("invalid environment")
		}
	}
	for name, value := range spec.SecretEnv {
		if !envKey(name) || strings.ContainsRune(value, 0) {
			return fmt.Errorf("invalid secret environment")
		}
	}
	for name := range spec.SecretFiles {
		if !namePattern.MatchString(name) || strings.HasPrefix(name, "AFLOW_") || (spec.Env[name] != "" && spec.Env[name] != ProjectSecretPath(name)) {
			return fmt.Errorf("invalid file secret")
		}
	}
	if spec.Repository == "" && spec.SHA == "" {
		return nil
	}
	if !shaPattern.MatchString(spec.SHA) {
		return fmt.Errorf("invalid revision")
	}
	if !strings.HasPrefix(spec.Repository, "https://") && !strings.HasPrefix(spec.Repository, "http://") {
		return fmt.Errorf("invalid repository")
	}
	if strings.ContainsAny(spec.Repository, " \t\r\n'\"`$") {
		return fmt.Errorf("invalid repository")
	}
	return nil
}

var namePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

func jobArgs(name, volume string, spec Spec) []string {
	return configuredJobArgs(name, volume, spec, []string{"--label", "aflow.attempt=" + spec.AttemptID, "--label", "aflow.cleanup=1"}, script(spec.Steps), Policy{})
}

// ProjectSecretPath is the container path visible to a job for one file secret.
func ProjectSecretPath(name string) string { return "/aflow-secrets/data/" + name }

func configuredJobArgs(name, volume string, spec Spec, labels []string, command string, policy Policy) []string {
	network, cpus, memory, pids := "none", "1", "256m", "128"
	if policy.Network == "bridge" {
		network = "bridge"
	}
	if spec.NetworkName != "" {
		network = spec.NetworkName
	}
	if policy.CPUs != "" {
		cpus = policy.CPUs
	}
	if policy.Memory != "" {
		memory = policy.Memory
	}
	if policy.Pids != "" {
		pids = policy.Pids
	}
	if spec.UseDocker && policy.BuildMemory != "" {
		memory = policy.BuildMemory
	}
	if spec.UseDocker && policy.BuildPids != "" {
		pids = policy.BuildPids
	}
	args := []string{
		"run", "--name", name, "--network", network, "--cpus", cpus, "--memory", memory, "--pids-limit", pids,
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges",
	}
	if spec.UseDocker && policy.Socket != "" {
		args = append(args, "-v", policy.Socket+":"+policy.Socket)
	}
	for _, address := range spec.DNS {
		args = append(args, "--dns", address)
	}
	if spec.Hold || spec.NeedsSecretBootstrap() {
		args = append(args, "--tmpfs", "/aflow-secrets:rw,noexec,nosuid,nodev,size=8m,mode=1777")
		if spec.NeedsSecretBootstrap() {
			command = `attempt=0
while [ ! -f /aflow-secrets/data/.ready ]; do
  attempt=$((attempt + 1))
  if [ "$attempt" -ge 60 ]; then echo "Flow: credential staging did not finish" >&2; exit 125; fi
  sleep 1
done
` + command
			if len(spec.SecretEnv) > 0 && !spec.Hold {
				command = strings.Replace(command, "done\n", "done\n. /aflow-secrets/data/.env || exit 125\nrm -f /aflow-secrets/data/.env || exit 125\n", 1)
			}
		}
	}
	if spec.CAPath != "" {
		args = append(args, "-v", spec.CAPath+":/etc/ssl/aflow-ca.pem:ro")
	}
	if spec.KnownHosts != "" {
		args = append(args, "-v", spec.KnownHosts+":/etc/ssh/ssh_known_hosts:ro")
	}
	args = append(args, labels...)
	names := make([]string, 0, len(spec.Env))
	for key := range spec.Env {
		if _, secret := spec.SecretEnv[key]; !secret {
			names = append(names, key)
		}
	}
	sort.Strings(names)
	for _, key := range names {
		args = append(args, "-e", key+"="+spec.Env[key])
	}
	args = append(args, "-v", volume+":/workspace", "-w", "/workspace", "--entrypoint", "sh", spec.Image, "-c", command)
	return args
}

// NeedsSecretBootstrap reports whether the main command waits for staged credentials.
func (spec Spec) NeedsSecretBootstrap() bool {
	return len(spec.SecretFiles) > 0 || !spec.Hold && len(spec.SecretEnv) > 0
}

func shellExports(env map[string]string) string {
	var script strings.Builder
	for _, name := range sortedKeys(env) {
		if envKey(name) && !strings.ContainsRune(env[name], 0) {
			fmt.Fprintf(&script, "export %s=%s\n", name, runctx.Quote(env[name]))
		}
	}
	return script.String()
}

func checkoutInput(spec Spec) io.Reader {
	return strings.NewReader(spec.CheckoutUser + "\n" + spec.CheckoutSecret + "\n")
}

func checkoutArgs(volume, repository, sha, uid, gid string) []string {
	script := `set -eu
IFS= read -r user
IFS= read -r secret
if ! command -v git >/dev/null 2>&1; then apk add --no-cache git >/dev/null; fi
export GIT_TERMINAL_PROMPT=0 GIT_LFS_SKIP_SMUDGE=1
if [ -n "$secret" ]; then
  auth=$(printf '%s:%s' "$user" "$secret" | base64 | tr -d '\n')
  GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=http.extraHeader GIT_CONFIG_VALUE_0="Authorization: Basic $auth" git -c http.followRedirects=false clone --no-checkout -- "$AFLOW_REPO" /workspace
else
  git -c http.followRedirects=false clone --no-checkout -- "$AFLOW_REPO" /workspace
fi
unset secret auth
git -C /workspace -c core.hooksPath=/dev/null checkout --detach "$AFLOW_SHA"
test "$(git -C /workspace rev-parse --verify HEAD)" = "$AFLOW_SHA"
find /workspace -exec chown -h "$AFLOW_UID:$AFLOW_GID" {} +
find /workspace ! -type l -exec chmod u+rwX,go+rX,go-w {} +`
	return []string{"run", "--rm", "-i", "--network", "bridge", "--memory", "512m",
		"-e", "AFLOW_REPO=" + repository, "-e", "AFLOW_SHA=" + sha,
		"-e", "AFLOW_UID=" + uid, "-e", "AFLOW_GID=" + gid,
		"-v", volume + ":/workspace", helperImage(), "sh", "-c", script}
}

func helperImage() string {
	image := strings.TrimSpace(os.Getenv("AFLOW_CHECKOUT_IMAGE"))
	if image == "" {
		return "alpine:3.22"
	}
	if !imagePattern.MatchString(image) {
		return "alpine:3.22"
	}
	return image
}

func script(steps []Step) string {
	var builder strings.Builder
	builder.WriteString("set -eu\n")
	for _, step := range steps {
		builder.WriteString(step.Run)
		builder.WriteByte('\n')
	}
	return builder.String()
}
