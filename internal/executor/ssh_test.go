package executor

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/runctx"
	"aproximity.dev/flow/internal/testssh"
	"golang.org/x/crypto/ssh"
)

func TestSSHAuthenticationHostKeyUploadAndNestedRun(t *testing.T) {
	server, signer, keyPEM := startSSH(t, false)
	host := ssh.MarshalAuthorizedKey(server.HostKey.PublicKey())
	root := t.TempDir()
	local := &runctx.Local{Root: root, Secret: t.TempDir()}
	hostName, portText, err := net.SplitHostPort(server.Addr())
	if err != nil {
		t.Fatal(err)
	}
	port, _ := strconv.Atoi(portText)
	snapshot := compileJob(t, `
version: 3
jobs:
  work:
    image: alpine:3.22
    steps:
      - uses: ssh.exec@1
        env:
          BAD: $(echo pwned)'quoted'
        with:
          host: 127.0.0.1
          port: 22
          user: deploy
          pinned_host_key: PLACE
          command: printf %s "$BAD" > quoted.txt
          auth:
            private_key: ${{ secrets.SSH_KEY }}
      - uses: ssh.upload@1
        with:
          host: 127.0.0.1
          port: 22
          user: deploy
          pinned_host_key: PLACE
          local: note.txt
          remote: PLACE
          auth:
            private_key: ${{ secrets.SSH_KEY }}
      - uses: ssh.session@1
        with:
          host: 127.0.0.1
          port: 22
          user: deploy
          pinned_host_key: PLACE
          auth:
            private_key: ${{ secrets.SSH_KEY }}
        steps:
          - name: remote
            run: echo nested > nested.txt
`)
	remoteNote := filepath.Join(server.Dir, "note.txt")
	patchSSH(snapshot.Jobs[0].Steps, hostName, port, strings.TrimSpace(string(host)), remoteNote)
	if err := os.WriteFile(filepath.Join(root, "note.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	report := RunPlan(context.Background(), local, Plan{
		Steps: snapshot.Jobs[0].Steps, Secrets: map[string]string{"SSH_KEY": string(keyPEM)}, FinallyTimeout: time.Second,
	})
	if report.Status != "succeeded" {
		t.Fatalf("%s %s %+v", report.Status, report.Error, report.Records)
	}
	body, err := os.ReadFile(remoteNote)
	if err != nil || string(body) != "hello" {
		t.Fatalf("upload %q %v", body, err)
	}
	nested, err := os.ReadFile(filepath.Join(server.Dir, "nested.txt"))
	if err != nil || string(nested) != "nested\n" {
		t.Fatalf("nested %q %v", nested, err)
	}
	quoted, err := os.ReadFile(filepath.Join(server.Dir, "quoted.txt"))
	if err != nil || string(quoted) != "$(echo pwned)'quoted'" {
		t.Fatalf("remote quoting %q %v", quoted, err)
	}
	if server.Commands.Load() < 2 {
		t.Fatalf("commands %d", server.Commands.Load())
	}
	_ = signer
}

func TestSSHRejectsBadAuthAndHostKeyWithoutRunningACommand(t *testing.T) {
	server, _, keyPEM := startSSH(t, false)
	other, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	otherSigner, err := ssh.NewSignerFromKey(other)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	local := &runctx.Local{Root: root, Secret: t.TempDir()}
	_, portText, _ := net.SplitHostPort(server.Addr())
	port, _ := strconv.Atoi(portText)
	snapshot := compileJob(t, `
version: 3
jobs:
  work:
    image: alpine:3.22
    steps:
      - uses: ssh.exec@1
        with:
          host: 127.0.0.1
          port: 22
          user: deploy
          pinned_host_key: PLACE
          command: echo should-not-run
          auth:
            private_key: ${{ secrets.SSH_KEY }}
`)
	patchSSH(snapshot.Jobs[0].Steps, "127.0.0.1", port, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(otherSigner.PublicKey()))), "")
	report := RunPlan(context.Background(), local, Plan{Steps: snapshot.Jobs[0].Steps, Secrets: map[string]string{"SSH_KEY": string(keyPEM)}})
	if report.Status != "failed" {
		t.Fatalf("host key %s %s", report.Status, report.Error)
	}
	if server.Commands.Load() != 0 {
		t.Fatalf("host mismatch ran a command: %d", server.Commands.Load())
	}

	patchSSH(snapshot.Jobs[0].Steps, "127.0.0.1", port, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(server.HostKey.PublicKey()))), "")
	report = RunPlan(context.Background(), local, Plan{Steps: snapshot.Jobs[0].Steps, Secrets: map[string]string{"SSH_KEY": "not-a-key"}})
	if report.Status != "failed" || server.Commands.Load() != 0 {
		t.Fatalf("bad key %s commands %d", report.Status, server.Commands.Load())
	}
}

