package modules

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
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
	ran, err := call.execute(ctx, call.Context, runctx.Exec{
		Argv: []string{"ansible-inventory", "-i", text(call.Inputs, "inventory"), "--list"},
		Dir:  call.Workdir, Env: commandEnv(call, explicitInventoryEnv()),
	}, false)
	result, err := cliResult(call, ran, err)
	diagnostics := ""
	if call.ExecuteLogged == nil {
		diagnostics = mask(string(ran.Stderr), call.Secrets)
	}
	result.Logs = diagnostics
	if err != nil {
		return result, err
	}
	summary, hosts, err := inventorySummary(ran.Stdout)
	if err != nil {
		return result, fail("inventory", "inventory", "Ansible did not return valid inventory JSON.")
	}
	// Host variables and credentials stay out of the job log. Counts are enough.
	result.Logs = summary + diagnostics
	if hosts == 0 {
		return result, fail("inventory", "no_hosts", "Ansible inventory contains no hosts. Check the inventory source and its configuration.")
	}
	return result, nil
}

// inventorySummary counts hosts per group. It does not return host names or variables.
func inventorySummary(raw []byte) (string, int, error) {
	var groups map[string]json.RawMessage
	if err := json.Unmarshal(raw, &groups); err != nil {
		return "", 0, err
	}
	names := make([]string, 0, len(groups))
	for name := range groups {
		if name != "_meta" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	var lines []string
	hosts := 0
	for _, name := range names {
		var group struct {
			Hosts []string `json:"hosts"`
		}
		if json.Unmarshal(groups[name], &group) != nil || len(group.Hosts) == 0 {
			continue
		}
		hosts += len(group.Hosts)
		lines = append(lines, fmt.Sprintf("%s: %d", name, len(group.Hosts)))
	}
	if len(lines) == 0 {
		return "inventory hosts: 0\n", 0, nil
	}
	return "inventory hosts: " + strings.Join(lines, ", ") + "\n", hosts, nil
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
	if err := requirePlayHosts(ran.Stdout, text(call.Inputs, "require_hosts")); err != nil {
		return probe, err
	}
	if _, configured := call.Env["PYTHONUNBUFFERED"]; !configured {
		env["PYTHONUNBUFFERED"] = "1"
	}
	result, err := cliCaptured(ctx, call, argv, nil, env)
	hint := ""
	if err != nil {
		hint = ansibleSSHHint(result.Logs)
	}
	if call.ExecuteLogged != nil {
		result.Logs = ""
	}
	if hint != "" {
		result.Logs += "\nFlow: " + hint + "\n"
	}
	return result, err
}

// requirePlayHosts applies the host check. "any" accepts a playbook when one play
// has targets, which keeps an intentionally skipped play. "all" rejects a play
// with zero targets so a deployment does not report success after applying only
// part of the playbook. The playbook resolves dynamic inventory again.
func requirePlayHosts(output []byte, mode string) error {
	counts := ansibleHostCount.FindAllSubmatch(output, -1)
	if len(counts) == 0 {
		return fail("playbook", "inventory", "Could not read the target host list from ansible-playbook --list-hosts.")
	}
	if mode == "" {
		mode = "any"
	}
	nonempty := 0
	for _, match := range counts {
		if string(match[1]) != "0" {
			nonempty++
		}
	}
	switch mode {
	case "any":
		if nonempty == 0 {
			return fail("playbook", "no_hosts", "Ansible playbook matched no hosts. Check the inventory, play host patterns and limit.")
		}
		return nil
	case "all":
		if nonempty != len(counts) {
			return fail("playbook", "empty_play", "Ansible playbook has a play with no matching hosts. Use require_hosts any when an empty play is intentional.")
		}
		return nil
	default:
		return fail("require_hosts", "enum", "require_hosts must be any or all.")
	}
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
