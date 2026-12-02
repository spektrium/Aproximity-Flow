# ADR 0006 — execution engine

Status: accepted

## Context
Phase 04 needs a state machine, a transactional queue, leases, and cancellation before a runner can execute containers. The Docker executor, enrollment screens, and log streaming belong to later phases.

## Decision
- Pipeline status is derived in this order: leased or running work, then queued or pending work, then an explicit cancel, then any unknown job, then a required failure, then a blocking manual job, then success. An optional manual job does not block success. `allow_failure` does not fail the pipeline. A required failure stays hidden while other work is active.
- Acquire locks the pipeline row, then a queued job, with `SKIP LOCKED`. The grant carries an attempt, a lease, and a fencing epoch. Confirming start, renewing, and finishing are idempotent for the same result. A mismatched epoch or an expired lease is rejected and the attempt becomes `lost`; the job becomes `unknown` and is not queued again.
- Manual jobs are not queued and do not consume a slot until Play. Cancel cancels jobs that have not started and only requests stop for a leased job.
- A runner here is an organization queue consumer with a one-time token, tags, and a concurrency limit. It does not start a container. The runners screen stays unavailable.
- Events are appended to `event_outbox`. Nothing publishes them yet.

## Consequences
One rollback drops the queue tables and leaves pipeline snapshots in place. Schema phase stays `00`. Lost work needs an explicit retry.