func TestSSHLostConnectionIsUnknownAndNotRetried(t *testing.T) {
	server, _, keyPEM := startSSH(t, true)
	root := t.TempDir()
	local := &runctx.Local{Root: root, Secret: t.TempDir()}
	_, portText, _ := net.SplitHostPort(server.Addr())
	port, _ := strconv.Atoi(portText)
	snapshot := compileJob(t, `
version: 3
jobs:
  work:
    image: alpine:3.22
    steps:
      - uses: ssh.exec@1
        with:
          host: 127.0.0.1
          port: 22
          user: deploy
          pinned_host_key: PLACE
          command: echo lost
          auth:
            private_key: ${{ secrets.SSH_KEY }}
`)
	patchSSH(snapshot.Jobs[0].Steps, "127.0.0.1", port, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(server.HostKey.PublicKey()))), "")
	report := RunPlan(context.Background(), local, Plan{Steps: snapshot.Jobs[0].Steps, Secrets: map[string]string{"SSH_KEY": string(keyPEM)}})
	if report.Status != "unknown" {
		t.Fatalf("lost connection %s %s", report.Status, report.Error)
	}
	if server.Commands.Load() != 1 {
		t.Fatalf("command was retried: %d", server.Commands.Load())
	}
}

func TestSecretFileStaysOutsideTheWorkspace(t *testing.T) {
	root := t.TempDir()
	secret := t.TempDir()
	local := &runctx.Local{Root: root, Secret: secret}
	snapshot := compileJob(t, `
version: 3
jobs:
  work:
    image: alpine:3.22
    steps:
      - uses: secret.file@1
        with:
          value: ${{ secrets.TOKEN }}
          name: TOKEN
`)
	report := RunPlan(context.Background(), local, Plan{Steps: snapshot.Jobs[0].Steps, Secrets: map[string]string{"TOKEN": "super-secret"}})
	if report.Status != "succeeded" {
		t.Fatalf("%s %s", report.Status, report.Error)
	}
	matches, _ := filepath.Glob(filepath.Join(root, "*"))
	for _, match := range matches {
		body, _ := os.ReadFile(match)
		if strings.Contains(string(body), "super-secret") {
			t.Fatalf("secret written into the workspace: %s", match)
		}
	}
	found := false
	_ = filepath.Walk(secret, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		body, _ := os.ReadFile(path)
		if strings.Contains(string(body), "super-secret") {
			found = true
			if info.Mode().Perm()&0o077 != 0 {
				t.Fatalf("secret mode %s", info.Mode())
			}
		}
		return nil
	})
	if !found {
		t.Fatal("secret file was not written")
	}
	if err := local.Cleanup(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(secret); !os.IsNotExist(err) {
		t.Fatal("secret directory survived cleanup")
	}
}

func startSSH(t *testing.T, drop bool) (*testssh.Server, ssh.Signer, []byte) {
	t.Helper()
	hostKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostSigner, err := ssh.NewSignerFromKey(hostKey)
	if err != nil {
		t.Fatal(err)
	}
	clientKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	clientSigner, err := ssh.NewSignerFromKey(clientKey)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(clientKey, "")
	if err != nil {
		t.Fatal(err)
	}
	server := &testssh.Server{User: "deploy", PublicKey: clientSigner.PublicKey(), HostKey: hostSigner, Dir: t.TempDir(), Drop: drop}
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	return server, clientSigner, pem.EncodeToMemory(block)
}

func patchSSH(steps []compiler.Step, host string, port int, pinned, remote string) {
	for i := range steps {
		if strings.HasPrefix(steps[i].Uses, "ssh.") && steps[i].With != nil {
			steps[i].With["host"] = host
			steps[i].With["port"] = port
			steps[i].With["pinned_host_key"] = pinned
			if remote != "" && steps[i].Uses == "ssh.upload" {
				steps[i].With["remote"] = remote
			}
		}
		patchSSH(steps[i].Children, host, port, pinned, remote)
	}
}

func TestModulePathAndQuoteGuards(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	local := &runctx.Local{Root: root, Secret: t.TempDir()}
	if err := local.WriteFile(context.Background(), "../escape", []byte("no"), 0o644); err == nil {
		t.Fatal("path traversal was accepted")
	}
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("hidden"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := local.ReadFile(context.Background(), "link/secret", 100); err == nil {
		t.Fatal("symlink escape was readable")
	}
	if err := local.WriteFile(context.Background(), "link/secret", []byte("overwrite"), 0o644); err == nil {
		t.Fatal("symlink escape was writable")
	}
	quoted := runctx.Quote("$(echo pwned)'x'")
	ran, err := local.Execute(context.Background(), runctx.Exec{Shell: "sh", Script: "printf %s " + quoted})
	if err != nil || ran.ExitCode != 0 || string(ran.Stdout) != "$(echo pwned)'x'" {
		t.Fatalf("quote %s output %q err %v", quoted, ran.Stdout, err)
	}
}
