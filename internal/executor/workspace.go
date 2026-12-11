package executor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const maxWorkspaceFile = 8 << 20

// A fresh named volume starts root-owned. Give it to the job image user as 0755.
// World-writable directories make Ansible ignore ansible.cfg. The volume name is
// unique to the attempt and is removed with that attempt.
//
// chmod runs before chown: once the directory belongs to the job user, the helper
// would need CAP_FOWNER to change its mode. chown itself needs CAP_CHOWN; a helper
// with every capability dropped cannot change ownership even when it is uid 0.
func (d Docker) prepareEmptyWorkspace(ctx context.Context, volume, image string) error {
	uid, gid, err := d.workspaceOwner(ctx, image)
	if err != nil {
		return err
	}
	return d.exec(ctx, prepareWorkspaceCommand(volume, uid, gid)...)
}

func prepareWorkspaceCommand(volume, uid, gid string) []string {
	const script = `set -eu
chmod 0755 /workspace
chown -Rh "$AFLOW_UID:$AFLOW_GID" /workspace`
	return []string{"run", "--rm", "--network", "none", "--memory", "64m", "--pids-limit", "32",
		"--cap-drop", "ALL", "--cap-add", "CHOWN", "--security-opt", "no-new-privileges",
		"-e", "AFLOW_UID=" + uid, "-e", "AFLOW_GID=" + gid,
		"-v", volume + ":/workspace", helperImage(), "sh", "-c", script}
}

var numericImageUser = regexp.MustCompile(`^(0|[1-9][0-9]{0,9})(?::(0|[1-9][0-9]{0,9}))?$`)
var numericID = regexp.MustCompile(`^(0|[1-9][0-9]{0,9})$`)
var idIdentity = regexp.MustCompile(`uid=([0-9]+)(?:\([^)]*\))?[ \t]+gid=([0-9]+)`)

// parseImageUser reads Docker Config.User. A named account is resolved by the image.
func parseImageUser(user string) (uid, gid string, named bool) {
	user = strings.TrimSpace(user)
	switch user {
	case "", "root", "0", "0:0", "root:root":
		return "0", "0", false
	}
	match := numericImageUser.FindStringSubmatch(user)
	if match == nil {
		return "", "", true
	}
	gid = match[2]
	if gid == "" {
		gid = "0"
	}
	return match[1], gid, false
}

func parseIDOutput(text string) (string, string, error) {
	match := idIdentity.FindStringSubmatch(text)
	if match == nil {
		return "", "", errors.New("could not read the image user")
	}
	return match[1], match[2], nil
}

