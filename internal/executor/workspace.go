package executor

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
	"time"
	"unicode/utf8"
)

const maxWorkspaceFile = 8 << 20

// A repository checkout already prepares permissions. A fresh named volume starts
// root-owned even for a non-root job image. Run after Docker copies the image's
// workspace into the new volume and set access on this attempt's root only.
func (d Docker) prepareEmptyWorkspace(ctx context.Context, volume string) error {
	return d.exec(ctx, "run", "--rm", "--network", "none", "--memory", "64m", "--pids-limit", "32",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"-v", volume+":/workspace", helperImage(), "chmod", "a+rwx", "/workspace")
}

// WorkspacePath reports whether a relative workspace path is safe to pass to Docker.
func WorkspacePath(path string) error {
	if path == "" || len(path) > 256 || !utf8.ValidString(path) || strings.Contains(path, "\\") || strings.Contains(path, "\x00") || strings.Contains(path, ":") || strings.HasPrefix(path, "/") {
		return errors.New("invalid workspace path")
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." || part == ".." {
			return errors.New("invalid workspace path")
		}
	}
	return nil
}

// WriteFile copies bytes into the owned workspace. The path is passed as an environment value.
func (d Docker) WriteFile(ctx context.Context, owner Ownership, path string, body []byte) error {
	if err := WorkspacePath(path); err != nil || len(body) == 0 || len(body) > maxWorkspaceFile {
		return errors.New("invalid workspace file")
	}
	script := `set -eu
dest="/workspace/$AFLOW_PATH"
mkdir -p "$(dirname "$dest")"
cat > "$dest"
chmod a+r "$dest"`
	_, err := d.runIO(ctx, bytes.NewReader(body), "run", "--rm", "-i", "--network", "none", "--memory", "64m", "--pids-limit", "32",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"-e", "AFLOW_PATH="+path, "-v", owner.volume()+":/workspace", helperImage(), "sh", "-c", script)
	return err
}

// ReadFile reads one regular file from the owned workspace.
func (d Docker) ReadFile(ctx context.Context, owner Ownership, path string) ([]byte, error) {
	if err := WorkspacePath(path); err != nil {
		return nil, err
	}
	script := `set -eu
dest="/workspace/$AFLOW_PATH"
test -f "$dest"
test ! -L "$dest"
cat "$dest"`
	body, err := d.runIO(ctx, nil, "run", "--rm", "--network", "none", "--memory", "64m", "--pids-limit", "32",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"-e", "AFLOW_PATH="+path, "-v", owner.volume()+":/workspace", helperImage(), "sh", "-c", script)
	if err != nil {
		return nil, err
	}
	if len(body) == 0 || len(body) > maxWorkspaceFile {
		return nil, errors.New("workspace file is empty or too large")
	}
	return body, nil
}

// CopyFile streams one regular file out of the workspace. Symlinks are refused.
func (d Docker) CopyFile(ctx context.Context, owner Ownership, path string, dst io.Writer, limit int64) error {
	if err := WorkspacePath(path); err != nil || limit < 1 {
		return errors.New("invalid workspace file")
	}
	script := `set -eu
dest="/workspace/$AFLOW_PATH"
test -f "$dest"
test ! -L "$dest"
cat "$dest"`
	return d.runTo(ctx, nil, dst, limit, "run", "--rm", "--network", "none", "--memory", "64m", "--pids-limit", "32",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"-e", "AFLOW_PATH="+path, "-v", owner.volume()+":/workspace", helperImage(), "sh", "-c", script)
}

// WriteFileFrom streams bytes into the owned workspace.
func (d Docker) WriteFileFrom(ctx context.Context, owner Ownership, path string, src io.Reader, limit int64) error {
	if err := WorkspacePath(path); err != nil || limit < 1 {
		return errors.New("invalid workspace file")
	}
	script := `set -eu
dest="/workspace/$AFLOW_PATH"
mkdir -p "$(dirname "$dest")"
cat > "$dest"
chmod a+r "$dest"`
	return d.runTo(ctx, &io.LimitedReader{R: src, N: limit}, nil, 0, "run", "--rm", "-i", "--network", "none", "--memory", "64m", "--pids-limit", "32",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"-e", "AFLOW_PATH="+path, "-v", owner.volume()+":/workspace", helperImage(), "sh", "-c", script)
}

