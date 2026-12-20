# Findings

Baseline SHA: `d04c4ac894fb63200940c959c15a4727966e2d25`.
Checks in this change ran on the working tree of `cursor/product-completion-acl-release-3919`. Checked commit: `cf01df5fa28b55ac5b581f0befb28c9cd08297fe`. Implementation commit: `4b75950a012c4d865c35f8ed07018c28fea56675`.

Each item was rechecked against current code. Status is the state after this change.

## F-01 Play/Retry operator is not the execution subject

- severity: high
- component: `internal/engine/store.go` `Play`, `RetryJob`, `executionAllowed`; `internal/deploy/store.go`
- evidence: Play and Retry authorized the session actor. Lease and Start previously joined `pipeline_runs.created_by` only.
- root cause: the schema stored one run initiator and no operator on the job or attempt.
- fix: schema 32 stores `job_runs.operator_id`, `operator_action`, `queued_at` and copies operator and initiator onto the attempt. Lease, Start, and deploy credentials re-check initiator and operator.
- regression: `TestPlayOperatorRevocationBlocksLease`
- status: fixed

## F-02 environment_access survives project revoke and re-grant

- severity: high
- component: `internal/identity/org.go` `RevokeProject`, `RemoveMember`
- evidence: revoke deleted `project_memberships` only. `environment_access` rows remained.
- root cause: environment grants were not lifecycle-bound to project membership.
- fix: revoke and member removal delete user `environment_access` rows for that project or organization.
- regression: `TestEnvironmentGrantDoesNotReturnAfterProjectRegrant`
- status: fixed

## F-03 Custom role catalog is four CI actions

- severity: high
- component: `internal/identity/permissions.go`, `migrations/00032_acl_runtime.sql`
- evidence: the previous delegated list and CHECK contained only run/retry/cancel/manual.
- root cause: hierarchy landed with a minimal catalog.
- fix: schema 32 expands the CHECK. The catalog lists delegable operations. Secret values, `runner.manage`, and `platform.admin` stay non-delegable.
- regression: `TestExpandedCustomRoleAndRejectedSystemGrant`, `internal/identity/permissions_test.go`
- status: fixed

## F-04 Group manager receives project maintainer rights

- severity: high
- component: `migrations/00031_hierarchy.sql` `project_sources`
- evidence: `builtin='manager'` mapped to role `admin`.
- root cause: manager was folded into the project admin role.
- fix: schema 32 maps manager to `write` plus `group.manage`. Secrets, state, and protected run stay with maintainer.
- regression: `TestGroupManagerIsNotProjectMaintainer`
- status: fixed. This changes experimental hierarchy semantics. Direct project roles are unchanged.

## F-05 Hierarchy activation is a PostgreSQL runtime parameter

- severity: medium
- component: `internal/platform/db/migrate.go`, SQL views
- evidence: views read `current_setting('aflow.hierarchy')`.
- root cause: experimental rollout used a DSN parameter.
- fix: keep the DSN parameter and apply `AFLOW_HIERARCHY=on` on every pool connection. Hierarchy stays off by default.
- regression: hierarchy integration tests open the pool with `aflow.hierarchy=on`. Default pools stay off.
- status: fixed as a managed switch. The acceptance matrix passed. Default remains off until the owner enables it.

## F-06 Audit API returns at most 100 rows and has no cursor

- severity: medium
- component: `internal/identity/access_http.go`, `AuditView.vue`
- evidence: previous handler used `LIMIT 100`.
- root cause: first audit screen shipped without pagination.
- fix: cursor pagination, filters, stable newest-first sort, and admin CSV export of at most 1000 rows.
- regression: `TestAuditCursorWalksPastOnePage`, `TestAuditCSVExportStaysAdminScoped`
- status: fixed for pagination, filters, and export. Automatic retention deletion is not implemented. See KNOWN-LIMITATIONS.

## F-07 Impact preview loads at most 10 000 subject-project pairs

- severity: medium
- component: `internal/identity/hierarchy.go` `snapshot`
- evidence: previous code used `LIMIT 10001` then `ErrConflict`.
- root cause: preview materialized the full map in memory.
- fix: stream rows, hash a digest, return a bounded sample of named pairs, and include pair counts. Confirmation uses the digest.
- regression: hierarchy change tests still require a matching confirm token.
- status: fixed for bounded processing. The UI sample is truncated above 200 named pairs.

## F-08 System status shows schema_phase 00

- severity: medium
- component: `internal/platform/health`, `SystemStatus.vue`
- evidence: readiness exposed `phase` from `platform_meta`, initialized to `00`. Goose version was 31.
- root cause: phase 00 readiness signal was reused as the schema display.
- fix: keep `phase` and add Goose version, required version, migration state, revision, channel, runner protocol, and Module ABI.
- regression: `TestMigrationReadinessRollback`, `web/e2e/status.spec.ts`
- status: fixed

