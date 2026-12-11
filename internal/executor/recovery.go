package executor

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Ownership identifies resources from a particular assignment before any operation on them.
type Ownership struct {
	Instance, Runner, Attempt, Lease uuid.UUID
}

func (o Ownership) labels(kind string) map[string]string {
	return map[string]string{
		"aflow.instance": o.Instance.String(),
		"aflow.runner":   o.Runner.String(), "aflow.attempt": o.Attempt.String(),
		"aflow.assignment": o.Lease.String(), "aflow.resource": kind,
	}
}

func (o Ownership) flags(kind string) []string {
	labels := o.labels(kind)
	var flags []string
	for _, key := range []string{"aflow.instance", "aflow.runner", "aflow.attempt", "aflow.assignment", "aflow.resource"} {
		flags = append(flags, "--label", key+"="+labels[key])
	}
	return flags
}

func (o Ownership) job() string      { return "aflow-job-" + o.Attempt.String() }
func (o Ownership) checkout() string { return "aflow-checkout-" + o.Attempt.String() }
func (o Ownership) volume() string   { return "aflow-" + o.Attempt.String() }

func (o Ownership) owns(got map[string]string, kind string) bool {
	for key, value := range o.labels(kind) {
		if got[key] != value {
			return false
		}
	}
	return true
}

// Container reports the Docker-observed state of one owned execution resource.
type Container struct {
	ID       string
	Status   string
	Running  bool
	ExitCode int
}

var ErrResourceOwnership = errors.New("Docker resource has a different owner")

// Launch creates a fresh workspace and starts a detached job. Callers must record launch intent first.
func (d Docker) Launch(ctx context.Context, owner Ownership, spec Spec) (possiblyStarted bool, err error) {
	if owner.Instance == uuid.Nil || owner.Runner == uuid.Nil || owner.Attempt == uuid.Nil || owner.Lease == uuid.Nil || owner.Attempt.String() != spec.AttemptID {
		return false, ErrResourceOwnership
	}
	if err := Validate(spec); err != nil {
		return false, err
	}
	for _, kind := range []string{"job", "checkout"} {
		container, err := d.inspect(ctx, owner, kind)
		if err != nil {
			return false, err
		}
		if container != nil {
			return false, errors.New("Docker execution resource already exists")
		}
	}
	volume, err := d.volumeExists(ctx, owner)
	if err != nil {
		return false, err
	}
	if volume {
		return false, errors.New("Docker workspace already exists")
	}
	volumeArgs := append([]string{"volume", "create"}, owner.flags("workspace")...)
	if err := d.exec(ctx, append(volumeArgs, owner.volume())...); err != nil {
		return false, err
	}
	if spec.Repository != "" {
		if err := d.ensureImage(ctx, spec.Image); err != nil {
			return false, err
		}
		uid, gid, err := d.workspaceOwner(ctx, spec.Image)
		if err != nil {
			return false, err
		}
		checkout := append([]string{"run", "--name", owner.checkout()}, owner.flags("checkout")...)
		checkout = append(checkout, checkoutArgs(owner.volume(), spec.Repository, spec.SHA, uid, gid)[1:]...)
		if err := d.execStdin(ctx, checkoutInput(spec), checkout...); err != nil {
			return false, err
		}
	}
	if err := d.PrepareServices(ctx, owner, &spec); err != nil {
		return false, err
	}
	for _, file := range spec.Files {
		if file.From != "" {
			source, err := os.Open(file.From)
			if err != nil {
				return false, err
			}
			write := d.WriteFileFrom
			if file.Private {
				write = d.WritePrivateFileFrom
			}
			err = write(ctx, owner, file.Path, source, file.Size)
			source.Close()
			if err != nil {
				return false, err
			}
			continue
		}
		if err := d.WriteFile(ctx, owner, file.Path, file.Body); err != nil {
			return false, err
		}
	}
	args := []string{"--log-driver", "local", "--log-opt", "max-size=16m", "--log-opt", "max-file=2"}
	command := "exec 2>&1\n" + script(spec.Steps)
	if spec.Hold {
		command = "exec 2>&1\nwhile [ ! -f /tmp/aflow-stop ]; do sleep 1; done\n"
	}
	job := configuredJobArgs(owner.job(), owner.volume(), spec, owner.flags("job"), command, d.Policy)
	args = append(args, job[1:]...)
	if err := d.createJob(ctx, spec.Image, args); err != nil {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if spec.Repository == "" {
		if err := d.prepareEmptyWorkspace(ctx, owner.volume(), spec.Image); err != nil {
			return false, err
		}
	}
	if err := d.exec(ctx, "container", "start", owner.job()); err != nil {
		return true, err
	}
	if spec.NeedsSecretBootstrap() {
		if err := d.materializeSecrets(ctx, owner.job(), spec); err != nil {
			return true, err
		}
	}
	return true, nil
}

func (d Docker) materializeSecrets(ctx context.Context, container string, spec Spec) error {
	// Docker exec inherits the job image user. The mount starts empty and has
	// no connection to the checkout or Docker build context.
	const prepare = "umask 077; mkdir /aflow-secrets/data"
	if err := d.exec(ctx, "exec", container, "sh", "-ec", prepare); err != nil {
		return errors.New("could not initialize the secret directory")
	}
	const write = `umask 077; set -C; cat > "$1"`
	for name, value := range spec.SecretFiles {
		if err := d.execStdin(ctx, strings.NewReader(value), "exec", "-i", container, "sh", "-ec", write, "aflow-secret", ProjectSecretPath(name)); err != nil {
			return errors.New("could not materialize a file secret")
		}
	}
	if len(spec.SecretEnv) > 0 && !spec.Hold {
		if err := d.execStdin(ctx, strings.NewReader(shellExports(spec.SecretEnv)), "exec", "-i", container, "sh", "-ec", write, "aflow-secret", "/aflow-secrets/data/.env"); err != nil {
			return errors.New("could not stage the secret environment")
		}
	}
	return d.exec(ctx, "exec", container, "sh", "-ec", "umask 077; : > /aflow-secrets/data/.ready")
}

// SecretBootstrapReady verifies that credentials have been staged.
func (d Docker) SecretBootstrapReady(ctx context.Context, owner Ownership) bool {
	return d.exec(ctx, "exec", owner.job(), "sh", "-c", "test -f /aflow-secrets/data/.ready") == nil
}

func (d Docker) Inspect(ctx context.Context, owner Ownership) (*Container, error) {
	return d.inspect(ctx, owner, "job")
}

func (d Docker) inspect(ctx context.Context, owner Ownership, kind string) (*Container, error) {
	name := owner.job()
	if kind == "checkout" {
		name = owner.checkout()
	}
	ids, err := d.output(ctx, "container", "ls", "--all", "--no-trunc", "--filter", "name=^/"+regexp.QuoteMeta(name)+"$", "--format", "{{.ID}}")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(ids)) == "" {
		return nil, nil
	}
	id := strings.TrimSpace(string(ids))
	raw, err := d.output(ctx, "container", "inspect", "--format", "{{json .}}", id)
	if err != nil {
		return nil, err
	}
	var info struct {
		ID     string
		Name   string
		Config struct{ Labels map[string]string }
		State  Container
	}
	if err := json.Unmarshal(raw, &info); err != nil {
		return nil, err
	}
	if info.ID != id || info.Name != "/"+name || !owner.owns(info.Config.Labels, kind) {
		return nil, ErrResourceOwnership
	}
	info.State.ID = id
	return &info.State, nil
}

