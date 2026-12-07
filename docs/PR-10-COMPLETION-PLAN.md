# PR #10 — Completion and live acceptance plan

**Status:** working checklist, not a claim of completion.  
**Target:** finish this PR as a coherent, deployable increment, then soak-test it before merge.  
**Scope:** PR #10 (environments, approvals, service containers, network profiles, S3, path filters, PostgreSQL queue). Do not expand into cache, outputs, PR webhooks, native Infisical, Kubernetes or general HA in this PR.

## Definition of done

- [ ] CI green at the **final** HEAD, including Go unit/race/integration, frontend typecheck/lint/tests/build and browser checks.
- [ ] Schema 20 migration tested on a fresh database **and** a copy of a pre-PR database; restart/rollback readiness documented. Never assume down-migration is safe.
- [ ] One reproducible live acceptance environment (Docker daemon, PostgreSQL, Redis, TLS reverse proxy, private registry, S3-compatible bucket, server, two runner installations). Record exact image digests/commits and test evidence.
- [ ] Every applicable scenario below has a recorded PASS or a documented blocker with owner, remediation and retest. No unchecked mandatory scenario is called complete.
- [ ] No regressions in existing v1/v2 pipelines and protocol-1 runner behavior.
- [ ] Security review completed for secrets, permissions, Docker socket, SSRF and network isolation.
- [ ] Operator docs explain deployment, upgrades, backup/restore, failure recovery and known limitations.
- [ ] Soak period completed with objective metrics and zero unresolved P0/P1 issues; merge only after review.

## P0 — Finish and verify what this PR already introduces

### 1. Service containers and networking
- [ ] PostgreSQL and Redis sidecars: start, DNS alias, health/readiness, job connection, clean teardown on success/failure/cancel/timeout.
- [ ] Pull service images from a **private registry**. Current PR notes explicitly say service pull does not perform registry login. Implement safe, scoped registry credentials if this is a supported requirement; otherwise mark private service images unsupported and do not claim acceptance.
- [ ] Pull failure, missing image, invalid credentials, image timeout and daemon restart produce explicit terminal states and actionable logs.
- [ ] Concurrent attempts have separate networks, aliases, containers and ownership labels; no cross-job data exposure.
- [ ] Cancel, runner crash and server restart do not leak orphaned networks/containers; recovery only removes resources belonging to the attempt.
- [ ] Validate network profiles with real reachability tests: `internal` cannot reach Technitium, JFrog, Proxmox or Internet; checkout helper and runner-host SSH can still use their documented routes. `restricted` must fail closed, never silently degrade.
- [ ] Verify Docker socket grants are server-controlled and restricted to authorized protected jobs/trusted runners. A socket grant is effectively host-level privilege: document this explicitly.
- [ ] Upgrade an older protocol-1 runner: ordinary jobs still run; service/internal-network jobs are rejected or routed correctly without hanging.

### 2. Queue, leases, approvals, deployments
- [ ] Test two simultaneous servers claiming jobs: no duplicate leases or execution; queue fairness under contention.
- [ ] Kill runner during a normal job and during an external deployment; verify correct fencing, terminal/unknown state, and **no automatic replay of uncertain side effects**.
- [ ] Test server restart, PostgreSQL reconnect and missed LISTEN/NOTIFY wakeups; sweeper eventually resumes work.
- [ ] Approval requires correct user/environment permission, snapshot/commit/payload/policy binding; reject, expiry, revocation and policy change invalidate approval as documented.
- [ ] Pending approval consumes no runner slot; two deployments to one environment serialize, unrelated environments can progress.
- [ ] Unknown deployment holds lock; audited force release works and UI/operator docs explain the danger of an external action still running.
- [ ] Rollback creates a **new run** of a saved snapshot, subject to current policy; never present it as an automatic undo of Ansible/OpenTofu or database changes.
- [ ] Deployment health check: success/failure/timeout, redirects, metadata/link-local/loopback and DNS rebinding considerations. Private addresses are reachable by design; document SSRF exposure and enforce explicit trust/allowlisting where appropriate.
- [ ] Review admin endpoints for authentication, authorization, audit and tenant/project boundaries.

### 3. S3 artifacts and migration
- [ ] Real S3-compatible upload/download through TLS, checksum verification, multi-file artifacts and restart during upload.
- [ ] Test interrupted uploads, retries, object tampering, missing objects, quotas, max size, retention and concurrent readers.
- [ ] Test local→S3 migration dry-run, copy, checksum, metadata switch, restart mid-migration, repeat/idempotence and recovery; original local bytes must remain until independently cleaned up.
- [ ] Runners never receive S3 credentials; credentials never appear in logs, artifact contents or error responses.
- [ ] Verify artifact access control across projects/runs/attempts and symlink/path traversal rejection.

