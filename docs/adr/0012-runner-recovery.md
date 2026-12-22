# ADR 0012 — Durable runner execution and recovery

Status: accepted

## Context

Infrastructure jobs may have irreversible or externally visible effects. A disconnection, expired lease or missing HTTP reply cannot establish that the job never performed them. Existing installations have runner credentials and leases already stored in PostgreSQL.

## Decision

- Retain the outbound HTTP control/execution planes. Persist request IDs and lease timestamps in PostgreSQL. Serialize transitions in pipeline, attempt and lease order. A lost lease closes the old attempt and leaves the job `unknown`.
- Introduce protocol 2 with unchanged routes and optional compatibility for protocol 1 identities. The runner persists its claim and launch intent before invoking Docker. A separate process session protects mutations and is taken over only after heartbeat timeout or release.
- Observe detached Docker containers using labels for server instance, runner, assignment and attempt. Save terminal outcome and exact pending log chunk before transmission. Cleanup always checks ownership and requires an acknowledged result.
- Atomically commit verified Git delivery records with their runs. Distinct Git integrations have separate delivery namespaces. Connections only turn signed `push` events into pipeline runs.

## Consequences

Recovery follows the original attempt until ownership expires or the result is acknowledged. When the server rejects the attempt as stale, the runner stops only the resources of that attempt, keeps `unknown-<attempt>.json`, and may accept a later job. It does not upload the local result and does not start the job again. If the runner process is gone, the job container can keep running until that runner starts again or an operator stops the container labeled for the attempt. The server marks the job `unknown` and does not start a replacement attempt. Unknown results require an explicit operator decision after consulting the external system. External deployment locks and exactly-once behavior remain outside the lease contract. Migrations 00011 and 00012 are additive on upgrade. Downgrade drops local-recovery associations in the server schema and requires drained runners and a tested backup.