func (d Docker) volumeExists(ctx context.Context, owner Ownership) (bool, error) {
	raw, err := d.output(ctx, "volume", "ls", "--filter", "name=^"+regexp.QuoteMeta(owner.volume())+"$", "--format", "{{.Name}}")
	if err != nil || strings.TrimSpace(string(raw)) == "" {
		return false, err
	}
	if strings.TrimSpace(string(raw)) != owner.volume() {
		return false, ErrResourceOwnership
	}
	raw, err = d.output(ctx, "volume", "inspect", "--format", "{{json .Labels}}", owner.volume())
	if err != nil {
		return false, err
	}
	var labels map[string]string
	if json.Unmarshal(raw, &labels) != nil || !owner.owns(labels, "workspace") {
		return false, ErrResourceOwnership
	}
	return true, nil
}

// Stream follows Docker's retained stdout from its beginning. Docker CLI diagnostics stay separate.
func (d Docker) Stream(ctx context.Context, container Container, output io.Writer) error {
	cmd := exec.CommandContext(ctx, d.bin(), "logs", "--follow", container.ID)
	cmd.Stdout, cmd.Stderr, cmd.WaitDelay = output, io.Discard, 2*time.Second
	return cmd.Run()
}

// Stop terminates owned resources only. A successful response proves an existing job is no longer running.
func (d Docker) Stop(ctx context.Context, owner Ownership) (*Container, error) {
	for _, kind := range []string{"checkout", "job"} {
		container, err := d.inspect(ctx, owner, kind)
		if err != nil {
			return nil, err
		}
		if container == nil || !container.Running {
			continue
		}
		if err := d.exec(ctx, "stop", "--time", "10", container.ID); err != nil {
			return nil, err
		}
	}
	raw, err := d.output(ctx, "container", "ls", "--filter", "label=aflow.attempt="+owner.Attempt.String(), "--filter", "label=aflow.resource=service", "--format", "{{.Names}}")
	if err != nil {
		return nil, err
	}
	for _, name := range strings.Fields(string(raw)) {
		if err := d.ownedService(ctx, owner, name); err != nil {
			return nil, err
		}
		if err := d.exec(ctx, "stop", "--time", "10", name); err != nil {
			return nil, err
		}
	}
	return d.Inspect(ctx, owner)
}

// CleanupOwned removes terminal resources from this assignment and leaves any live or unrelated resource alone.
func (d Docker) CleanupOwned(ctx context.Context, owner Ownership) error {
	for _, kind := range []string{"job", "checkout"} {
		container, err := d.inspect(ctx, owner, kind)
		if err != nil {
			return err
		}
		if container == nil {
			continue
		}
		if container.Running {
			return errors.New("owned container is still running")
		}
		if err := d.exec(ctx, "container", "rm", container.ID); err != nil {
			return err
		}
	}
	if err := d.CleanupServices(ctx, owner); err != nil {
		return err
	}
	volume, err := d.volumeExists(ctx, owner)
	if err != nil || !volume {
		return err
	}
	return d.exec(ctx, "volume", "rm", owner.volume())
}

func (d Docker) output(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, d.bin(), args...)
	cmd.WaitDelay = 2 * time.Second
	return cmd.Output()
}