### 4. Git events, path filters and trust
- [ ] Complete diff on push triggers expected jobs; unrelated paths skip jobs.
- [ ] Missing/truncated/force-push/provider-error diff: ordinary CI follows documented fallback; environment jobs fail closed. Verify pagination limitation and provider API behavior.
- [ ] Duplicate webhook delivery does not create duplicate runs; manual-only pipeline is not started by mirror push.
- [ ] Protected refs, protected variables, manual launches and service/Docker-socket permissions are decided by the server, not YAML or client-supplied flags.
- [ ] Explicitly document that pull_request delivery is NOT implemented in this PR; do not imply it works.

### 5. Reverse proxy, runner upgrade and deployment
- [ ] HTTPS proxy: login/session, runner registration, long-poll, websocket/streaming logs if used, artifact upload/download, webhooks and proxy restart.
- [ ] Verify proxy timeouts, forwarded headers, secure cookies and TLS trust bundle without disabling certificate verification.
- [ ] Upgrade .deb runner and Docker runner while preserving identity, registration and reconnect behavior; validate mixed-version compatibility.
- [ ] Test fresh compose deployment with persistent PostgreSQL/storage volumes and documented environment variables.
- [ ] Rehearse PostgreSQL backup/restore and S3/local artifact restore; confirm the platform comes back without duplicate external deployments.

## P1 — Real homelab end-to-end acceptance (must run before declaring the PR production-capable)

- [ ] Echo pipeline: success, nonzero exit, manual cancel, timeout, parallel jobs and dependencies.
- [ ] PostgreSQL-backed integration test using a service container; verify data isolation.
- [ ] Pull a private build image and a private service image from JFrog; build/push a test image using a deliberately trusted runner.
- [ ] Ansible against a disposable Ubuntu VM over SSH: idempotent rerun, failure, cancellation and secret masking.
- [ ] Read a least-privileged test secret from Infisical via existing Ansible/CLI mechanism; do not add native integration in this PR.
- [ ] Create and reconcile a disposable Technitium DNS record; verify API result and cleanup.
- [ ] Protected environment: approval → serialized deployment → health check → audit record → rollback-as-new-run.
- [ ] Record execution logs, expected vs actual, versions, screenshots where useful, and links to CI runs in an acceptance report.

## Suggested one-week implementation schedule (estimate, not guarantee)

**Day 1:** baseline CI, reproducible stack, migration and smoke tests; triage blockers.  
**Day 2:** service lifecycle, private registry auth, network reachability and cleanup.  
**Day 3:** leases, approvals, locks, cancel/restart and protected permissions.  
**Day 4:** live S3, migrations, artifacts, path filters and trust boundary tests.  
**Day 5:** reverse proxy, .deb/Docker runner upgrade, end-to-end homelab tests.  
**Days 6–7:** fix failures, rerun full suite, documentation, review and acceptance evidence.

If blockers remain, extend the PR rather than checking items without evidence. A week is a planning target, not a release deadline.

## Soak testing after implementation

Run on isolated/noncritical infrastructure for **at least 7–14 days** before treating this as reliable for real deployments:
- Daily scheduled and push pipelines; multiple concurrent jobs, services and artifacts.
- Periodic controlled runner/server/proxy restarts and network interruptions.
- Track: stuck queued/leased/unknown jobs, duplicate side effects, leaked Docker resources, orphaned locks, artifact checksum failures, credential leaks, recovery time and runner reconnect failures.
- Define and document operator actions for every `unknown` state; never force-release a deployment lock blindly.
- Zero unresolved P0/P1 incidents at end of soak; re-run regression tests after every fix.

## Out of scope — track as separate follow-up PRs

- Pull request webhook delivery and full pre-merge CI.
- Job outputs, retry policies, caches, richer expression evaluation.
- Native Infisical provider, native JFrog integration, Kubernetes executor.
- True multi-server HA/shared artifact architecture.
- Enforced `restricted` network policy beyond current fail-closed behavior.

## Acceptance evidence template

| Scenario | Commit / runner version | Environment | Result | Evidence URL | Issue / owner |
|---|---|---|---|---|---|
| Service container + private pull | | | NOT RUN | | |
| Cancel + daemon restart | | | NOT RUN | | |
| Unknown lease + audited release | | | NOT RUN | | |
| Live S3 migration + recovery | | | NOT RUN | | |
| TLS proxy + runner upgrade | | | NOT RUN | | |
| Ansible + Infisical + Technitium | | | NOT RUN | | |

**Reference:** PR #10 description, `docs/deployment.md`, `docs/adr/0021-deployments-and-execution.md`, `docs/pipeline/specification.md`. This is an acceptance plan, not proof that tests were executed.
