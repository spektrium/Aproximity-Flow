package modules

import (
	"context"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"aproximity.dev/flow/internal/runctx"
)

func sshSetup(ctx context.Context, call Call) (Result, error) {
	material, err := nestedSecret(call, "auth", "private_key")
	if err != nil {
		return Result{}, err
	}
	keyPath, err := writeSecret(ctx, call, "id_"+call.Attempt, []byte(material))
	if err != nil {
		return Result{}, err
	}
	configPath, err := writeSecret(ctx, call, "ssh_config_"+call.Attempt, []byte(sshConfig(call, keyPath)))
	if err != nil {
		return Result{}, err
	}
	return Result{Env: map[string]string{
		"AFLOW_SSH_CONFIG": configPath,
		"GIT_SSH_COMMAND":  "ssh -F " + runctx.Quote(configPath),
	}, Outputs: map[string]string{"config": configPath}}, nil
}

func sshConfig(call Call, keyPath string) string {
	port := integer(call.Inputs, "port")
	if port == 0 {
		port = 22
	}
	var b strings.Builder
	b.WriteString("Host *\n")
	b.WriteString("  User " + text(call.Inputs, "user") + "\n")
	b.WriteString("  Port " + strconv.Itoa(port) + "\n")
	b.WriteString("  IdentityFile " + keyPath + "\n")
	b.WriteString("  IdentitiesOnly yes\n")
	b.WriteString("  StrictHostKeyChecking yes\n")
	b.WriteString("  ForwardAgent no\n")
	b.WriteString("  RequestTTY no\n")
	return b.String()
}

func sshExec(ctx context.Context, call Call) (Result, error) {
	client, err := connect(ctx, call)
	if err != nil {
		return Result{}, err
	}
	defer client.Cleanup(context.Background())
	client.Workdir = text(call.Inputs, "workdir")
	ran, err := call.execute(ctx, client, runctx.Exec{Shell: "sh", Script: text(call.Inputs, "command"), Env: call.Env, Dir: call.Workdir}, true)
	result := Result{ExitCode: ran.ExitCode, Unknown: ran.Unknown, Logs: string(ran.Stdout) + string(ran.Stderr), Outputs: map[string]string{"exit_code": strconv.Itoa(ran.ExitCode)}}
	if call.ExecuteLogged != nil {
		result.Logs = ""
	}
	if ran.Unknown {
		return result, fail("command", "unknown", "The remote command has no confirmed exit code. It was not retried.")
	}
	if err != nil {
		return result, err
	}
	if ran.ExitCode != 0 {
		return result, fail("command", "exit", "The remote command failed.")
	}
	return result, nil
}

func sshCopy(ctx context.Context, call Call, upload bool) (Result, error) {
	client, err := connect(ctx, call)
	if err != nil {
		return Result{}, err
	}
	defer client.Cleanup(context.Background())
	const limit = 32 << 20
	if upload {
		body, err := call.Context.ReadFile(ctx, text(call.Inputs, "local"), limit)
		if err != nil {
			return Result{}, fail("local", "path", "The local file could not be read.")
		}
		if err := client.WriteFile(ctx, text(call.Inputs, "remote"), body, 0o644); err != nil {
			return Result{Unknown: true}, fail("remote", "unknown", "The upload did not confirm completion.")
		}
		return Result{}, nil
	}
	body, err := client.ReadFile(ctx, text(call.Inputs, "remote"), limit)
	if err != nil {
		return Result{}, fail("remote", "path", "The remote file could not be read.")
	}
	if err := call.Context.WriteFile(ctx, text(call.Inputs, "local"), body, 0o644); err != nil {
		return Result{}, err
	}
	return Result{Outputs: map[string]string{"path": text(call.Inputs, "local")}}, nil
}

// OpenSession dials the host for a nested step list. The caller closes it.
func OpenSession(ctx context.Context, call Call) (*runctx.SSH, error) {
	client, err := connect(ctx, call)
	if err != nil {
		return nil, err
	}
	client.Workdir = text(call.Inputs, "workdir")
	return client, nil
}

