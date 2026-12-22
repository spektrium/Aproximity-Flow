package main

import (
	"fmt"
	"io"
	"strings"
)

const globalHelp = `Aproximity Flow Runner

The runner opens outbound connections to the server and executes leased jobs with Docker.
Jobs use bridge networking unless AFLOW_JOB_NETWORK=none. AFLOW_DOCKER_SOCKET is mounted
only into jobs that the server grants on a trusted runner.

Usage:
  aproximity-runner
  aproximity-runner <command> [options]
  aproximity-runner help [command]
  aproximity-runner enroll --server URL --token-stdin
  aproximity-runner run

Commands:
  register      Register this host with a server
  enroll        Compatibility alias for register
  run           Run the runner in the foreground
  status        Show local identity and drain state
  doctor        Run read-only diagnostics (alias: verify)
  config        Show the configuration path or a masked configuration
  service       Install or control the systemd unit
  logs          Show recent service or local runner logs
  unregister    Revoke this runner credential on the server
  drain         Stop taking new jobs
  resume        Clear a local drain request
  update        Replace or roll back the runner binary
  health        Liveness or readiness probe for containers
  version       Print version and build metadata
  help          Show help for a command

Global options:
  --config PATH              Identity file. Default: AFLOW_RUNNER_CONFIG, then
                             /etc/aflow/runner.json. An unprivileged process
                             outside systemd may use ./runner.json
  --data-dir DIR             State directory. Default: AFLOW_RUNNER_DATA_DIR, then
                             the saved configuration, then /var/lib/aflow for the
                             packaged config, otherwise <config>.data
  --ca-file FILE             Extra CA bundle for HTTPS
  --allow-insecure-http      Permit cleartext HTTP
  --json                     Machine-readable output where supported
  -h, --help                 Show help
  --version                  Print the version

Environment:
  AFLOW_RUNNER_CONFIG, AFLOW_RUNNER_DATA_DIR, AFLOW_RUNNER_CA_FILE,
  AFLOW_RUNNER_ALLOW_HTTP, AFLOW_RUNNER_SERVER, AFLOW_RUNNER_ENROLLMENT_TOKEN,
  AFLOW_RUNNER_TOKEN_FILE, AFLOW_RUNNER_LOG_LEVEL, AFLOW_RUNNER_NO_COLOR,
  AFLOW_RUNNER_ASCII, NO_COLOR, TERM

Configuration:
  Packaged identity: /etc/aflow/runner.json mode 0600
  Packaged state:    /var/lib/aflow mode 0700
  Flags override environment, then the saved configuration, then defaults.

Without arguments on a terminal the runner starts setup when it is not registered,
or prints status when an identity already exists. Without a terminal it never prompts.

Examples:
  aproximity-runner
  aproximity-runner register
  printf '%s' "$TOKEN" | aproximity-runner enroll --server https://flow.example --token-stdin
  aproximity-runner doctor --json
  aproximity-runner run

Rights: registration writes the identity file. The packaged service runs as aflow.
Interactive setup needs a Linux terminal. Automation must not wait for a prompt.

Exit codes: 0 success, 1 operation or diagnostic failure, 2 invalid arguments.
`

