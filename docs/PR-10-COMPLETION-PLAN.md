# PR #10 — v0.3.0 release completion and post-merge stabilization

**Release objective:** finish the started work and close known release-blocking gaps in PR #10, perform mandatory automated and short live smoke tests, **merge PR #10 into `main`**, and **tag the merged main commit as `v0.3.0`**. Then deploy that immutable release to the test homelab for extended soak testing and fix discoveries through small follow-up PRs and patch tags (`v0.3.1`, `v0.3.2`, ...).

**Important:** v0.3.0 is an initial test/beta release, **not** a declaration of production readiness. Do not spend 7–14 days soaking the PR branch before merging. Never merge with known critical security/data-loss/duplicate-execution defects just to meet a date.

## Release workflow and gates

1. **Finish PR #10 (target: roughly one week, not a hard deadline).** Fix all P0 blockers in the checklist below; document intentional nonblocking limitations. Keep unrelated features out.
2. **Pre-merge gate:** final HEAD CI green; fresh and upgrade DB migration checks; short live smoke covering a job, service, cancel/restart, private registry, S3, and approval/lock; no open P0 or release-blocking P1; documentation and reviewer sign-off.
3. **Merge PR #10 into `main`** after gate passes. Do not merge or tag automatically from a checklist; require the maintainer's explicit decision.
4. **Release `v0.3.0`:** tag the exact merged `main` commit, create a release/changelog noting known limitations, build immutable images and .deb artifacts using Woodpecker, push to JFrog and record digests/checksums. Never move an existing release tag.
5. **Post-release testing:** deploy **those exact tagged artifacts** to disposable/test VMs. Run extended integration, failure injection and soak tests for 7–14+ days. File GitHub issues for failures with repro, expected/actual behavior, version/digest, logs and severity.
6. **Fixes:** one focused fix per PR into `main`, CI + targeted regression, then new immutable patch tag (`v0.3.1` etc.). Keep `v0.3.0` unchanged and keep Woodpecker as independent build/recovery path.

## Merge order

PR #11 owns schema `00020_variable_descriptions.sql`. This branch includes that work so the combined candidate can be tested. Merge #11 first using a merge commit to preserve its ancestry, then confirm #10 head checks against the resulting `main`. A squash merge of #11 requires resolving overlapping changes on #10 again. Deployments use `00021_deployments.sql`. A database that ran the original unreleased deployment migration under version 20 needs a restore from its pre-migration backup or a separately reviewed data-preserving migration. The new migration rejects that old layout.

## Definition of done **before merge** (release blockers)

- [ ] CI green at final HEAD: Go unit/race/integration, frontend typecheck/lint/tests/build and relevant browser tests.
- [ ] Schema 21 migration works on fresh PostgreSQL and a copy of pre-PR DB; backup/restore and rollback strategy documented (do not assume safe down migration).
- [ ] Service containers work with PostgreSQL/Redis, readiness, DNS aliases, isolated attempt resources, cleanup on success/fail/cancel/timeout and runner restart. **Private service image authentication** is completed if required for v0.3.0, or explicitly unsupported with a test and clear docs; never claim it works without evidence.
- [ ] Network profile behavior and security boundaries are verified, including `restricted` failing closed and trusted Docker socket restrictions.
- [ ] Queue leases/fencing/cancellation/reconnection and approval/lock flows have regression tests; uncertain external deployments never automatically replay.
- [ ] S3 artifact upload/download/checksum and local→S3 migration smoke tests pass; credentials remain server-side.
- [ ] Protected variables/refs, permissions, webhook idempotency and path-filter fail-closed behavior pass.
- [ ] Live short smoke under HTTPS proxy: echo success/failure, service-container integration, cancel/restart, S3, approval + serialized deployment, runner reconnect.
- [ ] No unresolved P0 or release-blocking P1 defects. Nonblocking known limitations are listed in release notes.
- [ ] Maintainer reviews evidence and explicitly authorizes merge and tag.

## Detailed PR implementation and test checklist

### Services, registry and networks
- [ ] PostgreSQL and Redis sidecars: start, health/readiness, alias resolution, job access, and teardown on all exit paths.
- [ ] Support scoped authentication for private JFrog service-image pulls if v0.3.0 requires it; ensure no credential exposure. Otherwise explicitly exclude this capability from release and verify predictable error.
- [ ] Missing image, auth failure, pull timeout, Docker daemon restart and cancellation produce actionable errors and no leaked attempt-owned containers/networks.
- [ ] Concurrent attempts cannot share networks, aliases, sidecars or private data.
- [ ] Live network reachability: `internal` has no route to Internet/Technitium/JFrog/Proxmox; checkout helper and runner-host SSH behave as documented; `restricted` fails closed.
- [ ] Docker socket access is server-authorized only for protected runs/trusted runners, and documented as effectively host-level privilege.
- [ ] Old runners without service ABI do not hang or execute incompatible jobs.

### Queue, approvals and deployments
- [ ] Parallel claims do not duplicate work; PostgreSQL reconnect, lost notification, sweeper and runner/server restarts recover correctly.
- [ ] Expired lease is fenced; unknown external side effects are not replayed; unknown environment lock stays held until audited operator release.
- [ ] Approvals bind to snapshot, commit, payload and policy revision; reject/expiry/revocation and permission changes are enforced.
- [ ] Awaiting approval consumes no runner slot; same-environment deployments serialize.
- [ ] Deployment health check handles success/failure/timeout; review SSRF/DNS-rebinding and authorization boundaries.
- [ ] Rollback is labeled **new run of saved snapshot**, not automatic Ansible/OpenTofu rollback.
- [ ] Review administrative operations for authentication, authorization and audit trail.

