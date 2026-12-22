# Packaging review

## DEB

- Package `aproximity-runner`, architectures `amd64` and `arm64` were built.
- Depends on `adduser` and `ca-certificates`. Docker is not installed by the package.
- Binary `/usr/bin/aproximity-runner`. Unit `ConditionPathExists=/etc/aflow/runner.json`.
- `postinst` creates `aflow` and private directories. It does not enroll, enable, or prompt.
- After install the operator runs `sudo aproximity-runner`.
- Upgrade `0.0.1~dev` → `0.0.2~dev` kept `/etc/aflow/runner.json` checksum `c327c087cd870d824d48afb39f5d31e451c1671eecc7dc40bdf2d31f6589bfad`.
- Earlier cycle: `0.0.0-dev` → `0.0.1-dev` kept identity. `remove` kept config. `purge` removed idle identity and did not prune Docker.
- Native arm64 install: BLOCKED on this amd64 host. The arm64 package and binary were built.

## systemd

Packaged unit and `service install` now share `ProtectSystem=strict`, `ProtectHome=true`, `ReadWritePaths=/var/lib/aflow /etc/aflow`, `NoNewPrivileges`, `PrivateTmp`, `RestrictSUIDSGID`, `LockPersonality`.

`ExecStart` contains no token. Restart is `on-failure` with `RestartSec=10` and start limits.

The VM PID 1 is `tini`. Live systemd checks ran in a privileged Ubuntu 24.04 guest where PID 1 is systemd. `scripts/github/systemd-acceptance.sh` passed install, upgrade from `0.0.2~dev`, and purge with execution state kept. After registration the unit started, restarted, stopped, ran a job, and returned after `docker restart` of the guest. Host reboot was not executed. The arm64 package installed with `dpkg` inside a `linux/arm64` Debian container. That is not a native arm64 host.

`service install` now creates private directories and assigns them to `aflow`.

Docker group membership is host-level Docker access, not isolation from root.

## Docker

- Multi-stage image, Alpine 3.25, `docker-cli`, no privileged default.
- Entrypoint never re-registers an existing `/etc/aflow/runner.json`.
- First start can use `AFLOW_RUNNER_TOKEN_FILE` and `AFLOW_RUNNER_SERVER`.
- Volumes `runner-config` and `runner-state`.
- HEALTHCHECK uses `health --live`.
- Live checks: first registration, identity persistence across restart and recreate, job execution, host-visible `aflow-` volumes, graceful stop, unregistered container exit 2.

## Release dry-run

`make release VERSION=0.0.2-dev` built amd64/arm64 binaries and DEBs, SBOM, checksums, and an unsigned manifest. No tag was created and nothing was published. Multi-arch image manifest and GHCR publish were not executed.
