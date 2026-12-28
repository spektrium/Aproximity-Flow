# Install a public release

The published stable release is [v0.4.0](https://github.com/spektrium/Aproximity-Flow/releases/tag/v0.4.0). Use only a [release](https://github.com/spektrium/Aproximity-Flow/releases) that lists the files below and whose GHCR packages are public. Do not invent a `v0.4.5` download until that tag is published. Historical empty releases `v0.3.3`, `v0.3.5` and `v0.3.6`, and the draft `v0.3.7`, are not install sources. For a source build see [local build](../development/local-build.md).

When no private Distribution is configured, the New runner wizard reads the official GitHub catalog for install metadata. That catalog is not a signed JFrog manifest and it is not an automatic updater. Checksums detect corruption. They do not prove who published the file. Where GitHub artifact attestations exist, verify a downloaded asset with `gh attestation verify <asset> --repo spektrium/Aproximity-Flow`. The GitHub CLI is optional for a DEB install. An air-gapped instance can set `AFLOW_PUBLIC_RUNNER_CATALOG=off` and install from a trusted local copy.

Published image names, when a release exists:

- `ghcr.io/spektrium/aproximity-flow/server:<version>`
- `ghcr.io/spektrium/aproximity-flow/runner:<version>`
- `ghcr.io/spektrium/aproximity-flow/docs:<version>` is an optional self-hosted copy of the documentation. GitHub Pages remains the public portal.

Pin the exact version or the index digest from `release-manifest.json`. `latest`, a major tag and a major.minor tag move only after a newer stable release and are not the production reference.

```sh
docker pull ghcr.io/spektrium/aproximity-flow/server:<version>
docker pull ghcr.io/spektrium/aproximity-flow/server@sha256:<digest>
```

Replace `<version>` and `<digest>` from the release you reviewed. A package that is still private cannot be pulled anonymously. Do not treat a failed anonymous pull as a successful public install.

The release is AGPL-3.0-only. `aproximity-flow-<version>-source.tar.gz` is the corresponding source of that version, including the build scripts. Checksums show that a download was not corrupted. They do not prove who published the file. A modified server that people use over the network must set `AFLOW_SOURCE_URL` to the source of that modified version. The sign-in page and System status show the link.

## Server

Use an isolated Linux host with Docker Engine, Compose v2, OpenSSL and an HTTPS reverse proxy. The commands below assume rootful Docker without user namespace remapping. Download all assets for one version into an empty directory. Review the release notes, check the tag and compare the manifest commit to GitHub. Checksums detect corruption. They do not authenticate the publisher.

```bash
sha256sum --strict -c SHA256SUMS
umask 077
cp env.example .env
mkdir postgres-tls
openssl req -x509 -newkey rsa:3072 -nodes -days 365 -subj /CN=postgres \
  -addext subjectAltName=DNS:postgres -keyout postgres-tls/server.key -out postgres-tls/server.crt
docker pull postgres:18.7
sudo chown -R "$(docker run --rm --entrypoint id postgres:18.7 -u postgres)" postgres-tls
```

In `.env` keep the supplied version. Set `AFLOW_PUBLIC_URL` to your HTTPS origin. Generate independent random values for `POSTGRES_PASSWORD` and `AFLOW_BOOTSTRAP_TOKEN` with `openssl rand -hex 32`. Substitute the same hex password in `AFLOW_DATABASE_URL=postgres://flow:PASSWORD@postgres:5432/flow?sslmode=require`. Generate separate `AFLOW_CREDENTIAL_KEY` and `AFLOW_STATE_ENCRYPTION_KEY` values with `openssl rand -base64 32`. Back up these keys securely. Keep them unchanged during upgrades. Remove the runner line on the server. Keep database traffic isolated. For certificate verification and external PostgreSQL see [TLS configuration](server-docker.md).

```sh
docker compose -f compose.yml config --quiet
docker compose -f compose.yml pull
docker compose -f compose.yml up -d --wait
curl -fsS http://127.0.0.1:8080/readyz
```

Route HTTPS to the loopback listener using the [proxy guide](../operations/reverse-proxy.md). Limit trusted proxies to the proxy peer. Open `/setup` through HTTPS, enter the bootstrap token, create the administrator and sign in. Clear the bootstrap token and repeat the up command. Bootstrap creates the default organization when none exists. Create a project and a runner there. If more than one organization is available, choose the scope explicitly before creating the project.

## Runner

On a separate trusted Linux worker download the matching Compose file and template. Create a fresh `.env` containing **only** the pinned AFLOW_RUNNER_IMAGE line. The Docker socket gives the runner host-level control. Keep untrusted jobs on separate workers. Register once with the temporary token from the wizard.

```bash
docker compose -f compose.runner.yml pull
read -rsp 'Enrollment token ' TOKEN
printf '%s' "$TOKEN" | docker compose -f compose.runner.yml run --rm -T runner register \
  --server https://flow.example --token-stdin --config /etc/aflow/runner.json --data-dir /var/lib/aflow/state
unset TOKEN
docker compose -f compose.runner.yml up -d
```

Replace the example URL. Alternatively install Docker and run `sudo apt install ./aproximity-runner_<version>_amd64.deb` or the `arm64` package using the downloaded filename. Package installation does not register the runner and does not ask for a token. On a terminal, run `sudo aproximity-runner` to start interactive registration, or use `aproximity-runner enroll --token-stdin` for automation. The Flow CLI archives are `flow_<version>_linux_amd64.tar.gz` and `flow_<version>_linux_arm64.tar.gz`. Each contains `flow`, `LICENSE` and `THIRD_PARTY_NOTICES.md`. `flow version`, `flow --version` and `flow version --json` print the same version, full commit and channel. Follow [registration and service setup](runner-registration.md) and the [runner CLI](../runners/cli.en.md). Remove preserves identity. Purge can delete identity and local state, except when the package detects execution data or pending logs. Revoke the runner before decommissioning.

Wait for the heartbeat. Save the [first recipe](../portal/recipes.md#minimum), run it manually and inspect the hello job log. Use the [artifact recipe](../portal/recipes.md#artifacts) to verify downloads. For pushes, [connect Git](../integrations/git.md), import the repository, configure a webhook and verify its delivery.

## Upgrade or stop

Drain work and take a [consistent backup](../administration/backup-restore.md). Review [migrations](../upgrades/server.md). Keep the project names, volumes, credentials and keys. Replace the Compose files and pinned image values, pull and repeat the startup checks. For digest pinning set AFLOW_SERVER_REFERENCE and AFLOW_RUNNER_IMAGE to the full names with `@sha256:…` from the manifest. Keep AFLOW_SERVER_VERSION set. Restore matching data and keys before rolling back an incompatible schema. Use the corresponding Compose file with `down` to stop without deleting persistent volumes.
