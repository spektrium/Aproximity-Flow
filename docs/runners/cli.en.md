# Runner CLI

The binary is `aproximity-runner`. `register` and `enroll` are the same operation. `verify` is an alias of `doctor`.

## Start with no arguments

On a terminal with no configuration, the CLI prints the build version and offers registration. If an identity already exists, registration is not repeated. The CLI prints status and the next commands: `run`, `doctor`, and `status`.

Without a TTY the CLI never prompts. Missing configuration exits 2. Existing configuration prints `status`. The foreground process starts only with `run`.

`register` with no flags starts the wizard on a terminal. If `AFLOW_RUNNER_SERVER` and a token from `AFLOW_RUNNER_ENROLLMENT_TOKEN` or `AFLOW_RUNNER_TOKEN_FILE` are set, `register` enrolls without questions.

`NO_COLOR`, `TERM=dumb`, and redirected output disable ANSI. JSON output contains no decoration.

## Commands

| Command | Purpose |
|---|---|
| `register` / `enroll` | Registration |
| `run` | Foreground execution |
| `status` | Local state without secrets |
| `doctor` / `verify` | PASS/WARN/FAIL/SKIP diagnostics, including Docker API, clock skew, and leftover job containers or workspace volumes |
| `config show` / `config path` | Masked configuration and path |
| `service` | Wrapper over systemd |
| `logs` | journalctl or local spool names |
| `unregister` | Revoke the runner credential on the server |
| `drain` / `resume` | Local drain |
| `update` | Replace the binary |
| `health --live` / `--ready` | Liveness checks the runner process, config, and Docker. Readiness also checks registration, server connectivity, and protocol. |
| `version` | Build version |

`--config` is optional. The CLI reads `AFLOW_RUNNER_CONFIG`, then `/etc/aflow/runner.json`. An unprivileged process outside systemd may use `./runner.json`. Root and a systemd unit do not load a working-directory file. A configuration symlink is rejected.

Prefer `--token-stdin` or `--token-file` for the registration token. `--token` remains for compatibility and can leak into shell history and the process list.

Exit codes: 0 success, 1 operation failure or a doctor FAIL, 2 invalid arguments.

`doctor --json` prints the check array without ANSI and without secrets. Heartbeat is SKIP because doctor does not open a runner session.

If registration succeeds on the server and the local write fails, retry the same command with the same token. Do not create a second runner. A lost lease leaves the job `unknown`. A running or restarted runner stops that attempt's container, keeps `unknown-<attempt>.json`, and can take a later job. While the runner process is down, the container can keep running until the runner returns or an operator stops it. Retry requires an operator confirmation. One protocol 2 process runs one job; scale with separate runner instances.
