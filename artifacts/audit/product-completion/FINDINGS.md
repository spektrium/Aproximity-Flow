# Findings

SHA baseline: `d04c4ac894fb63200940c959c15a4727966e2d25`.

Каждый пункт ниже подтверждён чтением текущего кода. Статус обновляется после исправления.

## F-01 Play/Retry operator is not the execution subject

- severity: high
- component: `internal/engine/store.go` `Play`, `RetryJob`, `executionAllowed`; `internal/deploy/store.go` `place`, `Credentials`
- evidence: Play and Retry authorize the session actor. Lease and Start call `executionAllowed`, which joins `pipeline_runs.created_by`. Deploy placement and credentials use the same initiator.
- root cause: the schema stores one run initiator and no operator on the job or attempt.
- fix: persist `operator_id` on the job and attempt; re-check both initiator and operator before lease, Start, and credential issue.
- regression: integration test that revokes the Play operator after queueing and expects `access_revoked`.
- status: open at baseline

## F-02 environment_access survives project revoke and re-grant

- severity: high
- component: `internal/identity/org.go` `RevokeProject`, `RemoveMember`; `internal/deploy/store.go` environment grant lookup
- evidence: revoke deletes `project_memberships` only. `environment_access` rows remain and apply again after the project role is granted back.
- root cause: environment grants are not lifecycle-bound to project membership.
- fix: delete user `environment_access` rows for the project or organization when membership is revoked.
- regression: grant deploy, revoke project role, re-grant write, assert deploy is denied until a new environment grant.
- status: open at baseline

## F-03 Custom role catalog is four CI actions

- severity: high
- component: `internal/identity/permissions.go`, `migrations/00031_hierarchy.sql` CHECK, Access UI catalog
- evidence: delegated list and database CHECK contain only run/retry/cancel/manual.
- root cause: hierarchy landed with a minimal catalog.
- fix: schema 32 expands the CHECK; application catalog lists delegable operations and keeps secret values, runner management, and platform administration non-delegable.
- regression: create a custom role with `secret.manage` and `pipeline.write`; reject `runner.manage` and `platform.admin`.
- status: open at baseline

## F-04 Group manager receives project maintainer rights

- severity: high
- component: `migrations/00031_hierarchy.sql` `project_sources`
- evidence: `builtin='manager'` maps to role `admin`, which includes secrets, state, and protected run.
- root cause: manager was folded into the project admin role.
- fix: map manager to `write` plus structure management already enforced in `ChangeAccess`. Document the compatibility change for the experimental hierarchy.
- regression: group manager can edit a child group and cannot read state or manage secrets.
- status: open at baseline

## F-05 Hierarchy activation is a PostgreSQL runtime parameter

- severity: medium
- component: `internal/identity/hierarchy.go`, SQL views, docs
- evidence: Go reads `ConnConfig.RuntimeParams["aflow.hierarchy"]`. Views read `current_setting('aflow.hierarchy')`.
- root cause: experimental rollout used a DSN parameter.
- fix: keep the DSN parameter and add `AFLOW_HIERARCHY=on` applied on every pool connection. Do not enable by default.
- regression: pool opened with the env var sees hierarchy; default pool does not.
- status: open at baseline

## F-06 Audit API returns at most 100 rows and has no cursor

- severity: medium
- component: `internal/identity/access_http.go`, `AuditView.vue`
- evidence: `LIMIT 100`, no page token, UI loads one page.
- root cause: first audit screen shipped without pagination.
- fix: cursor pagination, stable sort, keep filters.
- regression: insert more than one page and walk `next_cursor`.
- status: open at baseline

## F-07 Impact preview loads at most 10 000 subject-project pairs

- severity: medium
- component: `internal/identity/hierarchy.go` `snapshot`
- evidence: `LIMIT 10001` then `ErrConflict` above 10 000.
- root cause: preview materializes the full map in memory.
- fix: stream rows, hash the snapshot, return a bounded sample of changed pairs plus names.
- regression: preview still detects a grant change; oversized orgs return a digest instead of unbounded maps.
- status: open at baseline

## F-08 System status shows schema_phase 00