## F-09 Schedules have runtime and no product control plane

- severity: medium
- component: `internal/engine/schedule.go`, `schedules_http.go`, `SchedulesView.vue`
- evidence: no HTTP handlers; `/schedules` was unavailable.
- root cause: UI was deferred.
- fix: list, pause, resume, run-now, skip reason, and recent starts. YAML remains the source of cron, timezone, and ref. Pause is an operational flag. `misfire=skip` is unchanged.
- regression: `TestPausedScheduleIsSkipped`
- status: fixed for the control plane. Create and edit still happen by saving YAML.

## F-10 Queue diagnostics report one reason

- severity: medium
- component: `internal/engine/diagnostics.go`, `JobInspector.vue`
- evidence: SQL returned the first matching category.
- root cause: diagnostics were added as a single category.
- fix: `queue_reasons` lists current blocking factors. `queue_wait_ms` reports wait duration. Runner names stay hidden.
- regression: `TestQueueReasonsFollowRunnerStateWithoutNamingRunners`, `TestQueuedJobReportsWaitDuration`
- status: fixed

## F-11 Pull request trigger is compile-only

- severity: medium
- component: compiler warning, git webhook admission, `ConfigurationView.vue`
- evidence: warning `pull_request_not_delivered`; webhook handles push only.
- root cause: delivery was never implemented.
- fix: keep the trigger unsupported. Compiler warning and UI state that an automatic pull request pipeline will not start.
- regression: compile still warns; webhook still does not start a PR run.
- status: accepted limitation

## F-12 Release validate compares tag to CHANGELOG with no diagnostic

- severity: high
- component: `scripts/github/version.sh`, `v0.3.6` run 50286168074
- evidence: the check exited 1 with no expected/actual message.
- root cause: fail-closed check without operator diagnostics. Tag `v0.3.6` was created while CHANGELOG still started at 0.3.5.
- fix: print expected version, actual heading, tag, commit, and channel; write a job summary; keep the check. This change does not retag or publish.
- regression: `scripts/github/policy_test.sh`
- status: fixed. CHANGELOG still starts at 0.3.5 until the owner chooses the next version.

## F-13 Release is undrafted before anonymous GHCR pull

- severity: high
- component: `scripts/github/publish.sh` `finish`
- evidence: `gh release edit --draft=false` previously ran before anonymous pull.
- root cause: finish order drifted from the publication plan.
- fix: verify assets, anonymous index pull, and platform layers, then undraft.
- regression: policy test `anonymous pull`
- status: fixed in scripts. Live GHCR publication was not executed.

## F-14 Stable aliases consider every stable git tag

- severity: medium
- component: `publish.sh` `stable_versions`
- evidence: newest stable tag could win even if that tag never published images.
- root cause: tag list was used as the publication set.
- fix: consider published non-draft, non-prerelease GitHub Releases.
- regression: policy tests for alias promotion
- status: fixed in scripts. Live alias promotion was not executed.

## F-15 Package rehearsal path filter misses release inputs

- severity: medium
- component: `.github/workflows/docs.yml`
- evidence: rehearsal watched a subset of Dockerfiles and scripts.
- root cause: filter was written for the first packaging paths.
- fix: include Debian packaging, `cmd/cli`, `cmd/runner`, `cmd/server`, `internal/release`, CHANGELOG, Compose, OpenAPI, install and upgrade docs.
- status: fixed

## F-16 Infisical / external secrets are not implemented

- severity: info
- component: ROADMAP, issue #13
- evidence: no provider package; secrets are encrypted project variables.
- fix: integration plan only. See KNOWN-LIMITATIONS.
- status: deferred

## F-17 Custom roles still include implicit Viewer access

- severity: medium
- component: `project_sources` `coalesce(b.builtin,'read')`
- evidence: a custom role binding without a builtin still receives project role `read`.
- root cause: the first catalog added CI actions on top of Viewer.
- fix: documented. Existing custom-role semantics were not changed, because that would remove read access from current assignments without a migration.
- status: open limitation

## F-19 Custom-role grants were ignored by several services

- severity: high
- component: `internal/tfstate`, `internal/deploy/catalog.go`, `internal/variables`, `internal/artifacts`, `internal/engine/trust.go`, `internal/engine/project_storage.go`
- evidence: after the catalog expansion, those services still called `RoleAllows` or `CanWriteProject` on the folded project role. A custom role with `secret.manage` or `state.manage` could not perform the operation.
- root cause: catalog and CHECK were expanded before every service switched to `Project.Allows`.
- fix: services now evaluate the built-in role together with delegated permissions. Secret writes require `secret.manage`. Variable writes require `variable.manage`.
- regression: `TestExpandedCustomRoleAndRejectedSystemGrant` creates a secret, environment, and state with the custom role and confirms a Viewer cannot create a secret.
- status: fixed

## F-20 UI still gated custom-role actions by built-in role

