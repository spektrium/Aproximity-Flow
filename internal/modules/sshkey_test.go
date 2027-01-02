package modules

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aproximity.dev/flow/internal/runctx"
	"golang.org/x/crypto/ssh"
)

func TestValidatePrivateKeyBytes(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		t.Fatal(err)
	}
	good := pem.EncodeToMemory(block)
	if _, err := ssh.ParsePrivateKey(good); err != nil {
		t.Fatal(err)
	}
	if _, err := ssh.ParsePrivateKey([]byte("not-a-key\n")); err == nil {
		t.Fatal("malformed key should fail")
	}
}

func TestValidatePrivateKeyFileFailsFast(t *testing.T) {
	root := t.TempDir()
	secret := t.TempDir()
	local := &runctx.Local{Root: root, Secret: secret}
	call := Call{Context: local}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		t.Fatal(err)
	}
	good := pem.EncodeToMemory(block)
	write := func(name string, body []byte) string {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, body, 0o600); err != nil {
			t.Fatal(err)
		}
		return name
	}
	if err := validatePrivateKeyFile(context.Background(), call, write("good", good)); err != nil {
		t.Fatal(err)
	}
	crlf := []byte(strings.ReplaceAll(string(good), "\n", "\r\n"))
	if err := validatePrivateKeyFile(context.Background(), call, write("crlf", crlf)); err != nil {
		t.Fatalf("CRLF OpenSSH key should remain readable: %v", err)
	}
	if err := validatePrivateKeyFile(context.Background(), call, write("missing-nl", good[:len(good)-1])); err != nil {
		t.Fatalf("parser accepted or rejected missing newline consistently: %v", err)
	}
	if err := validatePrivateKeyFile(context.Background(), call, write("bad", []byte("not-a-key\n"))); err == nil {
		t.Fatal("malformed key should fail")
	}
	encrypted, err := ssh.MarshalPrivateKeyWithPassphrase(key, "", []byte("secret-pass"))
	if err != nil {
		t.Fatal(err)
	}
	err = validatePrivateKeyFile(context.Background(), call, write("enc", pem.EncodeToMemory(encrypted)))
	if err == nil || !strings.Contains(err.Error(), "encrypted") {
		t.Fatalf("encrypted key: %v", err)
	}
	if err := validatePrivateKeyFile(context.Background(), call, "absent"); err == nil {
		t.Fatal("missing key should fail")
	}
	if err := validatePrivateKeyFile(context.Background(), call, ""); err == nil {
		t.Fatal("empty path should fail")
	}
	openPath := filepath.Join(root, "open")
	if err := os.WriteFile(openPath, good, 0o644); err != nil {
		t.Fatal(err)
	}
	// A restrictive umask can turn the requested 0644 into 0600.
	if err := os.Chmod(openPath, 0o644); err != nil {
		t.Fatal(err)
	}
	err = validatePrivateKeyFile(context.Background(), call, "open")
	if err == nil || !strings.Contains(err.Error(), "permissions") {
		t.Fatalf("open permissions: %v", err)
	}
	if strings.Contains(err.Error(), "BEGIN") || strings.Contains(err.Error(), "secret-pass") {
		t.Fatal("validation error leaked key material")
	}
}
