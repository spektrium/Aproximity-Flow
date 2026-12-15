# Installation rehearsal

## Current result

Root `compose.yml` pulls `ghcr.io/spektrium/aproximity-flow/server` and requires `AFLOW_SERVER_VERSION`. `AFLOW_SERVER_REFERENCE` can pin `image@sha256:…`. PostgreSQL has no published port, a healthcheck, and a volume. The server has a readiness check and `restart: unless-stopped`. `POSTGRES_PASSWORD` and `AFLOW_DATABASE_URL` have no default password. `AFLOW_SOURCE_URL` is optional and empty in `env.example`. `compose.runner.yml` stays the runner file. Development Compose remains under `deploy/development/`.

`go test -count=1 -tags=integration -run TestUpgradeFromV031TagKeepsHistory ./tests/integration` passed against local PostgreSQL 16.16. The test applies the v0.3.1 migrations, then the later migrations, and restores a dump. This is not a PostgreSQL 18.7 run and not a native arm64 run. Docker is not installed here, so image build, Trivy, Compose `config`, smoke, DEB install and anonymous GHCR pull were **NOT RUN**. QEMU smoke is not native arm64 acceptance. Do not treat the production Compose file as a working public install until the images exist.

## Previous record



Local Linux amd64, rootless Docker, disposable PostgreSQL 18.7 and synthetic users. An isolated server running schema 30 served the production frontend. Browser checks exercised bootstrap, runner enrollment, pipeline history, approvals, logs, state and storage. The Docker smoke test used fresh Compose projects, generated PostgreSQL TLS, local images, temporary enrollment, a real Alpine job and verified the downloaded artifact contents. Its isolated runner link used HTTP. A first local runtime build inherited mode 0600 from the workspace and served 404. Copying readable production assets corrected that staging issue.

The full multi-stage Docker build exhausted local VFS space. The successful smoke used the actual final Dockerfile stages with locally compiled Go binaries and production web assets. This does not establish parity with the full multiarch builder. Debian bookworm installed the amd64 candidate, downgraded to a synthetic earlier package, upgraded, preserved identity and permissions, removed and purged. Both DEBs were unpacked and compared to their binaries. No native arm64 or systemd VM was used.

Targeted retries passed for Gitea, Forgejo with a warm image, Redis sidecars, Ansible, checkout with server restart, trusted Docker and the 0.3.1 upgrade with pg_dump and pg_restore. For rootless networking the Docker client proxy exclusions included the reachable fixture host, AFLOW_TEST_DOCKER_HOST selected that address and AFLOW_CHECKOUT_IMAGE selected Alpine with Git installed. No product behavior changed.

Repeat the [public guide](../../../docs/installation/public.md) from an empty directory on separate hosts after publication. Download without a token, verify all sums and image digests, pull anonymously, configure HTTPS, enroll, connect a real test Git provider, deliver a webhook, inspect logs and fetch an artifact. Rehearse key and data recovery, upgrade, removal and worker revocation. These steps remain open.
