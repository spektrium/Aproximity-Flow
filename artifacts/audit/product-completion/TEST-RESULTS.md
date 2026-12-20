# Test results

Baseline: `d04c4ac894fb63200940c959c15a4727966e2d25`.
Working branch: `cursor/product-completion-acl-release-3919`.
Checked commit: `4b75950a012c4d865c35f8ed07018c28fea56675`.

Environment: Go 1.27.5, Node 22.24.0, PostgreSQL 16.16, Docker 29.1.3, Chrome at `/usr/local/bin/google-chrome`.

## GitHub Actions on `b68d87a417b571335fd1da891acc38cafa378703`

All 8 checks succeeded: `go`, `web`, `browser`, `images`, `security`, `workflows`, `documentation / verify`, and `rehearsal / build` (job 156298761791, run 50652874211).

The rehearsal built candidate `0.3.5-rc.1` without publishing. Logs show:

- Compose smoke PASS
- Debian metadata checks passed
- amd64 systemd acceptance: `install=PASS`, `purge=PASS`, `cleanup=PASS`
- Trivy recorded vulnerability reports for server, runner, and docs on amd64 and arm64
- Syft 1.58.0 wrote SPDX files, including `sbom.spdx.json: OK`

Those GitHub results apply to `b68d87a`, not to `4b75950`.

## Local checks on the working tree that became `4b75950`

| Check | Result |
| --- | --- |
| `gofmt -l` | clean |
| `go test ./...` | pass |
| `go vet ./...` | pass |
| `go test -race` identity, engine, deploy, artifacts, tfstate, variables, compiler, git | pass |
| `go test -tags=integration ./tests/integration` | pass, 326.785s, PostgreSQL and Docker |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm test` | 58 Vitest tests pass |
| `npm run build` and `npm run build:preview` | pass |
| `make web-api` | generated schema stayed stable |
| Playwright with `AFLOW_E2E_RUNNER` and Ansible image | 36 passed in 2.7m |
| `scripts/docs/check.sh` | pass |
| `scripts/ci/validate-config.sh source` | pass |
| `bash scripts/github/policy_test.sh` | pass |
| `bash scripts/github/test.sh` | pass |
| `shellcheck -S warning scripts/github/*.sh` | pass |
| `actionlint` | pass |
| `npm audit --omit=dev` | 0 vulnerabilities |
| Signed-in browser pass as admin and as a project reader | pass on desktop and 390 px |

A first Playwright rerun failed with login 429 after earlier browser checks. The E2E server was restarted to clear the in-memory limiter, then the same 36 tests passed. No test was disabled.

## Regression tests for this change

| Fix | Regression |
| --- | --- |
| Catalog keeps delegated deploy, approve, and audit | `TestRoleAllowsSplitsRunFromDeploy`, `TestResolvedCatalogKeepsEnvironmentAndAuditGrants` |
| Scoped project audit; system audit stays admin-only | `TestProjectAuditStaysScoped`, `TestAuditCSVExportStaysAdminScoped` |
| Member and group management stay with organization managers | `TestProjectMembersStayWithOrganizationManagers` |
| Last hierarchical source revoke clears environment grants | `TestHierarchyActorOperationScopeMatrix` |
| Retry uses the new operator | `TestRetryUsesTheNewOperatorForDeploy` |
| Reader navigation and denied project audit | `web/src/App.test.ts` |
| Two-organization matrix, hierarchy off, 31→32, dump restore | `TestHierarchyActorOperationScopeMatrix`, `TestSchema31UpgradeAndHierarchyRestore` |
| Pause between read and reserve | `TestPauseBetweenReadAndReserveDoesNotStart` |
| Manual Git schedule resolves the current ref | `TestManualGitScheduleResolvesCurrentRef` |
| Latest, source-only Release, missing blob, rerun, partial publication | `scripts/github/policy_test.sh` |

## Not run on this SHA

| Check | Reason |
| --- | --- |
| GitHub Actions | not pushed yet when this local run finished |
| gitleaks, govulncheck, Trivy, Syft | not installed locally; they passed on GitHub for `b68d87a` |
| Multi-arch OCI rehearsal, DEB, systemd | not executed locally; they passed in the `b68d87a` rehearsal |
| Native arm64 execution | this machine is amd64 |
| Anonymous GHCR pull of a published package | no publication was requested |
| Backup and restore of a live installation | schema dump/restore ran in integration tests |

No existing test was disabled or weakened to obtain a pass.
