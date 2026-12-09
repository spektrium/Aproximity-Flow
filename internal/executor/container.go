package executor

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
	"time"

	"aproximity.dev/flow/internal/runctx"
	"github.com/google/uuid"
)

// JobContainer is the local execution context of one running job container.
// It is not the runner host. Commands are docker exec against the owned container.
type JobContainer struct {
	Docker Docker
	Owner  Ownership
}

func (c *JobContainer) Kind() string { return "local" }

func (c *JobContainer) Execute(ctx context.Context, req runctx.Exec) (runctx.Result, error) {
	if req.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, req.Timeout)
		defer cancel()
	}
	args := []string{"exec", "-i"}
	dir := "/workspace"
	if req.Dir != "" {
		if err := WorkspacePath(req.Dir); err != nil {
			return runctx.Result{}, err
		}
		dir = "/workspace/" + req.Dir
	}
	args = append(args, "-w", dir)
	args = append(args, c.Owner.job())
	if env := shellExports(req.Env); env != "" {
		path := "/aflow-secrets/exec-" + uuid.NewString()
		const write = `umask 077; set -C; cat > "$1"`
		if err := c.Docker.execStdin(ctx, strings.NewReader(env), "exec", "-i", c.Owner.job(), "sh", "-ec", write, "aflow-env", path); err != nil {
			return runctx.Result{}, errors.New("could not stage step environment")
		}
		defer func() {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			_ = c.Docker.exec(cleanup, "exec", c.Owner.job(), "rm", "-f", path)
		}()
		const load = `env_file=$1; shift; . "$env_file"; rm -f "$env_file"; exec "$@"`
		args = append(args, "sh", "-ec", load, "aflow-env", path)
	}
	if req.Shell != "" {
		if req.Shell != "sh" && req.Shell != "bash" {
			return runctx.Result{}, errors.New("shell must be sh or bash")
		}
		args = append(args, req.Shell, "-c", req.Script)
	} else {
		if len(req.Argv) == 0 {
			return runctx.Result{}, errors.New("missing command")
		}
		args = append(args, req.Argv...)
	}
	cmd := exec.CommandContext(ctx, c.Docker.bin(), args...)
	cmd.Stdin = req.Stdin
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr runctx.OutputBuffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	result := runctx.Result{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}
	if err == nil {
		return result, nil
	}
	if ctx.Err() != nil {
		result.Unknown = true
		return result, ctx.Err()
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		result.ExitCode = exit.ExitCode()
		return result, nil
	}
	result.Unknown = true
	return result, err
}

func (c *JobContainer) WriteFile(ctx context.Context, path string, body []byte, mode uint32) error {
	if relative, ok := strings.CutPrefix(path, "/tmp/aflow-secrets/"); ok {
		if err := WorkspacePath(relative); err != nil {
			return err
		}
		return c.writeSecret(ctx, path, body, mode)
	}
	return c.Docker.WriteFile(ctx, c.Owner, path, body)
}

func (c *JobContainer) ReadFile(ctx context.Context, path string, limit int64) ([]byte, error) {
	if strings.HasPrefix(path, "/tmp/aflow-secrets/") {
		return nil, errors.New("secret files are not readable back into the plan")
	}
	if limit <= 0 || limit > maxWorkspaceFile {
		limit = maxWorkspaceFile
	}
	var body bytes.Buffer
	if err := c.Docker.CopyFile(ctx, c.Owner, path, &body, limit); err != nil {
		return nil, err
	}
	return body.Bytes(), nil
}

func (c *JobContainer) Remove(ctx context.Context, path string) error {
	if err := WorkspacePath(path); err != nil {
		return err
	}
	return c.Docker.exec(ctx, "exec", c.Owner.job(), "rm", "-f", "/workspace/"+path)
}

func (c *JobContainer) SecretPath(name string) (string, error) {
	if name == "" || strings.Contains(name, "/") || strings.Contains(name, "..") {
		return "", errors.New("invalid secret path")
	}
	return "/tmp/aflow-secrets/" + name, nil
}

func (c *JobContainer) Has(ctx context.Context, executable string) bool {
	if strings.ContainsAny(executable, " \t\r\n/") {
		return false
	}
	err := c.Docker.exec(ctx, "exec", c.Owner.job(), "sh", "-c", "command -v "+runctx.Quote(executable))
	return err == nil
}

func (c *JobContainer) Cleanup(ctx context.Context) error {
	return c.Docker.exec(ctx, "exec", c.Owner.job(), "rm", "-rf", "/tmp/aflow-secrets")
}

func (c *JobContainer) writeSecret(ctx context.Context, path string, body []byte, mode uint32) error {
	if mode == 0 {
		mode = 0o600
	}
	script := `set -eu
umask 077
root=/tmp/aflow-secrets
test ! -L "$root"
mkdir -p "$root"
dir="$(dirname "$AFLOW_SECRET_PATH")"
mkdir -p "$dir"
actual="$(cd "$dir" && pwd -P)"
case "$actual/" in "$root/"*) ;; *) exit 1 ;; esac
test ! -L "$AFLOW_SECRET_PATH"
cat > "$AFLOW_SECRET_PATH"
chmod "$AFLOW_SECRET_MODE" "$AFLOW_SECRET_PATH"`
	return c.Docker.execStdin(ctx, bytes.NewReader(body), "exec", "-i",
		"-e", "AFLOW_SECRET_PATH="+path,
		"-e", "AFLOW_SECRET_MODE="+modeString(mode),
		c.Owner.job(), "sh", "-c", script)
}

func (d Docker) execStdin(ctx context.Context, stdin io.Reader, args ...string) error {
	cmd := exec.CommandContext(ctx, d.bin(), args...)
	cmd.Stdin = stdin
	cmd.WaitDelay = 2 * time.Second
	return cmd.Run()
}

// ReleaseHold asks a held job container to exit. It does not remove the container.
func (d Docker) ReleaseHold(ctx context.Context, owner Ownership) error {
	return d.exec(ctx, "exec", owner.job(), "sh", "-c", "touch /tmp/aflow-stop")
}

func envKey(key string) bool {
	return namePattern.MatchString(key)
}

func modeString(mode uint32) string {
	return string([]byte{
		'0',
		byte('0' + (mode>>6)&7),
		byte('0' + (mode>>3)&7),
		byte('0' + mode&7),
	})
}
