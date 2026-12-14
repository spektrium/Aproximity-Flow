package runctx

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"aproximity.dev/flow/internal/sysenv"
)

// SSH is one remote host. It does not forward an agent, request a TTY, or
// escalate privileges. Closing the client does not prove remote processes exited.
type SSH struct {
	Client  *ssh.Client
	Workdir string
	Env     map[string]string
}

// Dial opens one SSH connection.
// Password and key are not placed in a process argument list.
// HostKey is required. There is no default that accepts any key.
type Dial struct {
	Address string
	User    string
	Auth    []ssh.AuthMethod
	HostKey ssh.HostKeyCallback
	Timeout time.Duration
}

func DialSSH(ctx context.Context, spec Dial) (*SSH, error) {
	if spec.HostKey == nil || spec.User == "" || spec.Address == "" || len(spec.Auth) == 0 {
		return nil, errors.New("ssh dial is incomplete")
	}
	timeout := spec.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", spec.Address)
	if err != nil {
		return nil, &DialError{Err: err}
	}
	clientConn, channels, requests, err := ssh.NewClientConn(conn, spec.Address, &ssh.ClientConfig{
		User:            spec.User,
		Auth:            spec.Auth,
		HostKeyCallback: spec.HostKey,
		Timeout:         timeout,
	})
	if err != nil {
		_ = conn.Close()
		if isHostKey(err) {
			return nil, &HostKeyError{Err: err}
		}
		if isAuth(err) {
			return nil, &AuthError{Err: err}
		}
		return nil, &DialError{Err: err}
	}
	return &SSH{Client: ssh.NewClient(clientConn, channels, requests)}, nil
}

// DialError is a connection failure before a command was sent. It may be retried.
type DialError struct{ Err error }

func (e *DialError) Error() string { return "ssh connection failed: " + e.Err.Error() }
func (e *DialError) Unwrap() error { return e.Err }

// AuthError is a rejected login. It is not retried.
type AuthError struct{ Err error }

func (e *AuthError) Error() string { return "ssh authentication failed" }
func (e *AuthError) Unwrap() error { return e.Err }

// HostKeyError means the server key did not match the pinned key.
type HostKeyError struct{ Err error }

func (e *HostKeyError) Error() string { return "ssh host key mismatch" }
func (e *HostKeyError) Unwrap() error { return e.Err }

func isHostKey(err error) bool {
	text := err.Error()
	return strings.Contains(text, "host key") || strings.Contains(text, "knownhosts")
}

func isAuth(err error) bool {
	text := err.Error()
	return strings.Contains(text, "unable to authenticate") || strings.Contains(text, "no supported methods")
}

func (s *SSH) Kind() string { return "ssh" }

func (s *SSH) Execute(ctx context.Context, req Exec) (Result, error) {
	if s.Client == nil {
		return Result{}, errors.New("ssh session is closed")
	}
	if req.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, req.Timeout)
		defer cancel()
	}
	session, err := s.Client.NewSession()
	if err != nil {
		return Result{Unknown: true}, err
	}
	defer session.Close()
	command := ""
	if req.Shell != "" {
		if req.Shell != "sh" && req.Shell != "bash" {
			return Result{}, errors.New("shell must be sh or bash")
		}
		command = req.Shell + " -c " + Quote(req.Script)
	} else {
		if len(req.Argv) == 0 {
			return Result{}, errors.New("missing command")
		}
		command = QuoteAll(req.Argv)
	}
	if req.Dir != "" || len(req.Env) > 0 || s.Workdir != "" || len(s.Env) > 0 {
		command = remotePrefix(s, req) + command
	}
	var output ProcessOutput
	session.Stdout, session.Stderr = output.Writers(req)
	if req.Stdin != nil {
		session.Stdin = req.Stdin
	}
	done := make(chan error, 1)
	go func() { done <- session.Run(command) }()
	select {
	case <-ctx.Done():
		_ = session.Close()
		result := output.Finish()
		result.Unknown = true
		return result, ctx.Err()
	case err := <-done:
		result := output.Finish()
		if err == nil {
			return result, nil
		}
		var exit *ssh.ExitError
		if errors.As(err, &exit) {
			result.ExitCode = exit.ExitStatus()
			return result, nil
		}
		result.Unknown = true
		return result, err
	}
}

func remotePrefix(s *SSH, req Exec) string {
	var b strings.Builder
	env := map[string]string{}
	for key, value := range s.Env {
		env[key] = value
	}
	for key, value := range req.Env {
		env[key] = value
	}
	names := make([]string, 0, len(env))
	for key := range env {
		names = append(names, key)
	}
	sortStrings(names)
	for _, key := range names {
		if !envName(key) || strings.ContainsAny(env[key], "\x00\r\n") {
			continue
		}
		b.WriteString("export ")
		b.WriteString(key)
		b.WriteByte('=')
		b.WriteString(Quote(env[key]))
		b.WriteString("; ")
	}
	dir := s.Workdir
	if req.Dir != "" {
		dir = req.Dir
	}
	if dir != "" {
		b.WriteString("cd ")
		b.WriteString(Quote(dir))
		b.WriteString(" && ")
	}
	return b.String()
}

