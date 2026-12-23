package modules

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"aproximity.dev/flow/internal/runctx"
	"golang.org/x/crypto/ssh"
)

func validatePrivateKeyFile(ctx context.Context, call Call, path string) error {
	if path == "" {
		return fail("private_key", "required", "The SSH private key file is missing.")
	}
	raw, readErr := call.Context.ReadFile(ctx, path, 64<<10)
	if readErr == nil {
		if len(raw) == 0 {
			return fail("private_key", "invalid", "The SSH private key file is empty.")
		}
		if err := checkPrivateKeyPermissions(ctx, call, path); err != nil {
			return err
		}
		return parsePrivateKeyBytes(raw)
	}
	if !privateKeyExists(ctx, call, path) {
		return fail("private_key", "missing", "The SSH private key file could not be read.")
	}
	if err := checkPrivateKeyPermissions(ctx, call, path); err != nil {
		return err
	}
	// Job containers do not return secret bytes to the runner. Check the file in place.
	return checkPrivateKeyWithTool(ctx, call, path)
}

func parsePrivateKeyBytes(raw []byte) error {
	_, err := ssh.ParsePrivateKey(raw)
	if err == nil {
		return nil
	}
	var missing *ssh.PassphraseMissingError
	if errors.As(err, &missing) {
		return fail("private_key", "passphrase", "The SSH private key is encrypted. This step needs an unencrypted key file.")
	}
	return fail("private_key", "invalid", "The SSH private key could not be read. Check the format and preserve the original bytes, including the final newline.")
}

func privateKeyExists(ctx context.Context, call Call, path string) bool {
	if call.Context == nil || !call.Context.Has(ctx, "stat") {
		return false
	}
	ran, err := call.Context.Execute(ctx, runctx.Exec{Argv: []string{"stat", "-c", "%s", path}})
	return err == nil && !ran.Unknown && ran.ExitCode == 0
}

func checkPrivateKeyWithTool(ctx context.Context, call Call, path string) error {
	if call.Context == nil || !call.Context.Has(ctx, "ssh-keygen") {
		return fail("private_key", "tool", "The SSH private key could not be checked because ssh-keygen is not available.")
	}
	ran, err := call.Context.Execute(ctx, runctx.Exec{Argv: []string{"ssh-keygen", "-y", "-P", "", "-f", path}})
	if err != nil || ran.Unknown {
		return fail("private_key", "invalid", "The SSH private key could not be read. Check the format and preserve the original bytes, including the final newline.")
	}
	if ran.ExitCode == 0 {
		return nil
	}
	stderr := strings.ToLower(string(ran.Stderr))
	if strings.Contains(stderr, "passphrase") || strings.Contains(stderr, "encrypted") {
		return fail("private_key", "passphrase", "The SSH private key is encrypted. This step needs an unencrypted key file.")
	}
	return fail("private_key", "invalid", "The SSH private key could not be read. Check the format and preserve the original bytes, including the final newline.")
}

func checkPrivateKeyPermissions(ctx context.Context, call Call, path string) error {
	if call.Context == nil || !call.Context.Has(ctx, "stat") {
		return nil
	}
	ran, err := call.Context.Execute(ctx, runctx.Exec{Argv: []string{"stat", "-c", "%a", path}})
	if err != nil || ran.Unknown || ran.ExitCode != 0 {
		return nil
	}
	mode, convErr := strconv.ParseUint(strings.TrimSpace(string(ran.Stdout)), 8, 32)
	if convErr != nil {
		return nil
	}
	if mode&0o077 != 0 {
		return fail("private_key", "permissions", "The SSH private key permissions are too open. Restrict the file to its owner.")
	}
	return nil
}
