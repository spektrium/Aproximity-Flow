//go:build integration

package integration

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/executor"
)

func TestAnsibleFileSecretAndKnownHost(t *testing.T) {
	image := os.Getenv("AFLOW_TEST_ANSIBLE_IMAGE")
	if image == "" {
		t.Skip("set AFLOW_TEST_ANSIBLE_IMAGE to the image from tests/integration/testdata/ansible")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	keyPath := filepath.Join(t.TempDir(), "laboratory")
	if out, err := exec.CommandContext(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", keyPath).CombinedOutput(); err != nil {
		t.Fatalf("generate disposable SSH key: %v %s", err, out)
	}
	privateKey, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	publicKey, err := os.ReadFile(keyPath + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	const name = "ANSIBLE_SSH_PRIVATE_KEY"
	owner := executor.Ownership{Instance: uuid.New(), Runner: uuid.New(), Attempt: uuid.New(), Lease: uuid.New()}
	docker := executor.Docker{}
	t.Cleanup(func() {
		_ = docker.CleanupOwned(context.Background(), owner)
	})
	credentialPath := executor.ProjectSecretPath(name)
	env := map[string]string{
		name: credentialPath, "ANSIBLE_HOST_KEY_CHECKING": "True",
		"ANSIBLE_SSH_ARGS":        "-o ControlMaster=no -o ControlPath=none",
		"ANSIBLE_SSH_COMMON_ARGS": "-o UserKnownHostsFile=/workspace/known_hosts -o StrictHostKeyChecking=yes",
	}
	const setup = `set -eu
adduser -D -s /bin/sh aflow-lab
password="$(head -c 32 /dev/urandom | base64)"
printf '%s:%s\n' aflow-lab "$password" | chpasswd
mkdir -p /run/sshd /home/aflow-lab/.ssh
chmod 700 /home/aflow-lab/.ssh
umask 077
printf '%s\n' "$PUBLIC_KEY" > /home/aflow-lab/.ssh/authorized_keys
chown -R aflow-lab:aflow-lab /home/aflow-lab/.ssh
ssh-keygen -q -t ed25519 -N '' -f /tmp/lab_host
cat >/tmp/lab_sshd.conf <<'SSH'
Port 2222
HostKey /tmp/lab_host
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin no
PidFile /tmp/lab_sshd.pid
Subsystem sftp internal-sftp
SSH
exec /usr/sbin/sshd -D -e -f /tmp/lab_sshd.conf`
	if _, err := docker.Launch(ctx, owner, executor.Spec{
		AttemptID: owner.Attempt.String(), Image: image, Env: env, Hold: true, NetworkMode: "internal",
		SecretFiles: map[string]string{name: string(privateKey)},
		Services: []executor.Service{{
			Name: "laboratory", Image: image, Command: []string{"sh", "-c", setup},
			Env:           map[string]string{"PUBLIC_KEY": string(publicKey)},
			HealthCommand: []string{"test", "-f", "/tmp/lab_sshd.pid"},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = docker.Stop(context.Background(), owner) }()
	serviceName := "aflow-svc-" + owner.Attempt.String() + "-laboratory"
	hostKey, err := exec.CommandContext(ctx, "docker", "exec", serviceName, "cat", "/tmp/lab_host.pub").Output()
	if err != nil {
		t.Fatal(err)
	}
	knownHosts := append([]byte("[laboratory]:2222 "), hostKey...)
	if err := docker.WriteFile(ctx, owner, "known_hosts", knownHosts); err != nil {
		t.Fatal(err)
	}
	source := `version: 3
jobs:
  verify:
    image: alpine:3.22
    steps:
      - run: |
          set -eu
          printf 'test ansible_host=laboratory ansible_port=2222 ansible_user=aflow-lab ansible_python_interpreter=/usr/bin/python3\n' > inventory.ini
          cat > site.yml <<'PLAYBOOK'
          - hosts: all
            gather_facts: false
            tasks:
              - ansible.builtin.copy:
                  content: verified
                  dest: /tmp/aflow-ansible-fixture
                  mode: '0600'
          PLAYBOOK
          ansible-galaxy collection init test.fixture
          ansible-galaxy collection build test/fixture --output-path /workspace
          printf 'collections:\n  - name: ./test-fixture-1.0.0.tar.gz\n    type: file\n' > requirements.yml
      - uses: ansible.collection_install@1
        with:
          requirements: requirements.yml
          path: collections
      - run: test -f collections/ansible_collections/test/fixture/MANIFEST.json
      - uses: ansible.playbook@1
        with:
          inventory: inventory.ini
          playbook: site.yml
          private_key: ${{ secrets.ANSIBLE_SSH_PRIVATE_KEY }}
      - uses: ansible.playbook@1
        with:
          inventory: inventory.ini
          playbook: site.yml
          private_key: ${{ secrets.ANSIBLE_SSH_PRIVATE_KEY }}
`
	snapshot, err := compiler.Compile([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	container := &executor.JobContainer{Docker: docker, Owner: owner}
	plan := executor.Plan{
		Steps: snapshot.Jobs[0].Steps, Env: env, Log: &output,
		Secrets: map[string]string{name: string(privateKey)}, SecretPaths: map[string]string{name: credentialPath},
		CredentialMasks: []string{string(privateKey)},
	}
	report := executor.RunPlan(ctx, container, plan)
	if report.Status != "succeeded" {
		t.Fatalf("Ansible failed: %s\n%s", report.Error, output.String())
	}
	if !regexp.MustCompile(`(?m)^test\s+:.*changed=1`).Match(output.Bytes()) ||
		!regexp.MustCompile(`(?m)^test\s+:.*changed=0`).Match(output.Bytes()) {
		t.Fatalf("Ansible did not converge: %s", output.String())
	}

	output.Reset()
	env["ANSIBLE_SSH_COMMON_ARGS"] += " -o HostKeyAlias=unexpected-host"
	plan.Steps = plan.Steps[len(plan.Steps)-1:]
	report = executor.RunPlan(ctx, container, plan)
	if report.Status != "failed" || !strings.Contains(output.String(), "Host key verification failed") {
		t.Fatalf("Ansible accepted an unknown SSH host: %s\n%s", report.Status, output.String())
	}
}