- severity: high
- component: `web/src/pages/ConfigurationView.vue`, `PipelinesView.vue`, `ProjectVariablesView.vue`, `EnvironmentsView.vue`, `InfrastructureStatesView.vue`, `ProjectStorageView.vue`, `ArtifactsView.vue`
- evidence: after the catalog expansion, several screens still used `canManage(role)` or `role === 'write'`. A custom role with `pipeline.write` or `secret.manage` could be refused by the button even when the API allowed the operation.
- root cause: the UI kept the folded project role as the write check.
- fix: screens now call `allows(project, permission)` against the resolved permission list returned by the project API.
- regression: `web/src/api/identity.allows.test.ts`
- status: fixed

## F-21 System status and capability labels mixed raw values into RU

- severity: low
- component: `SystemStatus.vue`, `messages.ts`, `AuditView.vue`, `ConfigurationView.vue`
- evidence: RU status showed `current`, `dev`, raw capability ids, and an ISO timestamp. The pull request warning rendered `Warning :` with an empty job name.
- root cause: new status fields and older capability ids were displayed without locale labels.
- fix: translate migration state, channel, capability names, audit results, and format the process time. The warning omits an empty job name.
- status: fixed

## F-18 Audit retention is not an automatic job

- severity: low
- component: audit API
- evidence: events remain until an operator deletes them outside the product.
- fix: export and pagination exist. No destructive retention job was added.
- status: open limitation

## F-22 Resolved catalog dropped delegated environment and audit grants

- severity: high
- component: `internal/identity/permissions.go` `projectCatalog`
- evidence: `environment.deploy` and `environment.approve` were in `delegated` and absent from `projectCatalog`. Resolve rebuilt `Permissions` from the catalog only.
- root cause: the catalog used by API and UI lagged the delegated list.
- fix: add the missing permissions to `projectCatalog`. Keep `project.members.manage` and `group.manage` off the folded project-admin role, then append them for organization managers.
- regression: `TestResolvedCatalogKeepsEnvironmentAndAuditGrants`, `TestProjectMembersStayWithOrganizationManagers`
- status: fixed

## F-23 Project audit.read had no scoped API

- severity: high
- component: `internal/identity/access_http.go`, `AuditView.vue`
- evidence: only `GET /api/v1/admin/audit` existed. Ordinary users must not receive system audit.
- root cause: audit was implemented as a platform screen.
- fix: add `GET /api/v1/projects/{id}/audit` for a visible project with `audit.read`. Keep system audit on the admin route.
- regression: `TestProjectAuditStaysScoped`
- status: fixed

## F-24 Last hierarchical source left environment grants

- severity: high
- component: `internal/identity/hierarchy.go`
- evidence: revoke of a direct project role already cleared `environment_access`. Revoke of the last group binding did not.
- root cause: cleanup ran on membership tables, not on effective membership after hierarchy changes.
- fix: after an access change, delete user environment grants that have no remaining effective membership. Organization owners and admins keep theirs.
- regression: `TestHierarchyActorOperationScopeMatrix`
- status: fixed

## F-25 Retry reused the previous operator for the deployment gate

- severity: high
- component: `internal/engine/store.go` `RetryJob`
- evidence: the gate could still see the old `operator_id`.
- root cause: operator attribution was written after placement.
- fix: write the current operator before `Deploy.Retry`.
- regression: `TestRetryUsesTheNewOperatorForDeploy`
- status: fixed

## F-26 Pause between schedule read and reserve still started a run

- severity: medium
- component: `internal/engine/store.go` occurrence reservation
- evidence: the due row was selected with `active AND NOT paused`, then reserved without rechecking pause.
- root cause: reservation used snapshot identity only.
- fix: reservation requires `active AND NOT paused`.
- regression: `TestPauseBetweenReadAndReserveDoesNotStart`
- status: fixed

## F-27 Manual Git schedule did not resolve the current ref

- severity: medium
- component: `internal/engine/schedules_http.go`
- evidence: run-now reused stored schedule metadata without resolving the Git ref or binding the definition file.
- root cause: manual start skipped the launch contract used by other Git runs.
- fix: resolve the ref, bind the definition through `bindScheduleSource`, then call `CreateRun`.
- regression: `TestManualGitScheduleResolvesCurrentRef`
- status: fixed

## F-28 Publication treated incomplete Releases as finished distributions

- severity: high
- component: `scripts/github/publish.sh`
- evidence: Latest ignored the current version, a published Release without assets counted as stable, and anonymous verification stopped at the manifest. Saved registry credentials could satisfy the anonymous check.
- root cause: publication success was inferred from tags and manifests.
- fix: require assets, include the current version when choosing Latest, pull anonymous layers with an empty authfile, and keep aliases behind a complete set.
- regression: `scripts/github/policy_test.sh` cases for a newer stable, source-only Release, missing blob, rerun, and partial publication
- status: fixed in scripts. Live GHCR publication was not executed.
