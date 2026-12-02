# ADR 0013 — pipeline language version 2

Status: accepted. Schedule identity, the Docker socket grant, artifact provenance, and step environment are refined by ADR 0014.

## Context

ADR 0005 fixed pipeline document version 1: unknown keys are rejected, a job without `needs` depends on the previous stage, and `when: manual` is the only manual form. Snapshots with that digest are already stored. The runner protocol from ADR 0012 creates attempts from the stored plan and must not recompile a pipeline after reconnect.

The language has to describe the Dispatch and CloudyConnect pipelines without becoming a GitLab or Woodpecker dialect, and without a second parser or scheduler.

## Decision

- Document version 1 stays on the existing decoder. Its digest for `examples/pipeline.yaml` remains `c5f34ede8e059cb7ecf5a0ccd5b229ded7ba48c274a487da17bef9fd5564e30d`. Version 2 is a separate decoder in the same package. Any other integer version is `unknown_version`.
- Version 2 is compiled to the same `Snapshot` the engine already schedules. New job fields use `omitempty`, so a version 1 plan does not change shape. A condition that is false at compile time inserts the job as `skipped`. The engine does not recompile a saved plan on reconnect. A run supplies inputs only when the caller sends them, and that specialized plan is a new immutable snapshot.
- There is one command form, `run` or named `steps`, not `script`, `commands`, and `run` together. A job that sets both `run` and `steps` is rejected. `manual` replaces `when: manual`. `needs.optional` means the dependency may be absent or compile-time skipped. It does not ignore a failure of a job that actually runs.
- Expressions are a small parser, not an eval of JavaScript or shell. `${{ }}` is allowed in image and env values. It is rejected inside `run`. Boolean inputs stay booleans until env serialization. `default: all` is not a magic multi-choice.
- A version 2 plan with no push, tag, pull request, or schedule is manual-only. `CreateWebhookRun` records the delivery and does not create a run. Path filters do not start a run, because this server does not have the diff and will not treat a missing diff as a match. Schedules are validated and not armed.
- Keys for secrets, services, locks, retries, templates, components, and output transfer are rejected. The repository cannot grant a Docker socket, a host mount, or a protected secret by writing YAML. Project variables still override plan env, so a protected value cannot be replaced by the file.
- The Docker executor is unchanged: one `sh -c` script, no job network, no socket. Examples that need BuildKit, a private registry, or SSH are lint-valid descriptions, not completed executions.

## Consequences

No migration. Version 1 files keep their meaning. `flow lint` and `flow compile` read a file and do not start work. The configuration screen already posts source to the compiler, so version 2 is validated there without a new editor.

Deferred, and rejected rather than ignored: service containers, template includes, reusable components, resource locks, and approvals. Artifact download, dotenv import, job network, a policy-gated Docker socket, and schedules now run. A schedule fires only while the server is up during that minute.
