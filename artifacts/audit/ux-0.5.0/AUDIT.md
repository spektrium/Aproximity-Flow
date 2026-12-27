# UX audit 0.5.0

Base: `17591dbb7e879d34213ca4f403de0fba663648f9` (`main`, merge PR #95).
Branch: `cursor/ux-design-overhaul-0.5.0-cd8d`.

## Inventory

The repository contained 499 image files. They are not 499 current product screens. Relevant current sets:

- `docs/assets/screenshots/`: 13 tour screens, recaptured from the live redesigned UI.
- `artifacts/audit/post-0.4.0-operational-polish/screenshots/`: 36 screens after PR #95. Horizontal DAG and run-detail approval panel are current.
- `artifacts/audit/release-0.4.0/screenshots/`: 10 release screens.
- Other audit folders are historical, language/size duplicates, brand, or mockups.

Live baseline screenshots from the starting UI are in `screenshots/before/`. Live redesigned screenshots are in `screenshots/after/`.

## Problems confirmed on the live app

| Severity | Route | Problem | Status |
|---|---|---|---|
| P1 | `/` | Organization switcher, organization in the header and every project row, duplicate run navigation, large empty chart | Fixed |
| P1 | `/pipelines#configurations` | Empty global Configurations asking to pick a project | Fixed: Definitions asks for a project, then opens that project's documents |
| P1 | project sidebar | Runs, YAML, schedules, variables, secrets, and modules mixed without definition / run / input / resource grouping | Fixed |
| P1 | `/pipelines/:id` | Five-job DAG clipped at 1280 and sparse at 2560; numbered columns; jobs list duplicated under the graph | Fixed for the five-job chain at 1280 / 1440 / 2560 |
| P1 | `/pipelines/:id` | Approval panel above the graph pushed the DAG below the fold; long technical IDs first | Fixed: approval lives in the waiting job inspector |
| P2 | `/admin/runners` | Large KPI cards before the runner table | Reduced to a compact capacity row |
| P2 | several forms | Native selects and icon-only actions | Partial: remaining native selects stay on a few admin and filter controls |
| P2 | `/projects/:id` | Organization card on a single-organization install | Fixed |
| P3 | `/pipelines/:id` at 390 | Second DAG node can sit past the first viewport; the graph scrolls inside its container | Residual |
| P3 | `/configuration` compiled graph | Compiler preview layout is denser than the run DAG | Residual |

## Target navigation

Global: Overview, Projects, Runs, Needs attention, Teams and access when the user can manage an organization, Admin Area for platform admin.

Project: Overview; CI/CD (Definitions, Runs, Schedules, Environments); Configuration (Variables, Secrets, Pipeline YAML); Storage (Artifacts, Project files, Infrastructure state); Project management (Access, Audit, Settings).

Admin: System, Access, Execution, Integrations. Return to workspace is explicit.

See `ROUTE-MAPPING.md`.

## Organization model

See `docs/adr/0031-default-organization-and-scoped-ui.md`. Daily screens no longer require an organization choice. Multi-tenant isolation and delegated rights stay on the server.

## DAG and approvals

Run detail keeps a compact summary, then Graph / Jobs / Logs / Artifacts. Overview places the DAG beside or above the selected job inspector. Approval review happens in the inspector of the waiting job. Plan digest and long IDs stay in technical details. Environments keep policy, history, and locks.

Live dual-account check on the e2e server:

- Author cannot approve a `prevent_self` run. API returns 403. Inspector shows the self-approval reason.
- Observer with project `read` cannot approve or reject. API returns 403.
- Reviewer with project `admin` approves from the run inspector. A second decision returns 409.
- Reviewer rejection marks the job `approval_rejected`. A second reject returns 409.

## Checks

- `go test ./...` PASS
- `go vet ./...` PASS
- frontend `typecheck`, `lint`, 79 Vitest, `build` PASS
- `scripts/docs/check.sh` PASS
- integration `ok tests/integration 396.460s`
- default organization tests PASS
- `TestOpenTofuLocalStatePlanAndApply` PASS
- `TestManagedInfrastructurePlanApproval` tofu / tofu-stale / tofu-manual PASS; terraform SKIP because the Terraform CLI is not installed
- Playwright existing suite: 40 passed
- Playwright `approval.spec.ts`: 2 passed

## Residual limits

- Global attention uses existing run statuses (`failed`, `manual`, `blocked`). There is no new notification backend and no invented approval count.
- History across organizations is merged from the existing per-organization history API.
- A mutation without a unique organization still requires an explicit scoped entry.
- Terraform CLI approval scenario remains SKIP. OpenTofu covers the same managed plan path.
- Dedicated UI screenshots for expired or stale plan approvals were not recaptured. Integration tests cover stale plan rejection and approval rejection.
- GitHub Actions for this branch are recorded on the pull request after push.

## Status

READY FOR REVIEW after the pull request checks report. Local functional, ACL, and visual acceptance on the live app is complete. This is not a merge, tag, or release.
