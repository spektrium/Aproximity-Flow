package modules

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"aproximity.dev/flow/internal/runctx"
)

func missingAnsibleExecutable(bin string) error {
	image := "Use an execution image containing the required Ansible tool."
	if bin == "ssh" {
		image = "Use an execution image containing OpenSSH client."
	}
	return fail("uses", "executable", fmt.Sprintf("Ansible execution cannot start: required executable '%s' was not found. %s", bin, image))
}

func ansibleInventory(ctx context.Context, call Call) (Result, error) {
	ran, err := call.Context.Execute(ctx, runctx.Exec{
		Argv: []string{"ansible-inventory", "-i", text(call.Inputs, "inventory"), "--list"},
		Dir:  call.Workdir, Env: commandEnv(call, explicitInventoryEnv()),
	})
	result, err := cliResult(call, ran, err)
	if err != nil {
		return result, err
	}
	var groups map[string]struct {
		Hosts []string `json:"hosts"`
	}
	if err := json.Unmarshal(ran.Stdout, &groups); err != nil {
		return result, fail("inventory", "inventory", "Ansible did not return valid inventory JSON.")
	}
	for name, group := range groups {
		if name != "_meta" && len(group.Hosts) != 0 {
			return result, nil
		}
	}
	return result, fail("inventory", "no_hosts", "Ansible inventory contains no hosts. Check the inventory source and its configuration.")
}

func explicitInventoryEnv() map[string]string {
	return map[string]string{
		"ANSIBLE_INVENTORY_ANY_UNPARSED_IS_FAILED": "True",
		"ANSIBLE_INVENTORY_UNPARSED_IS_FAILED":     "True",
	}
}

var ansibleHostCount = regexp.MustCompile(`(?m)^\s+hosts \(([0-9]+)\):[\t ]*$`)

func ansiblePlaybook(ctx context.Context, call Call, argv []string, env map[string]string) (Result, error) {
	if text(call.Inputs, "inventory") != "" {
		for key, value := range explicitInventoryEnv() {
			env[key] = value
		}
	}
	probeEnv := commandEnv(call, env)
	probeEnv["ANSIBLE_NOCOLOR"], probeEnv["ANSIBLE_FORCE_COLOR"] = "True", "False"
	probeArgv := append(append([]string(nil), argv...), "--list-hosts")
	ran, err := call.Context.Execute(ctx, runctx.Exec{Argv: probeArgv, Dir: call.Workdir, Env: probeEnv})
	probe, err := cliResult(call, ran, err)
	if err != nil {
		return probe, err
	}
	counts := ansibleHostCount.FindAllSubmatch(ran.Stdout, -1)
	if len(counts) == 0 {
		return probe, fail("playbook", "inventory", "Could not read the target host list from ansible-playbook --list-hosts.")
	}
	for _, match := range counts {
		if string(match[1]) != "0" {
			result, err := cli(ctx, call, argv, nil, env)
			if err != nil {
				if hint := ansibleSSHHint(result.Logs); hint != "" {
					result.Logs += "\nFlow: " + hint + "\n"
				}
			}
			return result, err
		}
	}
	return probe, fail("playbook", "no_hosts", "Ansible playbook matched no hosts. Check the inventory, play host patterns and limit.")
}

func ansibleSSHHint(logs string) string {
	logs = strings.ToLower(logs)
	switch {
	case strings.Contains(logs, "remote host identification has changed"):
		return "SSH host key changed. Verify the new fingerprint through a trusted channel before updating known_hosts."
	case strings.Contains(logs, "host key verification failed"):
		return "SSH could not verify the host key. Check the trusted known_hosts entry for the exact hostname and port."
	case strings.Contains(logs, "unprotected private key file") || strings.Contains(logs, "permissions for") && strings.Contains(logs, "are too open"):
		return "SSH refused the private key permissions. Use a Flow file secret or restrict the key to its owner."
	case strings.Contains(logs, "load key") && (strings.Contains(logs, "invalid format") || strings.Contains(logs, "error in libcrypto")):
		return "SSH could not read the private key. Check its format and preserve the final newline."
	case strings.Contains(logs, "no such file or directory: b'ssh'") || strings.Contains(logs, "no such file or directory: 'ssh'"):
		return missingAnsibleExecutable("ssh").Error()
	case strings.Contains(logs, "permission denied ("):
		return "SSH authentication failed. Check the remote user and authorized public key."
	case strings.Contains(logs, "connect to host") && strings.Contains(logs, "connection refused"):
		return "SSH connection was refused. Check the host, port and sshd listener."
	case strings.Contains(logs, "connect to host") && strings.Contains(logs, "connection timed out"):
		return "SSH connection timed out. Check routing and firewall access from the execution image."
	}
	return ""
}
