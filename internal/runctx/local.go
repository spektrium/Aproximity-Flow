package runctx

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Local runs processes on this machine inside Root.
// Secret is a directory outside Root used for credentials. It is removed by Cleanup.
// This is the job workspace for tests and for a runner that is already inside the job.
// The production job container uses the Docker context, which has the same methods.
type Local struct {
	Root   string
	Secret string
	Env    map[string]string
}

func (l *Local) Kind() string { return "local" }

func (l *Local) Execute(ctx context.Context, req Exec) (Result, error) {
	if req.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, req.Timeout)
		defer cancel()
	}
	var cmd *exec.Cmd
	if req.Shell != "" {
		if strings.ContainsAny(req.Shell, " \t\r\n/") && req.Shell != "sh" && req.Shell != "bash" {
			return Result{}, errors.New("shell must be sh or bash")
		}
		cmd = exec.CommandContext(ctx, req.Shell, "-c", req.Script)
	} else {
		if len(req.Argv) == 0 {
			return Result{}, errors.New("missing command")
		}
		cmd = exec.CommandContext(ctx, req.Argv[0], req.Argv[1:]...)
	}
	cmd.Dir = l.Root
	if req.Dir != "" {
		dir, err := l.safe(req.Dir, true)
		if err != nil {
			return Result{}, err
		}
		cmd.Dir = dir
	}
	cmd.Env = l.merged(req.Env)
	cmd.Stdin = req.Stdin
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	result := Result{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}
	if err == nil {
		return result, nil
	}
	if ctx.Err() != nil {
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

func (l *Local) WriteFile(ctx context.Context, path string, body []byte, mode uint32) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dest, err := l.writable(path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return err
	}
	perm := os.FileMode(mode)
	if perm == 0 {
		perm = 0o644
	}
	return os.WriteFile(dest, body, perm)
}

func (l *Local) ReadFile(ctx context.Context, path string, limit int64) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if limit < 1 {
		limit = 1
	}
	dest, err := l.writable(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(dest)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("symlink is not readable")
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	if info.Size() > limit {
		return nil, errors.New("file is larger than the limit")
	}
	file, err := os.Open(dest)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	body, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, errors.New("file is larger than the limit")
	}
	return body, nil
}

func (l *Local) Remove(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dest, err := l.place(path)
	if err != nil {
		return err
	}
	info, err := os.Lstat(dest)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return os.Remove(dest)
	}
	if info.IsDir() {
		resolved, err := filepath.EvalSymlinks(dest)
		if err != nil {
			return err
		}
		root, err := filepath.EvalSymlinks(l.Root)
		if err != nil {
			return err
		}
		if resolved != root && !strings.HasPrefix(resolved, root+string(os.PathSeparator)) {
			return errors.New("path escapes the workspace")
		}
		return os.RemoveAll(resolved)
	}
	return os.Remove(dest)
}

func (l *Local) SecretPath(name string) (string, error) {
	if !safeName(name) || l.Secret == "" {
		return "", errors.New("invalid secret path")
	}
	return filepath.Join(l.Secret, name), nil
}

func (l *Local) Has(ctx context.Context, executable string) bool {
	if err := ctx.Err(); err != nil || strings.ContainsAny(executable, " \t\r\n/") {
		return false
	}
	_, err := exec.LookPath(executable)
	return err == nil
}

func (l *Local) Cleanup(ctx context.Context) error {
	if l.Secret == "" {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.RemoveAll(l.Secret)
}

func (l *Local) merged(extra map[string]string) []string {
	values := map[string]string{}
	for _, item := range os.Environ() {
		key, value, ok := strings.Cut(item, "=")
		if ok && !strings.HasPrefix(key, "AFLOW_") {
			values[key] = value
		}
	}
	for key, value := range l.Env {
		values[key] = value
	}
	for key, value := range extra {
		values[key] = value
	}
	out := make([]string, 0, len(values))
	for key, value := range values {
		out = append(out, key+"="+value)
	}
	return out
}

func (l *Local) writable(path string) (string, error) {
	if l.Secret != "" {
		secret, err := filepath.Abs(l.Secret)
		if err != nil {
			return "", err
		}
		full, err := filepath.Abs(path)
		if err == nil && (full == secret || strings.HasPrefix(full, secret+string(os.PathSeparator))) && !strings.Contains(path, "..") {
			return full, nil
		}
	}
	return l.place(path)
}

func (l *Local) place(path string) (string, error) {
	if strings.HasPrefix(path, "secret:") {
		if l.Secret == "" {
			return "", errors.New("secret directory is not available")
		}
		name := strings.TrimPrefix(path, "secret:")
		if !safeName(name) {
			return "", errors.New("invalid secret path")
		}
		return filepath.Join(l.Secret, name), nil
	}
	return l.safe(path, false)
}

func (l *Local) safe(path string, allowRoot bool) (string, error) {
	if l.Root == "" || path == "" || strings.Contains(path, "\\") || strings.Contains(path, "\x00") {
		return "", errors.New("invalid path")
	}
	if filepath.IsAbs(path) {
		return "", errors.New("absolute path is outside the workspace")
	}
	clean := filepath.Clean(path)
	for _, part := range strings.Split(clean, string(os.PathSeparator)) {
		if part == ".." {
			return "", errors.New("path escapes the workspace")
		}
	}
	root, err := filepath.Abs(l.Root)
	if err != nil {
		return "", err
	}
	dest := filepath.Join(root, clean)
	if dest != root && !strings.HasPrefix(dest, root+string(os.PathSeparator)) {
		return "", errors.New("path escapes the workspace")
	}
	if !allowRoot && dest == root {
		return "", errors.New("invalid path")
	}
	if err := rejectSymlink(root, dest); err != nil {
		return "", err
	}
	return dest, nil
}

func rejectSymlink(root, dest string) error {
	rel, err := filepath.Rel(root, dest)
	if err != nil {
		return err
	}
	current := root
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		if part == "" || part == "." {
			continue
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("symlink is not allowed")
		}
	}
	return nil
}

func safeName(name string) bool {
	if name == "" || len(name) > 80 || strings.Contains(name, "..") {
		return false
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_' && r != '.' {
			return false
		}
	}
	return true
}
