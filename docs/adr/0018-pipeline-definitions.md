# ADR 0018 — several pipeline documents in one project

Status: accepted. Supersedes the ADR 0017 sentence that a schedule always executes the snapshot stored on its row. A managed document and a Git document without a resolved ref still do that. A Git document with a ref is read from that commit.

## Context

A project had one active configuration: the newest snapshot with role `configuration`. A repository can contain `.flow.yaml`, `.flow/pipeline.yaml`, and several files under `.flow/pipelines/`. Starting whichever snapshot was saved last would run the wrong document, and discovery must not start those files by itself.

## Decision

- A pipeline definition has a stable id, a path, a name, a source (`git` or `managed`), an enabled flag, and a missing flag. Uniqueness is the project, the source, and the path. The editor's `.flow.yaml` and a Git `.flow.yaml` can both exist. Runs keep their snapshot when the definition changes. Disabling or marking a file missing does not delete runs.
- Discovered paths are only `.flow.yaml`, `.flow/pipeline.yaml`, and one YAML file directly inside `.flow/pipelines/`. Nested directories are not included. `POST .../definitions/discover` resolves the ref, reads those files at that SHA, and does not create a run. A path that is absent is marked missing and its schedules are deactivated.
- A manual launch of a Git definition requires a ref. The server resolves it, reads that path at that SHA, compiles that file, and stores the snapshot used for the run. It does not substitute the newest configuration snapshot. A managed definition uses its stored snapshot. `ref` on a managed definition only supplies checkout identity and trust. The form cannot set `protected`, `sha`, or `repository`.
- `POST .../launch-preview` returns the resolved commit, the trust decision, the input schema, runner tags, a short source preview, and the names of protected variables. Values are not returned. Preview does not create a run and does not change the next default.
- Inputs stay the version 2 types: string, integer, number, boolean, choice, and multi_choice. The server validates them. Resolved values are stored on an execution snapshot. The configuration snapshot is unchanged.
- A push that finds pipeline files updates those definitions and starts only the enabled files whose trigger admits the ref. The first admitted file records the delivery. Further files use a separate idempotency key. A manual-only file is stored and not started. If the file read fails, the delivery is recorded as unavailable and the newest snapshot is not used. If the commit has no pipeline files, the previous single-snapshot webhook remains.
- A schedule belongs to its definition. The managed `.flow.yaml` save still claims the older rows that have no definition, so an existing project keeps one schedule. A Git definition with a resolved ref reads its file at that commit before the run. If that read fails, the minute is not reserved. A Git definition without a ref, and every managed definition, keep the stored snapshot.

## Consequences

Migration `00018_pipeline_definitions.sql` is required. The server refuses a schema older than 18. Rolling it back drops the definition table and the nullable definition columns. Runs remain, without that link.

A webhook delivery row still stores one pipeline id, the first admitted run. The other runs from the same delivery are separate rows. Exactly-once is still not claimed for a command that has left the runner.
