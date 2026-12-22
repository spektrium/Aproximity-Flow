# Known limitations

- One protocol 2 process runs one job. The server rejects runner concurrency other than 1. Scale with separate runner instances that have distinct identity, configuration, and data directories.
- Exactly-once execution is not guaranteed. A lost lease leaves the job `unknown`. The runner does not retry it. An operator confirms the external outcome before a retry.
- If the runner process is down, the job container can keep running until that runner starts again or an operator stops the container labeled for the attempt. The server cannot reach Docker on the runner host.
- Package purge during a job keeps identity when execution state remains, and it can leave the labeled job container and workspace volume until the same runner starts again or an operator removes them. `doctor` warns about those leftovers.
- The runner needs Docker. Access to the Docker socket is host-level privilege. Ordinary jobs do not receive the socket.
- HTTP is refused unless both the runner and the server explicitly allow it.
- Interactive registration is Linux TTY only. Other platforms use `--token-stdin`.
- Doctor does not send a heartbeat. Last-seen is observed after `run`.
- A package upgrade stops the unit and starts it again only when it was active before the upgrade. An enabled unit that an operator stopped stays stopped. A job that is still running is interrupted by the unit stop.
- The interactive wizard enables and starts the service only for `/etc/aflow/runner.json` and `/var/lib/aflow`. A custom config path can be registered for foreground use, and the packaged unit does not read that path.
- `update` refuses to replace `/usr/bin/aproximity-runner`. A Debian install is upgraded with apt.
- Purge keeps identity when execution state or spool logs remain.
- This agent VM has PID 1 `tini` and no `/dev/kvm`. A privileged systemd guest is not a guest OS reboot. The reboot harness is `reboot-acceptance-harness.md`.
- The GitHub `ubuntu-24.04-arm` rehearsal installed the arm64 DEB and passed the registered service check. A separate hardware install outside that runner was not executed.
- Infisical Cloud US and EU were not run. Self-hosted Infisical was exercised.
- `update` replaces a local binary only after a supplied SHA-256 or a signed distribution download. It does not call apt or replace a Docker image.
- Help text is not reflowed to the terminal width. A narrow terminal wraps the lines.
- Release 0.4.0 is not tagged or published by this work.
