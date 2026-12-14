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
	"aproximity.dev/flow/internal/modules"
	"aproximity.dev/flow/internal/runctx"
)

func TestAnsibleFileSecretAndKnownHost(t *testing.T) {
	image := os.Getenv("AFLOW_TEST_ANSIBLE_IMAGE")
	if image == "" {
		t.Skip("set AFLOW_TEST_ANSIBLE_IMAGE to the image from tests/integration/testdata/ansible")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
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
	stand := func(host string) executor.Service {
		return executor.Service{Name: host, Image: image, Command: []string{"sh", "-c", setup},
			Env: map[string]string{"PUBLIC_KEY": string(publicKey)}, HealthCommand: []string{"test", "-f", "/tmp/lab_sshd.pid"}}
	}
	if _, err := docker.Launch(ctx, owner, executor.Spec{
		AttemptID: owner.Attempt.String(), Image: image, Env: env, Hold: true, NetworkMode: "internal",
		SecretFiles: map[string]string{name: string(privateKey)},
		Services:    []executor.Service{stand("laboratory"), stand("western")},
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
	secondHost := "aflow-svc-" + owner.Attempt.String() + "-western"
	secondKey, err := exec.CommandContext(ctx, "docker", "exec", secondHost, "cat", "/tmp/lab_host.pub").Output()
	if err != nil {
		t.Fatal(err)
	}
	knownHosts = append(knownHosts, []byte("[western]:2222 ")...)
	knownHosts = append(knownHosts, secondKey...)
	if err := docker.WriteFile(ctx, owner, "known_hosts", knownHosts); err != nil {
		t.Fatal(err)
	}
	source := `version: 3
jobs:
  verify:
    matrix: {stand: [test, west]}
    image: alpine:3.22
    steps:
      - run: |
          set -eu
          printf 'test ansible_host=laboratory ansible_port=2222 ansible_user=aflow-lab ansible_python_interpreter=/usr/bin/python3\n' > inventory.ini
          printf 'west ansible_host=western ansible_port=2222 ansible_user=aflow-lab ansible_python_interpreter=/usr/bin/python3\n' >> inventory.ini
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
          limit: ${{ matrix.stand }}
          require_hosts: all
          private_key: ${{ secrets.ANSIBLE_SSH_PRIVATE_KEY }}
      - uses: ansible.playbook@1
        with:
          inventory: inventory.ini
          playbook: site.yml
          limit: ${{ matrix.stand }}
          require_hosts: all
          private_key: ${{ secrets.ANSIBLE_SSH_PRIVATE_KEY }}
`
	snapshot, err := compiler.Compile([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Jobs) != 2 || snapshot.Jobs[0].Name != "verify-test" || snapshot.Jobs[1].Name != "verify-west" {
		t.Fatal("incorrect Ansible matrix")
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

	// Check an external side effect, not just Ansible's recap. Losing limit
	// would configure the second host during the first instance.
	if err := exec.CommandContext(ctx, "docker", "exec", secondHost, "test", "!", "-e", "/tmp/aflow-ansible-fixture").Run(); err != nil {
		t.Fatalf("first deployment crossed host boundary: %v", err)
	}
	second := plan
	steps := snapshot.Jobs[1].Steps
	second.Steps = steps[len(steps)-1:]
	output.Reset()
	if result := executor.RunPlan(ctx, container, second); result.Status != "succeeded" || !regexp.MustCompile(`(?m)^west\s+:.*changed=1`).Match(output.Bytes()) || strings.Contains(output.String(), "ok: [test]") {
		t.Fatalf("wrong second deployment: %s", result.Status)
	}
	if data, err := exec.CommandContext(ctx, "docker", "exec", secondHost, "cat", "/tmp/aflow-ansible-fixture").Output(); err != nil || string(data) != "verified" {
		t.Fatalf("missing second marker: %v", err)
	}
	for path, content := range map[string]string{
		"empty.ini":   "# no hosts\n",
		"invalid.yml": "all: [invalid\n",
		"empty-dynamic": `#!/bin/sh
printf '%s
' '{"all":{"hosts":[]}}'
`,
		"localhost.yml": "- hosts: localhost\n  connection: local\n  gather_facts: false\n  tasks:\n    - ansible.builtin.debug: {msg: localhost-worked}\n",
		"unmatched.yml": "- hosts: nonexisting\n  gather_facts: false\n  tasks: []\n",
		"mixed.yml":     "- hosts: nonexisting\n  gather_facts: false\n  tasks: []\n- hosts: localhost\n  connection: local\n  gather_facts: false\n  tasks:\n    - ansible.builtin.debug: {msg: localhost-worked}\n",
	} {
		if err := docker.WriteFile(ctx, owner, path, []byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	chmod, err := container.Execute(ctx, runctx.Exec{Argv: []string{"chmod", "+x", "empty-dynamic"}})
	if err != nil || chmod.ExitCode != 0 {
		t.Fatalf("make inventory executable: %v %s", err, chmod.Stderr)
	}

	for _, tc := range []struct {
		name, tool string
		inputs     map[string]any
		want       string
	}{
		{"missing inventory", "inventory", map[string]any{"inventory": "absent.ini"}, "failed to parse inventory source"},
		{"empty inventory", "inventory", map[string]any{"inventory": "empty.ini"}, "inventory contains no hosts"},
		{"invalid inventory", "inventory", map[string]any{"inventory": "invalid.yml"}, "failed to parse inventory source"},
		{"empty dynamic inventory", "inventory", map[string]any{"inventory": "empty-dynamic"}, "inventory contains no hosts"},
		{"unmatched group", "playbook", map[string]any{"playbook": "unmatched.yml", "inventory": "inventory.ini"}, "playbook matched no hosts"},
		{"limit excludes all targets", "playbook", map[string]any{"playbook": "site.yml", "inventory": "inventory.ini", "limit": "!all"}, "no hosts to target"},
		{"localhost", "playbook", map[string]any{"playbook": "localhost.yml"}, ""},
		{"localhost with another empty play", "playbook", map[string]any{"playbook": "mixed.yml"}, ""},
		{"strict empty play", "playbook", map[string]any{"playbook": "mixed.yml", "require_hosts": "all"}, "play with no matching hosts"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			module, _ := modules.Find("ansible." + tc.tool)
			tc.inputs["forks"] = 5
			result, err := modules.Execute(ctx, modules.Call{Context: container, Module: module, Inputs: tc.inputs})
			if tc.want == "" {
				if err != nil || !strings.Contains(result.Logs, "localhost-worked") {
					t.Fatalf("localhost play failed: %v\n%s", err, result.Logs)
				}
			} else if err == nil || !strings.Contains(err.Error()+result.Logs, tc.want) {
				t.Fatalf("expected %q in failure, got %v\n%s", tc.want, err, result.Logs)
			}
		})
	}

	output.Reset()
	env["ANSIBLE_SSH_COMMON_ARGS"] += " -o HostKeyAlias=unexpected-host"
	plan.Steps = plan.Steps[len(plan.Steps)-1:]
	report = executor.RunPlan(ctx, container, plan)
	if report.Status != "failed" || !strings.Contains(output.String(), "Host key verification failed") {
		t.Fatalf("Ansible accepted an unknown SSH host: %s\n%s", report.Status, output.String())
	}
	output.Reset()
	env["ANSIBLE_SSH_COMMON_ARGS"] = "-o UserKnownHostsFile=/workspace/known_hosts -o StrictHostKeyChecking=yes"
	mismatched := append([]byte("[laboratory]:2222 "), publicKey...)
	if err := docker.WriteFile(ctx, owner, "known_hosts", mismatched); err != nil {
		t.Fatal(err)
	}
	report = executor.RunPlan(ctx, container, plan)
	if report.Status != "failed" || !strings.Contains(output.String(), "REMOTE HOST IDENTIFICATION HAS CHANGED") ||
		!strings.Contains(output.String(), "Verify the new fingerprint through a trusted channel") {
		t.Fatalf("Ansible host key mismatch was not explained: %s\n%s", report.Status, output.String())
	}
	if strings.Contains(output.String(), strings.TrimSpace(string(privateKey))) {
		t.Fatal("Ansible output exposed the disposable file secret")
	}
	renamed, err := container.Execute(ctx, runctx.Exec{Argv: []string{"mv", "/usr/bin/ssh", "/usr/bin/ssh.fixture"}})
	if err != nil || renamed.ExitCode != 0 {
		t.Fatalf("remove SSH from the disposable image: %v %s", err, renamed.Stderr)
	}
	output.Reset()
	report = executor.RunPlan(ctx, container, plan)
	if report.Status != "failed" || !strings.Contains(output.String(), "Use an execution image containing OpenSSH client") {
		t.Fatalf("missing SSH client was not explained: %s\n%s", report.Status, output.String())
	}
}
