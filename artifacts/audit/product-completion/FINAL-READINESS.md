Checked commit: `cf01df5fa28b55ac5b581f0befb28c9cd08297fe`. Implementation commit: `4b75950a012c4d865c35f8ed07018c28fea56675`.

# Final readiness

This change does not assign a version, create a tag, publish a release, or merge to `main`.

## Verdicts

| Area | Verdict | Why |
| --- | --- | --- |
| ACL readiness | PARTIAL | Delegated `environment.deploy`, `environment.approve`, and `audit.read` survive resolve. Project audit is scoped. System audit stays platform-admin only. Custom roles still include implicit Viewer read. |
| Feature completeness | PARTIAL | Schedules, queue reasons, and status fields work. Pull request delivery, analytics, and Infisical remain unimplemented. |
| UI readiness | PARTIAL | Shared selects and date fields use the app control styles. Reader navigation hides inapplicable sections. Native `datetime-local` still uses the browser calendar. |
| Runtime readiness | PARTIAL | Full local integration and Playwright passed. All 8 GitHub Actions on `cf01df5` succeeded, including rehearsal, Trivy, SBOM, and amd64 systemd. A live installation restore and native arm64 remain owner acceptance. |
| Security readiness | PARTIAL | The two-organization Actor × Operation × Scope matrix, last hierarchical revoke, and scoped audit passed. Live GHCR publication was not executed. |
| Release build readiness | PARTIAL | Policy tests cover Latest, source-only releases, missing blobs, reruns, and partial publication. GitHub rehearsal on `cf01df5` built `0.3.5-rc.1` without publishing. Live image publication was not executed. |
| Live publication readiness | NOT READY | No tag, no publication, and `v0.3.6` remains unpublished by design. |
| Public installation readiness | NOT READY | Public GHCR, native arm64, and an independent install remain owner acceptance. amd64 systemd passed in the `cf01df5` rehearsal. |

No overall READY is claimed.

## What was broken or unfinished

- `environment.deploy` and `environment.approve` were delegable, then dropped by `projectCatalog` during resolve.
- `audit.read` had no project-scoped HTTP API. System audit must stay unavailable to ordinary users.
- `project.members.manage` and `group.manage` did not match the HTTP handlers.
- Revoking the last hierarchical source left `environment_access` rows.
- Retry could keep the previous `operator_id` when the deployment gate ran.
- Workspace navigation showed sections the signed-in user could not use.
- Schedule reservation ignored a pause that arrived after the due row was read.
- Manual Git schedule runs did not resolve the current ref through the existing launch contract.
- Publication treated a source-only Release as a finished distribution, marked Latest incorrectly, and checked only the anonymous manifest.
- Shared selects and date fields still used browser chrome. Groups could appear twice.

## What now works end to end

- Resolve keeps delegated environment and audit grants. Organization managers still receive member and group management after resolve.
- `GET /api/v1/projects/{id}/audit` requires a visible project and `audit.read`. `GET /api/v1/admin/audit` stays platform-admin only.
- Revoking the last hierarchical source removes leftover user environment grants.
- Play and Retry write the current operator before the deployment gate.
- Ordinary users see only applicable workspace and project sections. A denied project audit page shows Access denied without filters or export.
- Occurrence reservation requires `active AND NOT paused`. Manual Git schedules resolve the ref, bind the definition, and call `CreateRun`.
- Publication chooses Latest from published Releases that have assets, pulls anonymous layers with an empty authfile, and recovers from a partial write.
- Hierarchy stays off unless `AFLOW_HIERARCHY=on` or `aflow.hierarchy=on`. The acceptance matrix passed with the switch on in tests.

## Migrations

`migrations/00032_acl_runtime.sql`. The server requires schema 32. Down refuses a populated hierarchy, expanded custom roles, or operator rows. `TestSchema31UpgradeAndHierarchyRestore` keeps direct assignments across 31→32 and restores effective hierarchy rights from `pg_dump`.

## Owner instructions

Follow `OWNER-CHECKLIST.md`. Keep hierarchy off until the owner accepts the matrix on an isolated copy. Choose the next version, update CHANGELOG, merge, then create a new tag. Do not move `v0.3.3`, `v0.3.5`, or `v0.3.6`.
