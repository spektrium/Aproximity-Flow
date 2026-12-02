# ADR 0007 — runner agent

Status: accepted

## Context
The queue can lease a job, but nothing executes it. Phase 05 adds the outbound runner. Log streaming, the job screen, and Git provider sync stay later.

## Decision
- An organization admin creates an offline runner and a one-time enrollment token that expires in 15 minutes. The runner exchanges it for a credential. A second exchange is rejected. Revoke deletes the credential.
- Heartbeats keep the runner online and extend the credential for 24 hours. A missed heartbeat marks the runner offline and loses its leases. Pause, resume, and drain change whether it may take new work.
- A runner only receives jobs in its organization whose tags are covered by its tags and whose protected flag matches. Protected jobs do not run on unprotected runners.
- Protocol version is 1. Any other version is rejected.
- The runner long-polls acquire, confirms start, renews the lease, and runs Docker. The job container has no host mounts, no Docker socket, no network, and dropped capabilities. Checkout of an exact 40-character SHA happens in a separate container only for an http or https repository. Cancel, timeout, and exit remove the container and the volume.
- Installation is `aproximity-runner enroll` and `aproximity-runner run`, plus `deploy/runner` for a systemd unit, a Compose file, and a Dockerfile that copies the built binary. No registry image is assumed.

## Consequences
One rollback of migration `00005` removes enrollment and the execution columns. Schema phase stays `00`. Logs are still not stored. A lost runner does not retry the job.
