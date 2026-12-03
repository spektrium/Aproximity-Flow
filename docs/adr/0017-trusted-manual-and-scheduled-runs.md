# ADR 0017 — trusted manual runs and schedules

Status: accepted. Supersedes the ADR 0015 sentences that say a manual HTTP run has an empty Git identity and is never protected, and that a schedule is never protected. It does not change the pull-request rule, the socket rule in ADR 0014, or the rejection of client-supplied `protected`, `sha`, and `repository`.

## Context

Protected variables and the trusted Docker socket are available only to a run the server has marked protected. ADR 0015 kept manual runs and schedules unprotected because the server had no proof of a commit: the client must not be able to name a protected branch and attach an arbitrary SHA. That also blocked the ordinary case, a maintainer starting the saved pipeline from a protected branch and a schedule created by an administrator.

## Decision

- The HTTP body may contain `ref` and `inputs`. `protected`, `sha`, and `repository` remain unknown fields and are rejected. `ref` is a lookup key. It is not evidence.
- Before a manual run with a ref is created, the server asks the linked Git host which commit that exact ref currently names. The SHA stored on the run is the one the host returned. If the host cannot be asked, the run is not created. A ref that is not `refs/heads/` or `refs/tags/`, including every `refs/pull/` form, is rejected.
- The run is protected only when all of the following are true: the caller is an organization owner or admin, or a project admin; the integration is active; the stored clone URL matches; the SHA is 40 hexadecimal digits and not all zeros; the resolved SHA was produced by the server; and the ref is an exact entry in `protected_refs`. An empty ref stays unprotected and keeps an empty Git identity, so the existing Run button does not become a protected deploy. A writer may start the resolved commit, but the jobs are not protected.
- A schedule may set `ref`. The key remains the cron, the timezone, and that ref when it is present, so an existing schedule without a ref keeps its row. `trust_authorized` is stored only when the user who saved the snapshot may protect runs. At the tick the server resolves `ref` again, checks that this user may still protect runs, and re-reads `protected_refs`. A failed lookup does not drop the minute: the run starts unprotected and records `ref_unresolved`. A schedule without `ref` stays unprotected.
- A pull request is never protected. A rerun keeps the original trigger, ref, SHA, and repository, then applies the current policy. The current user must be allowed to protect runs. When a Git resolver is configured, the stored SHA must still be the tip of that ref or an ancestor of the tip. A resolver error or a commit the host does not contain leaves the rerun unprotected. The rerun is still created. When no resolver is configured, only a rerun whose original trigger was the signed webhook keeps the previous verification, and the policy is still re-checked. Manual and schedule reruns are not verified by that fallback.
- In-process `CreateRun` without `serverTrust` may still pass `Protected` for tests and for the trusted-build harness. The HTTP handler sets `serverTrust` and does not copy a client flag.
- Every decision writes `pipeline_runs.protected`, `pipeline_runs.trust_reason`, and an audit row `engine.run.trust`. Granting a protected job to a runner writes `engine.protected_grant`. Values are not written in either row.
- The schedule still executes the snapshot stored on its row. Reading the pipeline file from the resolved commit is a separate change. Checkout of a manual or scheduled run that resolved a ref uses that SHA.

## Consequences

Migration `00017_trusted_launches.sql` is required. The server refuses a schema older than 17. Rolling it back drops the trust columns and the schedule ref. Existing runs remain.

A protected manual or scheduled run can receive protected variables and, with the existing runner rules, the Docker socket. A writer, a pull request, an unresolved ref, and a ref that is not listed cannot. Exactly-once is still not claimed for a command that has left the runner.