func connect(ctx context.Context, call Call) (*runctx.SSH, error) {
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		client, err := dialOnce(ctx, call)
		if err == nil {
			return client, nil
		}
		var dialErr *runctx.DialError
		last = err
		if !errorIs(err, &dialErr) || attempt == 2 {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 200 * time.Millisecond):
		}
	}
	return nil, last
}

func dialOnce(ctx context.Context, call Call) (*runctx.SSH, error) {
	auth, err := sshMethods(call)
	if err != nil {
		return nil, err
	}
	callback, err := hostCallback(call)
	if err != nil {
		return nil, err
	}
	port := integer(call.Inputs, "port")
	if port == 0 {
		port = 22
	}
	timeout, _ := time.ParseDuration(text(call.Inputs, "timeout"))
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return runctx.DialSSH(ctx, runctx.Dial{
		Address: net.JoinHostPort(text(call.Inputs, "host"), strconv.Itoa(port)),
		User:    text(call.Inputs, "user"),
		Auth:    auth,
		HostKey: callback,
		Timeout: timeout,
	})
}

func sshMethods(call Call) ([]ssh.AuthMethod, error) {
	raw, _ := call.Inputs["auth"].(map[string]any)
	var methods []ssh.AuthMethod
	if raw["private_key"] != nil {
		material, err := secretValue(call, raw["private_key"])
		if err != nil {
			return nil, err
		}
		var signer ssh.Signer
		if raw["passphrase"] != nil {
			pass, err := secretValue(call, raw["passphrase"])
			if err != nil {
				return nil, err
			}
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(material), []byte(pass))
			if err != nil {
				return nil, fail("auth.private_key", "auth", "The private key could not be read.")
			}
		} else {
			signer, err = ssh.ParsePrivateKey([]byte(material))
			if err != nil {
				return nil, fail("auth.private_key", "auth", "The private key could not be read.")
			}
		}
		methods = append(methods, ssh.PublicKeys(signer))
	}
	if raw["password"] != nil {
		password, err := secretValue(call, raw["password"])
		if err != nil {
			return nil, err
		}
		methods = append(methods, ssh.Password(password), ssh.KeyboardInteractive(func(user, instruction string, questions []string, echos []bool) ([]string, error) {
			answers := make([]string, len(questions))
			for i := range questions {
				answers[i] = password
			}
			return answers, nil
		}))
	}
	if len(methods) == 0 {
		return nil, fail("auth", "required", "Add a private key or a password secret.")
	}
	return methods, nil
}

func hostCallback(call Call) (ssh.HostKeyCallback, error) {
	if pinned := text(call.Inputs, "pinned_host_key"); pinned != "" {
		key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(pinned))
		if err != nil {
			return nil, fail("pinned_host_key", "host_key", "The pinned host key could not be parsed.")
		}
		return ssh.FixedHostKey(key), nil
	}
	material, err := secretValue(call, call.Inputs["known_hosts"])
	if err != nil {
		return nil, err
	}
	file, err := os.CreateTemp("", "aflow-known-hosts-*")
	if err != nil {
		return nil, err
	}
	name := file.Name()
	if _, err := file.WriteString(material); err != nil {
		file.Close()
		os.Remove(name)
		return nil, err
	}
	file.Close()
	callback, err := knownhosts.New(name)
	os.Remove(name)
	if err != nil {
		return nil, fail("known_hosts", "host_key", "known_hosts could not be read.")
	}
	// knownhosts.New reads the file during New, so the temp file can be removed.
	return callback, nil
}

func nestedSecret(call Call, object, field string) (string, error) {
	raw, _ := call.Inputs[object].(map[string]any)
	if raw[field] == nil {
		return "", fail(object+"."+field, "required", "Add "+field+".")
	}
	return secretValue(call, raw[field])
}

func errorIs(err error, target any) bool {
	switch target.(type) {
	case **runctx.DialError:
		_, ok := err.(*runctx.DialError)
		return ok
	default:
		return false
	}
}