- severity: medium
- component: `internal/platform/health`, `SystemStatus.vue`, `platform_meta.schema_phase`
- evidence: readiness exposes `phase` from `platform_meta`, initialized to `00` and never updated. Goose version is 31.
- root cause: phase 00 readiness signal was reused as the schema display.
- fix: keep `phase` for compatibility and add Goose version, required version, migration state, revision, channel, runner protocol, and Module ABI.
- regression: readiness JSON includes `schema.version` equal to the applied Goose version.
- status: open at baseline

## F-09 Schedules have runtime and no product control plane

- severity: medium
- component: `internal/compiler/schedules.go`, `internal/engine/schedule.go`, router
- evidence: no HTTP handlers; feature `schedules` is planned; `/schedules` is unavailable.
- root cause: UI was deferred.
- fix: list/pause/resume/run-now API and project page. YAML remains the source of cron, timezone, and ref. Pause is an operational flag so a later YAML save does not have to be the only control.
- regression: pause stops ticks; resume restores them; YAML remains authoritative for the expression.
- status: open at baseline

## F-10 Queue diagnostics report one reason

- severity: medium
- component: `internal/engine/diagnostics.go`, job JSON
- evidence: SQL `CASE` returns the first matching category. UI shows that one string.
- root cause: diagnostics were added as a single category.
- fix: return `queue_reasons` with every current blocking factor, keep `queue_reason` as the primary category, include wait duration.
- regression: a queued job with offline matching runners reports the offline factor.
- status: open at baseline

## F-11 Pull request trigger is compile-only

- severity: medium
- component: compiler warning, git webhook admission
- evidence: warning `pull_request_not_delivered`; webhook handles push only.
- root cause: delivery was never implemented.
- fix: keep the trigger unsupported, make the compiler warning and UI state that an automatic pull request pipeline will not start. Do not implement a partial runtime in this change.
- regression: compile still warns; webhook still does not start a PR run.
- status: accepted limitation, documentation and UI must stay explicit

## F-12 Release validate compares tag to CHANGELOG with no diagnostic

- severity: high
- component: `scripts/github/version.sh`, `v0.3.6` run 50286168074
- evidence: `test "$(awk ...)" = "${version%%-*}"` exits 1 with no expected/actual message.
- root cause: fail-closed check without operator diagnostics. Tag `v0.3.6` was created while CHANGELOG still started at 0.3.5.
- fix: print expected version, actual heading, tag, commit, and channel; write a job summary; keep the check.
- regression: `version.sh v0.3.6` fails with both versions named. This change does not retag or publish.
- status: open at baseline

## F-13 Release is undrafted before anonymous GHCR pull

- severity: high
- component: `scripts/github/publish.sh` `finish`
- evidence: `gh release edit --draft=false` runs before `anon_digest`. `plan.sh` says publish the draft only after anonymous pull succeeds.
- root cause: finish order drifted from the publication plan.
- fix: verify anonymous pull of indexes and platform layers, then undraft.
- regression: policy test `anonymous pull` must not record a draft=false edit.
- status: open at baseline

## F-14 Stable aliases consider every stable git tag

- severity: medium
- component: `publish.sh` `stable_versions`
- evidence: newest stable tag wins even if that tag never published images.
- root cause: tag list is used as the publication set.
- fix: consider only versions that have a published GitHub Release with assets, or the version currently being published.
- regression: a failed higher tag does not block `latest` for a completed lower release.
- status: open at baseline

## F-15 Package rehearsal path filter misses release inputs

- severity: medium
- component: `.github/workflows/docs.yml`
- evidence: rehearsal watches a subset of Dockerfiles and scripts. `cmd/`, `internal/release`, Debian packaging, CHANGELOG, and Compose are absent.
- root cause: filter was written for the first packaging paths.
- fix: include the remaining release inputs.
- status: open at baseline

## F-16 Infisical / external secrets are not implemented

- severity: info
- component: ROADMAP, issue #13
- evidence: no provider package; secrets are encrypted project variables.
- fix: write an integration plan that follows the ACL model. Do not implement the provider in this change.
- status: deferred
