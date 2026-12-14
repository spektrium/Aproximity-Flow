# ADR 0025 — Job groups and static matrix controls

Status: accepted. Issue #12. Schema stays 29. No runner protocol or module ABI change.

## Context

Versions 1, 2, and 3 already expand a static matrix into ordinary jobs and already distinguish a blocking manual job from an optional one (`when: manual` plus `optional`, or `manual.blocking`). Environments, concurrency locks, scoped secrets, attempts, and recovery belong to those jobs. The graph drew every expansion as its own card. `include`, `exclude`, and `group` were rejected. ADR 0011 capped a matrix at 16 jobs.

Issue #12 asks for grouped jobs, a larger static matrix, and independent manual deployments. It also sketches a later dynamic matrix that discovers environments while the file is compiled.

## Decision

- A group is a label. It does not add an edge, change order, consume a runner slot, or merge jobs that share a name in different stages. The cluster key is `stage/group`. One level only.
- A matrix stays a compile-time expansion into ordinary jobs. There is no nested scheduler and no matrix-only runner. The stable id remains `logical-name` plus the axis values in expansion order, joined by `-`. Each instance stores `logical_name`, `instance_key`, and `matrix`.
- Axes are written directly under `matrix`. `include` and `exclude` are lists beside those axes. Every row names every axis. An exclude must match a generated combination. An include may add a combination and is rejected when that combination already exists. `from`, `axes`, `max_parallel`, and `fail_fast` stay unsupported. A dynamic matrix is not expanded in this build.
- Version 1 sorts axes by name, as ADR 0011 required. Versions 2 and 3 keep source order. Generation order is the cartesian product, then excludes, then includes. The saved job list stays sorted by id, so the plan digest does not depend on map iteration.
- One matrix expands to at most 128 jobs. One pipeline holds at most 160 jobs. A dependency rewritten onto a matrix that exceeds that pipeline cap is rejected. Two hundred combinations are rejected. Empty expansion is rejected.
- Version 2 and 3 resolve `${{ }}` in the display name, environment, concurrency key, runner tags, workdir, and artifact paths while the plan is built. The resolved environment name is looked up by the server. The file does not create or modify the environment. Axis values are also copied into the job environment under the uppercased axis name when that name is a legal variable and the file did not set it. Explicit `env` wins. Version 1 copies the same variables onto the first step and does not interpolate `${{ }}`.
- Optional and blocking manual jobs keep their current meaning. A matrix instance is just that job repeated. Playing one instance uses the existing idempotent play transition (`status = manual`). Playing the visible manual instances repeats that check per job. A second play does not create a second attempt.
- The run API reads group and matrix fields from the immutable snapshot. Old snapshots omit them. No migration.
- Aggregation is a view. A group is successful only when every member succeeded. Counts for running, failed, manual, and the other states stay visible. The same rules feed the graph and are covered by the frontend unit test.

## Consequences

Documents that do not use `group` or the new matrix keys keep their digest. `examples/pipeline.yaml` stays `c5f34ede8e059cb7ecf5a0ccd5b229ded7ba48c274a487da17bef9fd5564e30d`. Runners already receive ordinary job environment variables, so this does not require a runner upgrade.

Not in this change: environment discovery, recursive groups, `max_parallel`, `fail_fast`, and a matrix larger than 128. A live deployment of the new examples was not executed here. The server still has to contain the named environments, and YAML still cannot grant protection.

## Alternatives

A nested engine for matrix jobs would duplicate leases, fencing, and recovery. Expanding at runtime from registered environments would change an old pipeline when an environment is added later. Both are deferred. Compiling the static list into the snapshot keeps the running plan immutable.
