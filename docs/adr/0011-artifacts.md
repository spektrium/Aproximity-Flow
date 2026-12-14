# ADR 0011 — artifacts, caches, includes, and matrix

Status: accepted. The 8 MiB file cap and 64 MiB project cap below apply to the JSON upload path. Streaming product artifacts are defined by ADR 0014. The matrix cap of 16 and the rejection of `include` and `exclude` are superseded by ADR 0025. Expansion into ordinary jobs remains.

## Context
Phase 09 stores job output and lets one pipeline reuse a pinned snapshot. ADR 0005 rejected every unknown YAML key. Object storage and collecting files out of the job container are not part of this step.

## Decision
- Artifact and cache bytes live under `AFLOW_ARTIFACT_DIR` (default `data/artifacts`) inside `os.Root`. The file name is the row id. The user path is metadata and must match a path the compiler declared. `..`, an absolute path, and a backslash are rejected before any join.
- A file is at most 8 MiB. A project holds at most 64 MiB of unexpired artifacts. Retention is 14 days. A `.zip` is scanned and rejected when an entry escapes, the archive has more than 64 entries, or the uncompressed size exceeds 32 MiB or 100 times the compressed size. The archive is not extracted.
- The same attempt and path with the same sha256 is stored once. A different checksum is a conflict. Download requires a visible project. Delete requires project write access and is audited without the bytes. Another project, and a user outside the project, receives 404.
- A cache name is unique inside one project. The same name in another project is a different object.
- Upload uses the runner bearer token and the fencing epoch on `POST /runner/v1/artifacts`. A lost attempt is rejected. This build does not copy files out of the job container; the runner protocol is the upload path. S3 is a later adapter behind the same store, not a client in this phase.
- `include` lists snapshot digests that already belong to the same project. A branch name and a digest from another project are rejected. Included jobs keep the needs they were compiled with.
- `matrix` is one to four axes. Axes are sorted by name and expanded in listed value order. The product is at most 16. The expanded name is `job-value-value`. A `needs` entry that names the template job is rewritten to every expansion.

## Consequences
Schema phase stays `00`. One rollback drops `caches` and `artifacts` and leaves variables, runs, and snapshots in place. The artifacts capability is enabled. Schedules, deployments, queue, audit, and analytics stay disabled.