func commandHelp(name string) string {
	switch name {
	case "register", "enroll":
		return `aproximity-runner register — register this host

The server assigns the runner name, tags, executor, concurrency and protection.
This command does not change those values.

Usage:
  aproximity-runner register
  aproximity-runner register --server URL --token-stdin --config PATH
  aproximity-runner enroll --server URL --token-stdin --config PATH
  aproximity-runner enroll --server URL --token-file FILE --config PATH

Interactive registration runs on a Linux terminal when --server is omitted.
The enrollment token is hidden. Name, tags and protection are not requested
because the server already stored them with the token.

Options:
  --server URL               Server origin
  --token-stdin              Read the enrollment token from standard input
  --token-file FILE          Read the enrollment token from a private file
  --token TOKEN              Compatibility only. The token can leak into shell history
  --force                    Replace an existing identity
  --config PATH              Identity file to write
  --data-dir DIR             State directory
  --ca-file FILE             Extra CA bundle
  --allow-insecure-http      Permit cleartext HTTP
  --json                     Print the assigned identity without secrets

Environment:
  AFLOW_RUNNER_SERVER, AFLOW_RUNNER_ENROLLMENT_TOKEN, AFLOW_RUNNER_TOKEN_FILE

A repeated registration keeps the existing identity unless --force is set.
If the server accepts the token and the local write fails, retry the same
command with the same token. enrollment.json reuses the registration request
and does not create a second runner. When the data directory is writable, the
credential is also saved as runner.recovered.json.

register with AFLOW_RUNNER_SERVER and a token source is non-interactive.
Without a terminal, register needs --server and --token-stdin or --token-file.

Examples:
  aproximity-runner register
  aproximity-runner register --server https://flow.example --token-file /run/secrets/enroll
  printf '%s' "$TOKEN" | aproximity-runner enroll --server https://flow.example --token-stdin

Required rights: write access to the configuration and data directory.
Default identity: /etc/aflow/runner.json when that directory is writable.
`
	case "run":
		return `aproximity-runner run — execute leased jobs

Usage:
  aproximity-runner run [--config PATH] [--data-dir DIR]

The process heartbeats, acquires one job at a time, streams logs and reports
the result. SIGTERM and SIGINT drain for up to 60 seconds.

Requires a registered configuration and access to the Docker daemon.
Without --config the packaged identity /etc/aflow/runner.json is used.
This command never prompts. It is the foreground process used by systemd
and the Docker entrypoint.
`
	case "status":
		return `aproximity-runner status — show local runner state

Usage:
  aproximity-runner status [--config PATH] [--json]

Prints version, runner id, server, drain, busy and unknown-assignment flags.
The credential is never printed. An unknown assignment stays on disk until
an operator inspects the job; the runner does not retry it.
`
	case "doctor", "verify":
		return `aproximity-runner doctor — read-only diagnostics

Usage:
  aproximity-runner doctor [--config PATH] [--json]
  aproximity-runner verify [--config PATH]

Each check reports PASS, WARN, FAIL or SKIP, including Docker API compatibility
and clock skew against the server. Doctor does not register the
runner, start jobs, send a heartbeat, or change configuration.

Exit codes: 0 no FAIL, 1 one or more FAIL, 2 invalid arguments.
JSON output contains no ANSI sequences and no secrets.
Example: aproximity-runner doctor --json
`
	case "config":
		return `aproximity-runner config — inspect local configuration

Usage:
  aproximity-runner config
  aproximity-runner config show [--config PATH] [--json]
  aproximity-runner config path [--config PATH]

show masks the runner credential. path prints the resolved identity file.
`
	case "service":
		return `aproximity-runner service — systemd wrappers

Usage:
  aproximity-runner service install [--root DIR] [--print]
  aproximity-runner service start|stop|restart|status|uninstall [--print]

These commands wrap systemctl. They do not replace systemd.
install does not register a runner and does not enable the unit.
A Debian package keeps /usr/bin/aproximity-runner and the packaged unit.
A standalone binary is installed to /usr/local/bin with a unit in /etc/systemd/system.
The interactive wizard enables and starts the unit after the operator agrees.
`
	case "logs":
		return `aproximity-runner logs — recent runner logs

Usage:
  aproximity-runner logs [--lines N]

Uses journalctl for the packaged unit when it is available and --config is omitted.
--config reads that runner's local log spool. Invalid arguments are rejected.
Secret values are not printed.
`
	case "unregister":
		return `aproximity-runner unregister — revoke the runner credential

Usage:
  aproximity-runner unregister [--config PATH]

The server rejects unregister while a job lease is active. The local
configuration file is kept so the operator can inspect or delete it.
`
	case "drain":
		return `aproximity-runner drain — stop taking new jobs

Usage:
  aproximity-runner drain [--config PATH]

Writes a local drain request. The running process reports it on the next
heartbeat. Server-side drain remains an administrator action.
`
	case "resume":
		return `aproximity-runner resume — clear a local drain request

Usage:
  aproximity-runner resume [--config PATH]
`
	case "update":
		return `aproximity-runner update — replace the runner binary

Usage:
  aproximity-runner update --file FILE --sha256 HEX [--target PATH] [--wait]
  aproximity-runner update --config PATH --public-key FILE [--target PATH] [--wait]
  aproximity-runner update --rollback --target PATH

A local file is accepted only when its SHA-256 matches the digest the operator
supplies. A server download is accepted only after the release manifest
signature and the artifact digest are verified. The command does not call a
package manager, restart the service, or create a new identity. Prefer apt for
a DEB install and a new image for Docker.
`
	case "health":
		return `aproximity-runner health — container probe

Usage:
  aproximity-runner health [--live|--ready] [--config PATH]

--live succeeds when the runner process holds its lock, the configuration is
readable, and Docker responds. A temporary server outage does not fail liveness.
--ready also requires a registered identity, server connectivity, and a
compatible protocol. The error text distinguishes those failures.
`
	case "version":
		return `aproximity-runner version — build metadata

Usage:
  aproximity-runner version [--json]
  aproximity-runner --version
`
	case "help":
		return globalHelp
	default:
		return ""
	}
}

func writeHelp(out io.Writer, command string) int {
	if command == "" {
		_, _ = io.WriteString(out, globalHelp)
		return 0
	}
	text := commandHelp(command)
	if text == "" {
		fmt.Fprintf(out, "unknown command %q\n\n", command)
		_, _ = io.WriteString(out, globalHelp)
		return 2
	}
	_, _ = io.WriteString(out, text)
	if !strings.HasSuffix(text, "\n") {
		fmt.Fprintln(out)
	}
	return 0
}