func (s *SSH) WriteFile(ctx context.Context, path string, body []byte, mode uint32) error {
	return s.withSFTP(ctx, func(client *sftp.Client) error {
		dest, err := sftpPath(path)
		if err != nil {
			return err
		}
		if err := sftpNoSymlink(client, dest); err != nil {
			return err
		}
		if parent := pathDir(dest); parent != "" && parent != "/" {
			if err := client.MkdirAll(parent); err != nil {
				return err
			}
		}
		file, err := client.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
		if err != nil {
			return err
		}
		defer file.Close()
		if _, err := file.Write(body); err != nil {
			return err
		}
		perm := os.FileMode(mode)
		if perm == 0 {
			perm = 0o644
		}
		return client.Chmod(dest, perm)
	})
}

func (s *SSH) ReadFile(ctx context.Context, path string, limit int64) ([]byte, error) {
	var body []byte
	err := s.withSFTP(ctx, func(client *sftp.Client) error {
		dest, err := sftpPath(path)
		if err != nil {
			return err
		}
		if err := sftpNoSymlink(client, dest); err != nil {
			return err
		}
		info, err := client.Lstat(dest)
		if err != nil {
			return err
		}
		if info.Size() > limit {
			return errors.New("file is larger than the limit")
		}
		file, err := client.Open(dest)
		if err != nil {
			return err
		}
		defer file.Close()
		body, err = io.ReadAll(io.LimitReader(file, limit+1))
		if err != nil {
			return err
		}
		if int64(len(body)) > limit {
			return errors.New("file is larger than the limit")
		}
		return nil
	})
	return body, err
}

func (s *SSH) Remove(ctx context.Context, path string) error {
	return s.withSFTP(ctx, func(client *sftp.Client) error {
		dest, err := sftpPath(path)
		if err != nil {
			return err
		}
		info, err := client.Lstat(dest)
		if err != nil {
			return err
		}
		if info.IsDir() {
			return errors.New("refusing to remove a remote directory implicitly")
		}
		return client.Remove(dest)
	})
}

func (s *SSH) SecretPath(name string) (string, error) {
	if name == "" || strings.Contains(name, "..") || strings.Contains(name, "/") {
		return "", errors.New("invalid secret path")
	}
	return "/tmp/aflow-secrets/" + name, nil
}

func (s *SSH) Has(ctx context.Context, executable string) bool {
	if strings.ContainsAny(executable, " \t\r\n/") {
		return false
	}
	result, err := s.Execute(ctx, Exec{Argv: []string{"sh", "-c", "command -v " + Quote(executable)}})
	return err == nil && result.ExitCode == 0 && !result.Unknown
}

func (s *SSH) Cleanup(context.Context) error {
	if s.Client == nil {
		return nil
	}
	err := s.Client.Close()
	s.Client = nil
	return err
}

func (s *SSH) withSFTP(ctx context.Context, fn func(*sftp.Client) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	client, err := sftp.NewClient(s.Client)
	if err != nil {
		return err
	}
	defer client.Close()
	return fn(client)
}

func pathDir(value string) string { return path.Dir(value) }

func sftpNoSymlink(client *sftp.Client, dest string) error {
	current := dest
	for {
		info, err := client.Lstat(current)
		if err != nil {
			if os.IsNotExist(err) {
				parent := path.Dir(current)
				if parent == current {
					return nil
				}
				current = parent
				continue
			}
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("symlink is not allowed")
		}
		parent := path.Dir(current)
		if parent == current {
			return nil
		}
		current = parent
	}
}

func sftpPath(path string) (string, error) {
	if path == "" || strings.Contains(path, "\x00") || strings.Contains(path, "..") {
		return "", errors.New("invalid remote path")
	}
	if strings.HasPrefix(path, "secret:") {
		return "", errors.New("local secret path is not a remote path")
	}
	return path, nil
}

func envName(key string) bool {
	if key == "" || strings.HasPrefix(key, "AFLOW_") && key != "AFLOW_SSH_CONFIG" && key != "AFLOW_OUTPUT" && !sysenv.IsPublic(key) {
		return false
	}
	for i, r := range key {
		if i == 0 && !((r >= 'A' && r <= 'Z') || r == '_') {
			return false
		}
		if !((r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_') {
			return false
		}
	}
	return true
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}
