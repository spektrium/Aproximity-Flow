Checked commit: `e6744617dfd4d4d9bd5cd3089316890c53a75a5b`.

# Final readiness

This change does not assign a version, create a tag, publish a release, or merge to `main`.

## Verdicts

| Area | Verdict | Why |
| --- | --- | --- |
| ACL readiness | PARTIAL | Catalog, runtime recheck, and revoke fixes landed. Hierarchy stays experimental and off. Custom roles still include implicit Viewer read. |
| Feature completeness | PARTIAL | Schedules UI, queue reasons, and status fields work. Pull request delivery, analytics, and Infisical remain unimplemented. |
| UI readiness | PARTIAL | Changed screens work in EN/RU and light/dark. Native selects and browser date placeholders remain. |
| Runtime readiness | PARTIAL | Full integration and Playwright passed. Live backup restore, systemd, and independent install were not accepted here. |
| Security readiness | PARTIAL | Targeted HTTP and integration checks passed, including two organizations. A generated Actor × Operation matrix and live GHCR checks were not run. |
| Release build readiness | PARTIAL | Validation diagnostics and policy tests passed. Image rehearsal, SBOM scanners, and DEB acceptance were not run in this turn. |
| Live publication readiness | NOT READY | No tag, no publication, and `v0.3.6` remains unpublished by design. |
| Public installation readiness | NOT READY | Public GHCR, native arm64, systemd, and an independent install remain owner acceptance. |

No overall READY is claimed.

## What was broken or unfinished

- Play/Retry authorized the operator, then lease and Start used only the run initiator.
- Revoking a project role left `environment_access` rows that returned after re-grant.
- Custom roles accepted four CI permissions, and several services ignored delegated grants.
- Group manager received project maintainer rights.
- Audit returned at most 100 rows. Impact preview stopped at 10 000 pairs.
- System status showed legacy phase `00` instead of the Goose version.
- Schedules ran in the engine with no product API or screen.
- Queue diagnostics reported one reason.
- `v0.3.6` failed because CHANGELOG still started at 0.3.5 and the check printed no expected or actual version.
- Publication undrafted a release before anonymous GHCR pull.

## What now works end to end

- Schema 32 stores operator attribution and rechecks initiator and operator at lease and Start.
- Environment grants are removed with project revoke and organization member removal.
- Delegated custom-role permissions are enforced by the services and the UI.
- Group manager is project write plus `group.manage`.
- Audit supports cursor pagination, filters, and admin CSV export.
- System status shows Goose version 32, required schema, migration state, revision, channel, runner protocol, and Module ABI.
- Project schedules can be listed, paused, resumed, and run. YAML remains the source of cron, timezone, and ref.
- Queue inspector shows every current blocking reason and wait duration.
- Release validation prints expected and actual values. Publication stays draft until anonymous pull succeeds.

## Migrations

`migrations/00032_acl_runtime.sql`. The server requires schema 32. Down refuses a populated hierarchy, expanded custom roles, or operator rows.

## Owner instructions

Follow `OWNER-CHECKLIST.md`. Keep hierarchy off until the security matrix is accepted on an isolated copy. Choose the next version, update CHANGELOG, merge, then create a new tag. Do not move `v0.3.3`, `v0.3.5`, or `v0.3.6`.
