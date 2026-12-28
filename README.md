<img src="docs/assets/branding/logo.svg" width="70" alt="Aproximity Flow">

# Aproximity Flow

[![CI](https://github.com/spektrium/Aproximity-Flow/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/spektrium/Aproximity-Flow/actions/workflows/ci.yml)
[![Documentation](https://github.com/spektrium/Aproximity-Flow/actions/workflows/docs.yml/badge.svg?branch=main)](https://github.com/spektrium/Aproximity-Flow/actions/workflows/docs.yml)
[![License: AGPL-3.0-only](https://img.shields.io/badge/License-AGPL--3.0--only-blue.svg)](LICENSE)
[![Release](https://img.shields.io/github/v/release/spektrium/Aproximity-Flow?display_name=tag)](https://github.com/spektrium/Aproximity-Flow/releases)

A self-hosted CI/CD platform for running builds and infrastructure changes on your own workers. Follow a job from its Git revision through the dependency graph, live logs and deployment approval.

**Active development.** The newest published stable release is [v0.4.0](https://github.com/spektrium/Aproximity-Flow/releases/tag/v0.4.0). This branch prepares 0.4.5 and requires PostgreSQL schema 36. Tag presence, a draft release, or a build-only rehearsal does not confirm a public distribution. Evaluate on isolated infrastructure. Production readiness is not claimed. Install a published version by its exact tag or by the digest in `release-manifest.json`. Do not use `latest` as the installation you keep. The GitHub integrity manifest is not the signed private Distribution channel.

[Quick start](#quick-start) · [Product tour](docs/portal/tour.md) · [Documentation](docs/index.md) · [Releases](https://github.com/spektrium/Aproximity-Flow/releases) · [Issues](https://github.com/spektrium/Aproximity-Flow/issues) · [Русский](docs/README.ru.md)

![A package job running before a regional matrix and deployment approval](docs/assets/screenshots/pipeline.png)

## What you can run

- Connect GitHub, Forgejo and Gitea. Use webhooks, tags, protected refs and system variables.
- Define dependencies, matrices, manual jobs, concurrency groups and environment approvals in [versioned pipelines](docs/pipeline/capability-matrix.md). Versions 1, 2 and 3 have different capabilities.
- Route work by runner scope, labels and capabilities. Inspect queue reasons and stream logs. Use Docker, SSH, Ansible, Terraform and OpenTofu with the required tools and permissions.
- Scope protected variables and file secrets. Keep build artifacts, private job data, project storage and managed infrastructure state separate. See [storage boundaries](docs/unified-storage.md) for local and S3-compatible backends.

![The review environment waiting for an approval](docs/assets/screenshots/approval.png)

## Architecture

```mermaid
flowchart LR
  Git[Git providers] -->|Webhooks| Server[Go server and scheduler]
  UI[Vue web UI] <--> Server
  Server <--> PG[(PostgreSQL)]
  Server <--> Store[Artifacts and managed state]
  Runner[Runner] <-->|HTTPS leases and logs| Server
  Runner --> Docker[Job containers]
  Runner --> Targets[Deployment targets]
```

The server hosts the UI and keeps the queue in PostgreSQL. Workers initiate connections. [Architecture and trust boundaries](docs/architecture.md)

## Quick start

For a local evaluation, use a disposable Linux host with Docker Engine and Compose v2. The development stack publishes ports 8080 and 5432 with development credentials. Keep it isolated.

```sh
git clone https://github.com/spektrium/Aproximity-Flow.git
cd Aproximity-Flow
export AFLOW_BOOTSTRAP_TOKEN="$(openssl rand -hex 32)"
export AFLOW_CREDENTIAL_KEY="$(openssl rand -base64 32)"
docker compose -f deployments/compose/compose.yaml up --build -d
curl --retry 30 --retry-connrefused --retry-delay 2 -fsS http://127.0.0.1:8080/readyz
```

1. Open [/setup](http://127.0.0.1:8080/setup). Enter the bootstrap value from your private shell and create the administrator. Sign in and add a project. Bootstrap creates the `Default` organization when none exists yet. Daily work does not ask you to pick an organization.
2. Create a runner in the organization. After a DEB install run `sudo aproximity-runner` for interactive setup, or pipe the token to `aproximity-runner enroll --token-stdin`. Docker keeps identity in the `runner-config` volume and does not register again on restart. See the [CLI](docs/runners/cli.md), [Docker](docs/installation/runner-docker.md) and [DEB](docs/installation/runner-deb.md) notes. Use an address reachable from the worker. Plain HTTP requires explicit acceptance on an isolated development network.
3. Once the runner is online, create a pipeline in the project, save this YAML and run it manually. No Git integration or secret is needed.

```yaml
version: 3
name: First run
on:
  manual: true
jobs:
  hello:
    image: alpine:3.22
    steps:
      - run: echo "Hello from Aproximity Flow"
```

Open **hello** and check its log for the greeting. [More examples](examples/README.md) · [Queue troubleshooting](docs/portal/troubleshooting.md)

After the first public release lists `compose.yml`, `env.example` and checksums, switch this quick start to those downloaded files. Set `AFLOW_SERVER_VERSION` to that version, or set `AFLOW_SERVER_REFERENCE` to `image@sha256:…`. Do not use `latest` as the installation you keep. Until that release exists, the source build above is the path that can be followed.

## Installation and operations

- [Public release installation](docs/installation/public.md) describes the planned source-free path with Compose, PostgreSQL TLS, a reverse proxy and a separate worker. Use versioned images or digests.
- [Build from source](docs/development/local-build.md) with Go 1.27.5, Node 24 and npm. Run `make web-install` then `make check build`. The binaries are in `bin/`.
- **Platforms** Linux amd64 is the local evaluation target. Linux arm64 packages are cross-built. Native runtime acceptance is pending. [Upgrade](docs/upgrades/server.md) · [Back up and restore](docs/administration/backup-restore.md)
- **Security** The Docker daemon grants control of its host. Separate workers by trust level. Restrict secrets to trusted jobs and keep backups of encryption keys. Review the [security model](docs/security.md) and [known limitations](KNOWN_LIMITATIONS.md), including network isolation and single-instance operation.

## Project

[Roadmap](ROADMAP.md) · [Changelog](CHANGELOG.md) · [Contributing](CONTRIBUTING.md) · [Support](SUPPORT.md) · [Report a vulnerability privately](SECURITY.md)

**License:** [AGPL-3.0-only](LICENSE). You may use, modify and run the program, including commercially. A modified version that users access over a network must offer those users the corresponding source of that version. Forks and unofficial builds must not present themselves as official releases. See [TRADEMARKS.md](TRADEMARKS.md) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## Workspace access

This branch requires PostgreSQL schema 36. Review [groups, role inheritance and upgrade limits](docs/administration/hierarchical-access.md) before testing the optional hierarchy. Organization managers who operate runners also need platform administration rights. A first install does not need a new tenant or a private artifact registry: bootstrap creates `Default` only when no organization exists, then you create or import a project and register a runner.
