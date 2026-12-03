# ADR 0014 — runner trust, artifact provenance, and schedule identity

Status: accepted. Supersedes the product size limits in ADR 0011 and the schedule, socket, and executor sentences in ADR 0013. The schedule idempotency key below is superseded by [ADR 0015](0015-runtime-acceptance-trust.md).

## Context

PR 1 added pipeline language version 2 on the existing compiler and engine. Review of that branch showed four places where the implementation was weaker than the contract:

- A job tag `docker-socket` plus `AFLOW_DOCKER_SOCKET` mounted the daemon socket. Dropping capabilities does not contain a process that can talk to that socket.
- A consumer selected an artifact by job name. A failed attempt, another run, and two producers writing the same relative path were not pinned to one successful attempt.
- One `ArtifactsSent` bit could not record which of several files had been committed after a lost HTTP response.
- A schedule was read from the latest snapshot of the project, so saving an unrelated pipeline changed what the clock would start.
- Step `env` values were merged into one map. The executor still runs every step in one shell, so a later step could overwrite an earlier name.

Version 1 snapshots and the runner lease, fencing, and recovery model stay in place. This ADR does not add a compiler, an engine, or language version 3.

## Decision

- The YAML tag `docker-socket` is a request. The server sets `UseDocker` only when the runner is protected, its tags include `trusted-docker`, the job is protected, the trigger is not `pull_request`, and the ref does not start with `refs/pull/`. The runner process mounts the socket only when `AFLOW_TRUSTED_DOCKER=true` and `AFLOW_DOCKER_SOCKET` is an absolute path without `..`. The default Compose file does not set that pair. `deploy/runner/compose.trusted.yaml` is the explicit admin consent. A less trusted build belongs on a separate VM or rootless BuildKit.
- An artifact row stays unique on `(attempt_id, path)`. A consumer reads the latest succeeded attempt of a succeeded job in the same pipeline run and the same project. Failed and canceled attempts are not readable. Two direct producers with the same relative path are a compile error, `artifact_collision`. The runner stores a sha256 and the server checks it on read. The same attempt, path, and checksum returns the existing row. A different checksum conflicts.
- The runner records each committed path in `ArtifactsDone` and saves that list after HTTP 201. A retry after a lost response does not create a second object. `Finish` with `succeeded` requires every declared path. A symlink or a missing file fails the job instead of leaving the attempt leased. The JSON upload stays at 8 MiB. Streaming upload and download default to 128 MiB per file and 1 GiB per project, both configurable up to 8 GiB. The 8 MiB log spool is unchanged.
- Environment belongs to the job. Version 2 rejects `env` on a step. The executor applies the first step only. A project variable still wins over the plan.
- Saving a snapshot upserts `pipeline_schedules` and deactivates keys that left the file. The key is cron plus timezone. A tick claims one minute with a conditional update and creates a run whose idempotency key is `schedule:<schedule id>:<minute in that timezone>`, using the snapshot stored on the row. The misfire policy is `skip`. Missed minutes are not replayed. A YAML `misfire` key is rejected.

## Consequences

Migration `00013_pipeline_schedules.sql` is required. The server refuses a schema older than 13. Rolling it back drops schedule rows and leaves runs and snapshots. Version 1 digests do not change.

A socket grant is still full access to that daemon. This ADR does not claim that cap-drop, a bridge network, or the absence of the socket on other jobs isolates a trusted runner. Private registry credentials, a job CA bundle, and job HTTP proxies are not injected. TLS verification on the runner-to-server connection stays on.
