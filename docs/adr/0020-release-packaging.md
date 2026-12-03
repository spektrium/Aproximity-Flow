# ADR 0020 — Release packaging

Status: accepted.

## Context

The runner is `aproximity-runner`. Its identity file is `/etc/aflow/runner.json` and its state directory is `/var/lib/aflow`. Enrollment, the execution journal, and the log spool already use that layout. ADR 0016 keeps distribution as instance configuration and signs release manifests with ed25519. Channels already include `stable` and `beta`.

The product needs a local release build, production images, a Debian package, and installation text that comes from that configuration. A second runner binary or a second state format would split identity.

## Decision

- The source tree, `make` on a build machine, artifact publication, and production deployment stay separate. Production Compose files reference images. Only `deploy/development/compose.yaml` and `deploy/runner/compose.dev.yaml` build from source.
- Version, revision, and channel are link-time values in `internal/platform/buildinfo`. `latest` is not a release version and is not a manifest channel.
- `beta` remains valid. `testing` is an additional channel. Both are accepted by the server.
- The Debian package installs `/usr/bin/aproximity-runner` and a systemd unit that reads the existing identity path. `/etc/aproximity-runner/runner.json.example` is documentation and is not the live identity. The package account remains `aflow`, because that account already owns `/var/lib/aflow`.
- The unit has `ConditionPathExists=/etc/aflow/runner.json`, so it does not restart before registration. `postinst` does not enroll and does not enable the unit.
- `apt remove` keeps the identity and journal. `apt purge` removes them only when `execution.json` and log spool files are absent. The package does not prune Docker.
- An upgrade stops the unit with SIGTERM. The process drains for up to 60 seconds and then exits. The journal stays, and the next process reconciles it. Maintainer scripts do not wait for a job. Automatic fleet updates are not added.
- `register` remains `enroll`. A repeated enroll keeps the existing identity unless `--force` is set. The CLI cannot set protected or trusted status. `drain` and `resume` write a local request that the running process reports on heartbeat. They do not call the administrator API.
- Release objects live under `releases/<version>/`. That directory is not overwritten. `stable/manifest.json`, `beta/manifest.json`, and `testing/manifest.json` are channel pointers.
- A checksum file is published with the manifest. The server still requires the ed25519 signature. The private key is not packaged.
- The checkout helper image defaults to `alpine:3.22` and can be replaced with `AFLOW_CHECKOUT_IMAGE`. The runner image runs as root because it opens the host Docker socket. Rootless Docker is not claimed.
- Job workspaces are Docker volumes. `/var/lib/aflow/workspaces` is local scratch, not the job mount.
- Distribution fetches still dial the configured host directly and reject metadata addresses. Runner-to-server traffic uses `HTTP_PROXY` and `HTTPS_PROXY`.

## Consequences

Production `AFLOW_ENV=production` still rejects `sslmode=disable`. A bundled PostgreSQL image does not speak TLS until certificates are mounted. The external Compose file is the path for a database that already has TLS.

Image builds require Docker. This environment did not provide it, so image publication is not claimed as tested. Package installation on a clean virtual machine was not run. `dpkg-deb` inspection of the built package is the local check.
