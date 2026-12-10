# ADR 0024 — Unified storage and managed infrastructure state

Base: main at 6ca19e5 (0.3.1). Issue #17. Remote work is an ancestor of main.
Artifacts already use immutable UUIDs for streamed uploads, an attempt fence, project limits and checksum verification. Local files and S3 share no physical interface. Existing migration copies local artifacts to S3 without deleting source bytes. Cache is mutable and separate. ADR 0023 gives the runner public scalar outputs and scoped credentials. It rejects recognized plans and state in ordinary artifacts. Approval applies at the environment gate before a job, so the existing OpenTofu fixture plans and applies in one workspace.

## Physical storage

Use a streaming blob interface with opaque keys, independent of permissions and database tables. Preserve legacy artifact filenames and metadata. Publish local immutable blobs from a private temporary file with fsync and an exclusive atomic link. S3 credentials stay on the server. Keep backend and key with version metadata. Existing caches retain their legacy behavior.

## State protocol

State identifiers are unique within a project. Browser management uses sessions, project permissions and CSRF. CLI clients use HTTP Basic authentication with a generated state-scoped credential, stored only by hash and checked against the current user role. The HTTP backend uses GET/POST/DELETE and a lock endpoint with POST/DELETE (also LOCK/UNLOCK for compatible clients). Successful updates publish immutable versions. Store the plaintext SHA-256, byte count, lineage, serial, object backend and key ID in PostgreSQL. Serialize mutations under a state row lock and require the active lock ID and credential owner for writes. Expired credentials cannot write or unlock. Locks persist until released or an authorized operator confirms force unlock.

Use AES-GCM with authenticated state/version identity. Validate bounded state JSON and lineage/serial before publishing its metadata. Restore creates a fresh version at a higher serial. A deletion preserves history. Reserve version metadata before writing bytes so interrupted uploads can be found and removed. Database and object storage can fail independently. Reconciliation locks candidate metadata while removing bytes and never selects a current version.

## Follow-on contracts

Private payloads require explicit producer/consumer declarations scoped to a pipeline and successful producer attempt. Fence both transport directions and materialize files at declared paths. Bind approval to the plan digest, producer attempt, execution snapshot and state version before apply. Store persistent project data under its own ACL and version policy. Cache must remain evictable and defend protected jobs from writes by untrusted jobs.

## Threats and upgrades

Cross-project access, stale writers and replay are controlled at the server. Lock loss cannot fence side effects in the infrastructure provider. Arbitrary job code with a credential is in its trust boundary. Keep endpoints and buckets in server configuration. Back up PostgreSQL, the corresponding storage snapshot and encryption keys together. Roll back the binary with additive schema retained. A schema downgrade that discards state history requires a verified backup and an explicit maintenance decision.

Verify upgrade from schema 23, loss of a lease or lock, concurrent writers, actual HTTP backend clients, restart persistence, checksum validation, S3 failure and restore before releasing.
