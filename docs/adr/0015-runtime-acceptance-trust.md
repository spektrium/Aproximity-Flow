# ADR 0015 — trust evaluation, snapshot roles, and stream deadlines

Status: accepted. Supersedes the schedule idempotency-key sentence in ADR 0014 and the "a push webhook does not mark a run protected" sentence in ADR 0010. It does not replace the socket rule in ADR 0014.

## Context

Acceptance of the pipeline v2 hardening found four places where the server trusted the caller or split one decision across two commits:

- `POST /api/v1/projects/{id}/pipelines` stored `protected`, `sha`, `repository`, and `ref` from the JSON body. A project writer could mark a run protected and invent a Git identity. A rerun copied the old job flag, so clearing a policy did not take the flag away.
- Resolving inputs inserted another `pipeline_snapshots` row. Latest-configuration queries ordered by `created_at`, so that row became the next default, webhook, and schedule source.
- The schedule key used the minute in the schedule's zone without an offset. The repeated hour at the end of daylight saving time collided. The minute was reserved in a separate update before the run insert, so a database error between them dropped the run and did not retry it.
- `AFLOW_READ_TIMEOUT` and `AFLOW_WRITE_TIMEOUT` cover the whole request body and the handler. A large or slow artifact upload was cut off by those deadlines. Holding the attempt lock for the whole copy also delayed cancel.

The compiler, the executor, the lease and fencing model, and language versions 1 and 2 stay as they are.

## Decision

- Protected status is computed on the server. The manual, retry, and rerun JSON bodies reject `protected`, `sha`, `repository`, and `ref` as unknown fields. A manual HTTP run has an empty Git identity and is not protected. A webhook uses the clone URL stored for the linked repository, not the URL in the payload. The run is protected only when the integration is active, that clone URL matches, the SHA is 40 hexadecimal digits and not all zeros, and the ref is an exact entry in `repositories.protected_refs`. An empty list protects nothing. Organization owners and admins replace that list. A project writer cannot. `schedule` and `pull_request` are never protected: a schedule has no verified commit, and a pull request is untrusted code. An internal `CreateRun` that does not come from HTTP may still pass `Protected` for tests; the HTTP handler does not.
- A snapshot has a role. `configuration` is the active plan. `execution` is an input-resolved copy and is not selected as the latest configuration. Saving the same digest as an execution row promotes that row to `configuration`. Schedules stay pinned to the snapshot that saved them.
- A schedule occurrence key is `schedule:<schedule id>:<UTC minute in RFC3339>`. The schedule timezone is used to evaluate cron and to display the minute. Reserving `last_occurrence` and inserting the run are one transaction. If the insert fails, the reservation rolls back and the next tick can create the run. Two servers still cannot create two runs for one minute. A minute that was already claimed under the previous local-time key is not replayed: healing it would start that minute again.
- Artifact upload, runner download, and user download extend the read and write deadlines to `AFLOW_STREAM_TIMEOUT` (default 15 minutes, at most 1 hour). The server's read and write timeouts stay in place for every other route. The stream copy does not hold the database transaction. Cancel, a lost attempt, or an expired lease rejects the object before the row is inserted. The same checksum returns the existing row. A different checksum conflicts. The temporary file is removed when the row is not kept.

## Consequences

Migration `00014_trust_and_snapshots.sql` is required. The server refuses a schema older than 14. Rolling it back drops `pipeline_snapshots.role` and `repositories.protected_refs`. Existing snapshots become configuration again only after the column returns with its default; do not roll back while execution rows must stay distinct.

A deploy schedule does not receive protected variables or a Docker socket. A manual button does not either. Protected variables and the socket still require a protected runner, and the socket still requires the `trusted-docker` tag and `AFLOW_TRUSTED_DOCKER`. This ADR does not claim exactly-once execution for commands that already left the runner. If the result cannot be established, the existing `lost` and `unknown` states remain.

`AFLOW_WRITE_TIMEOUT` is not disabled. A reverse proxy in front of artifact bytes needs a read and send timeout at least as long as `AFLOW_STREAM_TIMEOUT`.
