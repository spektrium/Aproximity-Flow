# Reboot acceptance harness

This environment has no `/dev/kvm` and no `qemu-system-x86_64`. A privileged systemd container is not a guest OS reboot. The checks below are the acceptance procedure for a Debian or Ubuntu VM whose PID 1 is systemd.

Do not treat `docker restart` of a systemd container as this procedure.

## Preconditions

- VM with systemd as PID 1, Docker engine, and outbound access to the Flow server.
- Package `aproximity-runner_<version>_amd64.deb` or `arm64.deb` built from the commit under test.
- A registered runner identity and one pipeline that prints a unique marker.

## Procedure

1. Clean install: `sudo apt-get install ./aproximity-runner_<version>_<arch>.deb`. Confirm `/usr/bin/aproximity-runner version`, user `aflow`, and that the unit stays inactive until `/etc/aflow/runner.json` exists.
2. Interactive setup: `sudo aproximity-runner` on a TTY. Confirm the saved file is owned by `aflow`, mode `0600`, and the service can read it.
3. Non-interactive setup: `sudo aproximity-runner register --server URL --token-file FILE --config /etc/aflow/runner.json --data-dir /var/lib/aflow`.
4. `sudo systemctl enable --now aproximity-runner`. Confirm the runner is online.
5. Record `runner_id` and the SHA-256 of `/etc/aflow/runner.json`.
6. Launch the marker pipeline and wait for success.
7. Reboot the guest: `sudo reboot`. After SSH returns, confirm PID 1 is `systemd`, the unit is active, `runner_id` and the config checksum are unchanged, and a new marker pipeline succeeds.
8. Upgrade while idle: install the next package, confirm identity checksum unchanged, run a pipeline.
9. Upgrade during an active job: start a long job, install the next package, confirm the journal is kept and the job is not silently repeated.
10. `sudo apt-get remove aproximity-runner` keeps identity. Reinstall and confirm the same `runner_id`.
11. `sudo apt-get purge aproximity-runner` while idle removes identity only when no `execution.json` or spool remains.
12. Repeat purge during an active job and confirm credentials and the journal are not deleted out from under the attempt.

## Current result

BLOCKED on this agent VM: no KVM and no system emulator. The harness is ready for an external Debian or Ubuntu VM.