func (d Docker) runIO(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, d.bin(), args...)
	cmd.Stdin = stdin
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.Output()
	if len(out) > maxWorkspaceFile+1 {
		return nil, errors.New("workspace file is too large")
	}
	return out, err
}

func (d Docker) runTo(ctx context.Context, stdin io.Reader, stdout io.Writer, limit int64, args ...string) error {
	cmd := exec.CommandContext(ctx, d.bin(), args...)
	cmd.Stdin = stdin
	cmd.WaitDelay = 2 * time.Second
	var sink limitedWriter
	if stdout != nil {
		sink = limitedWriter{w: stdout, left: limit}
		cmd.Stdout = &sink
	}
	err := cmd.Run()
	if sink.tooBig {
		return errors.New("workspace file is too large")
	}
	return err
}

type limitedWriter struct {
	w      io.Writer
	left   int64
	tooBig bool
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.left <= 0 {
		l.tooBig = true
		return 0, errors.New("workspace file is too large")
	}
	if int64(len(p)) > l.left {
		n, err := l.w.Write(p[:l.left])
		l.left -= int64(n)
		l.tooBig = true
		if err != nil {
			return n, err
		}
		return n, errors.New("workspace file is too large")
	}
	n, err := l.w.Write(p)
	l.left -= int64(n)
	return n, err
}

// Private file paths are resolved component by component inside the owned volume.
// Checkout and file staging complete before the consumer container starts.
const privateWorkspace = `set -eu
cd /workspace
leaf="$AFLOW_PATH"
while [ "${leaf#*/}" != "$leaf" ]; do
	part="${leaf%%/*}"
	test ! -L "$part"
	if [ "$AFLOW_WRITE" = yes ] && [ ! -e "$part" ]; then mkdir -- "$part"; fi
	test -d "$part"
	cd -- "$part"
	leaf="${leaf#*/}"
done
test ! -L "$leaf"
`

func (d Docker) CopyPrivateFile(ctx context.Context, owner Ownership, path string, dst io.Writer, limit int64) error {
	if err := WorkspacePath(path); err != nil || limit < 1 {
		return errors.New("invalid private workspace file")
	}
	script := privateWorkspace + `
test -f "$leaf"
exec 3<"./$leaf"
test "$(readlink /proc/self/fd/3)" = "/workspace/$AFLOW_PATH"
test "$(stat -Lc %h /proc/self/fd/3)" = 1
cat <&3`
	return d.runTo(ctx, nil, dst, limit, "run", "--rm", "--network", "none", "--memory", "64m", "--pids-limit", "32",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges", "-e", "AFLOW_PATH="+path, "-e", "AFLOW_WRITE=no",
		"-v", owner.volume()+":/workspace:ro", helperImage(), "sh", "-c", script)
}

func (d Docker) WritePrivateFileFrom(ctx context.Context, owner Ownership, path string, src io.Reader, limit int64) error {
	if err := WorkspacePath(path); err != nil || limit < 1 {
		return errors.New("invalid private workspace file")
	}
	script := privateWorkspace + `
test ! -e "$leaf"
umask 022
set -C
cat > "./$leaf"`
	return d.runTo(ctx, &io.LimitedReader{R: src, N: limit}, nil, 0, "run", "--rm", "-i", "--network", "none", "--memory", "64m", "--pids-limit", "32",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges", "-e", "AFLOW_PATH="+path, "-e", "AFLOW_WRITE=yes",
		"-v", owner.volume()+":/workspace", helperImage(), "sh", "-c", script)
}
