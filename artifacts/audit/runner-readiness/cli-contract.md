# CLI contract

Binary: `aproximity-runner`.

## Commands

| Command | Role |
|---|---|
| *(no args)* | TTY: banner, then register or status. Non-TTY: status if configured, otherwise exit 2. Never starts `run`. |
| `register` / `enroll` | Registration. `register` without flags is interactive on a Linux TTY. Flags or `AFLOW_RUNNER_SERVER` plus a token source make `register` non-interactive. |
| `run` | Foreground execution. |
| `status` | Local identity and drain. No credential. |
| `doctor` / `verify` | Read-only PASS/WARN/FAIL/SKIP. Exit 1 on FAIL. Warns when a job container or workspace volume for this runner remains after the assignment ended. |
| `config show` / `config path` | Masked identity. Token is `********`. |
| `service` | Wrapper over systemd. `service status` prints `systemctl` output. |
| `logs` | journalctl or local spool names. |
| `unregister` | Revoke credential. Local file kept. |
| `drain` / `resume` | Local drain. |
| `update` | Replace or roll back the binary. |
| `health --live` / `--ready` | Container probes. Liveness ignores a temporary server outage. |
| `version` / `--version` | Build metadata. |
| `help` / `--help` / `-h` | Global or command help. |

## Configuration discovery

`--config`, then `AFLOW_RUNNER_CONFIG`, then `/etc/aflow/runner.json`. An unprivileged process outside systemd may use `./runner.json`. Root and a systemd unit do not load a working-directory file. A configuration symlink is rejected.

Packaged data directory is `/var/lib/aflow`. Compose uses `/var/lib/aflow/state`.

## Secrets

Preferred token sources: `--token-stdin`, `--token-file`, `AFLOW_RUNNER_TOKEN_FILE`. `--token` remains for compatibility and can leak into history and the process list.

## Exit codes

- `0` success, including `already_enrolled`
- `1` operation or doctor FAIL
- `2` invalid arguments, missing non-TTY configuration, or interrupted interactive registration

## Compatibility

Existing `enroll`, `verify`, `drain`, `resume`, `update`, flags, and environment variables remain. Systemd `ExecStart` still uses `run --config ... --data-dir ...`.