// workspaceOwner is the numeric user that will run the job. Named users need id in the image.
func (d Docker) workspaceOwner(ctx context.Context, image string) (string, string, error) {
	raw, err := d.output(ctx, "image", "inspect", "--format", "{{.Config.User}}", image)
	if err != nil {
		return "", "", err
	}
	uid, gid, named := parseImageUser(string(raw))
	if !named {
		return uid, gid, nil
	}
	out, err := d.output(ctx, "run", "--rm", "--network", "none", "--memory", "32m", "--pids-limit", "16",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--entrypoint", "id", image)
	if err != nil {
		return "", "", fmt.Errorf("could not resolve image user %q; use a numeric USER or an image that provides id", strings.TrimSpace(string(raw)))
	}
	uid, gid, err = parseIDOutput(string(out))
	if err != nil {
		return "", "", fmt.Errorf("could not resolve image user %q", strings.TrimSpace(string(raw)))
	}
	return uid, gid, nil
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
	script := privateWorkspace + `
test ! -L "$leaf"
if [ -e "$leaf" ] && [ ! -f "$leaf" ]; then exit 1; fi
cat > "./$leaf"
chmod a+r "./$leaf"`
	args, err := d.fileHelperArgs(ctx, owner.volume(), true, path, "yes", false)
	if err != nil {
		return err
	}
	_, err = d.runIO(ctx, bytes.NewReader(body), append(args, script)...)
	return err
}

// ReadFile reads one regular file from the owned workspace.
func (d Docker) ReadFile(ctx context.Context, owner Ownership, path string) ([]byte, error) {
	if err := WorkspacePath(path); err != nil {
		return nil, err
	}
	script := privateWorkspace + `
test -f "$leaf"
test ! -L "$leaf"
exec 3<"./$leaf"
test "$(readlink /proc/self/fd/3)" = "/workspace/$AFLOW_PATH"
cat <&3`
	args, err := d.fileHelperArgs(ctx, owner.volume(), false, path, "no", false)
	if err != nil {
		return nil, err
	}
	body, err := d.runIO(ctx, nil, append(args, script)...)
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
	script := privateWorkspace + `
test -f "$leaf"
test ! -L "$leaf"
exec 3<"./$leaf"
test "$(readlink /proc/self/fd/3)" = "/workspace/$AFLOW_PATH"
cat <&3`
	args, err := d.fileHelperArgs(ctx, owner.volume(), false, path, "no", false)
	if err != nil {
		return err
	}
	return d.runTo(ctx, nil, dst, limit, append(args, script)...)
}

// WriteFileFrom streams bytes into the owned workspace.
func (d Docker) WriteFileFrom(ctx context.Context, owner Ownership, path string, src io.Reader, limit int64) error {
	if err := WorkspacePath(path); err != nil || limit < 1 {
		return errors.New("invalid workspace file")
	}
	script := privateWorkspace + `
test ! -L "$leaf"
if [ -e "$leaf" ] && [ ! -f "$leaf" ]; then exit 1; fi
cat > "./$leaf"
chmod a+r "./$leaf"`
	args, err := d.fileHelperArgs(ctx, owner.volume(), true, path, "yes", false)
	if err != nil {
		return err
	}
	return d.runTo(ctx, &io.LimitedReader{R: src, N: limit}, nil, 0, append(args, script)...)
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
	args, err := d.fileHelperArgs(ctx, owner.volume(), false, path, "no", true)
	if err != nil {
		return err
	}
	return d.runTo(ctx, nil, dst, limit, append(args, script)...)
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
	args, err := d.fileHelperArgs(ctx, owner.volume(), true, path, "yes", false)
	if err != nil {
		return err
	}
	return d.runTo(ctx, &io.LimitedReader{R: src, N: limit}, nil, 0, append(args, script)...)
}

// workspaceUser is the numeric owner already recorded on the volume. File helpers
// run as that user with every capability dropped, so a 0755 workspace stays writable
// for the job user without CAP_DAC_OVERRIDE.
func (d Docker) workspaceUser(ctx context.Context, volume string) (string, error) {
	out, err := d.output(ctx, "run", "--rm", "--network", "none", "--memory", "32m", "--pids-limit", "16",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"-v", volume+":/workspace:ro", helperImage(), "stat", "-c", "%u:%g", "/workspace")
	if err != nil {
		return "", err
	}
	uid, gid, err := parseVolumeOwner(string(out))
	if err != nil {
		return "", err
	}
	return uid + ":" + gid, nil
}

func parseVolumeOwner(text string) (string, string, error) {
	parts := strings.Split(strings.TrimSpace(text), ":")
	if len(parts) != 2 || !numericID.MatchString(parts[0]) || !numericID.MatchString(parts[1]) {
		return "", "", errors.New("could not read workspace owner")
	}
	return parts[0], parts[1], nil
}

func fileHelperPrefix(user string, stdin bool) []string {
	args := []string{"run", "--rm"}
	if stdin {
		args = append(args, "-i")
	}
	args = append(args, "--network", "none", "--memory", "64m", "--pids-limit", "32",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--user", user)
	return args
}

func (d Docker) fileHelperArgs(ctx context.Context, volume string, stdin bool, path, write string, readonly bool) ([]string, error) {
	user, err := d.workspaceUser(ctx, volume)
	if err != nil {
		return nil, err
	}
	mount := volume + ":/workspace"
	if readonly {
		mount += ":ro"
	}
	args := fileHelperPrefix(user, stdin)
	return append(args, "-e", "AFLOW_PATH="+path, "-e", "AFLOW_WRITE="+write, "-v", mount, helperImage(), "sh", "-c"), nil
}
