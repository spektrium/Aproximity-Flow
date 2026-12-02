# ADR 0005 — pipeline compiler v1

Status: accepted

## Context
Phase 03 needs a strict pipeline document and an immutable compiled graph. The engine, runner, and Git checkout are later phases. `examples/pipeline.yaml` is an illustration, not a compatibility target.

## Decision
- Version 1 accepts `version`, `name`, `stages`, `defaults`, and `jobs`. Unknown keys, duplicate keys, documents over 256 KiB, nesting over 16 levels, and more than 8 aliases are rejected.
- A job without `needs` depends on every job in the immediately previous stage. `needs: []` starts the job with no dependencies.
- `when: manual` waits for its dependencies. `optional: true` is allowed only on a manual job. A required job that depends on an optional manual job is rejected. `allow_failure` still satisfies a dependency and records a warning.
- Defaults supply `image`, `timeout`, and `tags`. The snapshot fills timeout with 1 hour when nobody sets it. Steps stay inside one job. Artifact paths must stay inside the workspace.
- The digest covers the exact source bytes and the canonical graph. Saving the same digest returns the existing row. The table is `pipeline_snapshots`; rows are not updated.
- Rules and expressions are not accepted.

## Consequences
Schema phase stays `00`. One rollback drops `pipeline_snapshots` and leaves identity in place. The configuration screen can validate and store a document. It does not enqueue work, and the pipelines capability stays disabled.

Phase 09 adds `include` and `matrix` in ADR 0011. Every other unknown key stays rejected.