### Artifacts, trust and Git
- [ ] S3 TLS upload/download/checksum and interrupted-upload behavior tested; runners never receive S3 keys.
- [ ] Local→S3 dry-run, migration, idempotence, checksum, restart/recovery and retained source tested.
- [ ] Artifact access across projects and attempts, symlink/path traversal and size limits tested.
- [ ] Complete push diff/path filters; missing diff fallback for CI and fail-closed for environment jobs; duplicate webhook dedupe; manual-only pipelines not triggered by mirror push.
- [ ] Protected refs/variables and Docker grants decided by server, never by YAML or client.
- [ ] Document PR webhook delivery as **not implemented** in v0.3.0 unless actually completed.

### Packaging and operator readiness
- [ ] Fresh Compose deployment, persistent DB and artifact storage, TLS proxy, log streams, artifact streaming, webhooks and session behavior.
- [ ] Docker and .deb runner install/upgrade/reconnect with mixed-version compatibility.
- [ ] Backup/restore rehearsal, release build provenance, immutable JFrog image digests and .deb checksums.
- [ ] Release notes: limitations, migrations, required config, manual recovery of unknown locks, network security caveats.
- [ ] Record evidence: commit, runner version, scenario, PASS/FAIL, run/log URL, issue/owner.

## Suggested implementation week

1. Establish baseline CI, migration and the smoke environment.
2. Exercise services, registry pulls, network security and cleanup.
3. Exercise cancellation, restart, leases, approvals and locks.
4. Exercise S3, artifacts, Git filters, permissions and upgrades.
5. Complete HTTPS proxy, Compose and Debian package smoke tests.
6. Rerun regressions and review the evidence before the maintainer decides whether to merge and tag.

## After merge and v0.3.0 — extended testing, not PR blockers

- [ ] Deploy exact v0.3.0 images/.deb from JFrog to disposable homelab VMs.
- [ ] Run echo pipelines: success, failure, cancel, timeout, parallel jobs, manual approvals and dependencies.
- [ ] Integration test with PostgreSQL/Redis service containers, including concurrency and cleanup.
- [ ] JFrog private build/service image pulls, build and push from a dedicated trusted runner.
- [ ] Ansible SSH to disposable Ubuntu VM: idempotency, failure, cancellation and secret masking.
- [ ] Fetch least-privileged test secret from Infisical; create/reconcile/remove disposable Technitium DNS record.
- [ ] Test protected environment approval, deployment, health, unknown lock recovery and rollback-as-new-run.
- [ ] Periodically restart runner/server/proxy, interrupt network, simulate S3 failure; monitor duplicate side effects, stuck leases, orphan containers/networks, locks, checksum failures and reconnect latency.
- [ ] Collect results for 7–14+ days; issues go into **v0.3.x stabilization** backlog. Fix in separate PRs and publish v0.3.1+ patch releases, without rewriting v0.3.0.

## Release evidence table

| Gate / scenario | Commit / artifact digest | Result | Evidence URL | Issue / owner |
|---|---|---|---|---|
| Fresh PostgreSQL and upgrade from the variable schema | Combined candidate | PASS | Migration readiness, protected variables, restore into a fresh database and rejection of the old pre-release schema | Final remote CI still required |
| PostgreSQL and Redis service smoke | Combined candidate | PASS | Real Docker, aliases, readiness and internal network. Cleanup verified after success, job failure, cancellation and service startup timeout | Private pull failure and runner restart with active services remain open |
| Cancel/restart + leases | Combined candidate | PASS | Integration suite covers lease handling, cancellation and process restart with a running Docker job | Restart with active sidecars still needs its own acceptance check |
| S3 TLS upload, multipart and local migration | Combined candidate | PASS | Real SeaweedFS 4.57 with fixture credentials and trusted TLS. Read-back checksums and retained local source verified | Failure injection and the release bucket remain open |
| HTTPS reverse-proxy smoke | Combined candidate | PASS | Local trusted proxy with direct runner HTTP disabled. Browser registration, heartbeat, job cancellation, retry, live logs and download exercised | Production proxy and webhook delivery on the release environment remain open |
| Approval and environment lock | Combined candidate | PASS | PostgreSQL leaves an unapproved deployment unleased, then serializes two approved deployments of the same environment | Production proxy and restart acceptance remain open |
| Environment secret access and redaction | Combined candidate | PASS | PostgreSQL leases confirm protected-only delivery, log masking and rotation conflict while active | Production proxy acceptance remains open |
| Environment and infrastructure screens | Combined candidate | PASS | Browser smoke created and archived an environment and loaded network and storage settings | Uses a disposable local instance |
| Debian runner package upgrade | Source-built amd64 packages | PASS | Debian 13 container upgraded from main to the combined candidate with dpkg. Runner version, identity file contents, owner and mode checked | Published packages and systemd service restart on a host remain open |
| Merge main + tag v0.3.0 | | NOT DONE | | |
| Post-release Ansible/Infisical/Technitium | | NOT RUN | | |
| Post-release soak 7–14+ days | | NOT STARTED | | |

## Separate future PRs (not required for v0.3.0 unless a release-blocking dependency emerges)

Pull request event delivery; job outputs; retry policies; caches; richer expressions; native Infisical/JFrog integration; Kubernetes executor; multi-server HA; enforcement of `restricted` network policy beyond documented fail-closed behavior.

**References:** PR #10, `docs/deployment.md`, `docs/adr/0021-deployments-and-execution.md`, `docs/pipeline/specification.md`. No acceptance test is marked passed without execution evidence.
