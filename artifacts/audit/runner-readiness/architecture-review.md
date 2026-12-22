# Architecture review — Runner Production Readiness

Base: `37ae0fc054687dbb08534a7b2a01560b61273c41`.

The runner stays a single Go process. Protocol 2, one leased job per process, session fencing, 120 second leases, durable `execution.json`, and server-side trust decisions were kept. This change does not add a second protocol, a second identity store, or a local service manager.

## What stayed

- Enrollment proof in `enrollment.json` recovers a lost local write without creating a second runner.
- Identity remains `/etc/aflow/runner.json` mode `0600`. State remains a private data directory.
- Docker jobs use named volumes `aflow-<attempt>` on the host daemon. The runner container does not bind its own filesystem into jobs.
- The Docker socket is mounted into the runner process only. Job containers receive it only through the trusted Compose file and a server grant.
- TLS verification stays on. HTTP requires `--allow-insecure-http` and `AFLOW_RUNNER_ALLOW_HTTP` on the server.
- Drain remains a local file reported on heartbeat. SIGTERM drains for up to 60 seconds.

## What changed

- CLI discovery, help, doctor statuses, `config`, `logs`, and container `health`.
- Docker entrypoint registers only when identity is absent and a token file is present.
- Packaged and `service install` units share the same hardening that still allows Docker socket access and the private state directories.
- UI install text uses `/etc/aflow/runner.json` and separates interactive DEB setup from unattended `enroll --token-stdin`.

## Why the architecture was not rewritten

The live recovery, fencing, and Infisical delivery paths already existed. The production gaps were operator lifecycle, diagnostics, packaging defaults, and documentation. Replacing the executor or the lease protocol was not required to close those gaps.
