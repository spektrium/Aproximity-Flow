# UX audit 0.5.0

Base: `17591dbb7e879d34213ca4f403de0fba663648f9` (`main`, merge PR #95).
Branch: `cursor/ux-design-overhaul-0.5.0-cd8d`.

## Inventory

The repository contained 499 image files. They are not 499 current product screens. Relevant current sets:

- `docs/assets/screenshots/`: 13 tour screens, recaptured from the live redesigned UI.
- `artifacts/audit/post-0.4.0-operational-polish/screenshots/`: 36 screens after PR #95.
- `artifacts/audit/release-0.4.0/screenshots/`: 10 release screens.
- Other audit folders are historical, language/size duplicates, brand, or mockups.

Live baseline screenshots from the starting UI are in `screenshots/before/`. Live redesigned screenshots are in `screenshots/after/`.

## Problems confirmed on the live app

| Severity | Route | Problem | Status |
|---|---|---|---|
| P1 | `/` | Organization switcher, organization in the header and every project row, duplicate run navigation, large empty chart | Fixed |
| P1 | `/pipelines#configurations` | Empty global Configurations asking to pick a project | Fixed: Definitions asks for a project, then opens that project's documents |
| P1 | project sidebar | Runs, YAML, schedules, variables, secrets, and modules mixed without definition / run / input / resource grouping | Fixed: nested Pipelines, Configuration, Storage, and Project management |
| P1 | `/pipelines/:id` | Empty native project selector on run detail | Fixed: Project Switcher shows the current project immediately and never picks a random project |
| P1 | `/pipelines/:id` | Five-job DAG clipped at 1280 and sparse at 2560; numbered columns; jobs list duplicated under the graph | Fixed for the five-job chain at 1280 / 1440 / 1920 / 2560 |
| P1 | `/pipelines/:id` | Approval panel above the graph pushed the DAG below the fold; long technical IDs first | Fixed: approval lives in the waiting job inspector |
| P1 | `/pipelines/:id` | `fit()` returned 100% on a large graph | Fixed: user Fit shrinks the graph into the viewport; initial scale stays readable |
| P2 | `/admin/runners` | Large KPI cards before the runner table | Reduced to a compact capacity row |
| P2 | several forms | Native selects and icon-only actions | Partial: remaining native selects stay on a few admin, drawer, and module-builder controls |
| P2 | `/projects/:id` | Organization card on a single-organization install | Fixed |
| P3 | `/pipelines/:id` at 390 | Later DAG nodes sit past the first viewport; the graph scrolls inside its container | Residual |
| P3 | `/configuration` compiled graph | Compiler preview layout is denser than the run DAG | Residual |

## Target navigation

Global: Overview, Projects, Runs, Needs attention, Teams and access when the user can manage an organization or a delegated group, Administration for platform admin.

Project: Overview; Pipelines (Definitions, Runs, Schedules); Environments; Configuration (Variables, Secrets); Storage (Artifacts, Project files, Infrastructure state); Project management (Access, Audit log, Project settings).

Pipeline YAML stays in the definition editor. Modules stay in the catalog, the editor, and global search.

Admin: System, Access, Execution, Integrations. Return to workspace is explicit.

See `ROUTE-MAPPING.md`.

## Organization model

See `docs/adr/0031-default-organization-and-scoped-ui.md`. Daily screens no longer require an organization choice. Multi-tenant isolation and delegated rights stay on the server.

Ordinary users can still create organizations through the existing API. This change does not tighten that contract. An administrative restriction would need an explicit product and compatibility decision.

## Project Switcher

The previous native `<select>` rendered empty when `choices` had not finished loading, even though the run page already knew the current project. The switcher now shows the current project name as soon as that project is known, then fills the catalog. It does not select the first project when the current one is missing.

## DAG and approvals

Run detail keeps a compact summary, then Graph / Jobs / Logs / Artifacts. Overview places the DAG beside or above the selected job inspector. The inspector can be resized or collapsed. The graph supports pan, zoom, Fit, Actual size, center selected job, search, dependency highlight, fullscreen, and a minimap for graphs with more than eight jobs.

Long chains fold into rows. Wrap connectors join the last job of a row to the first job of the next row. Search and status filters dim unmatched jobs and keep the topology.

Approval review happens in the inspector of the waiting job. The waiting node shows an approval gate. The inspector polls job context while the job stays `awaiting_approval`. Decision errors distinguish 403, 404, 409, validation, and network failures.

Live dual-account check on the e2e server, from the previous acceptance pass:

- Author cannot approve a `prevent_self` run. API returns 403. Inspector shows the self-approval reason.
- Observer with project `read` cannot approve or reject. API returns 403.
- Reviewer with project `admin` approves from the run inspector. A second decision returns 409.
- Reviewer rejection marks the job `approval_rejected`. A second reject returns 409.

## Checks

Recorded after this pass:

- `go test ./...` PASS
- `go vet ./...` PASS
- frontend `typecheck`, `lint`, 94 Vitest, `build` PASS
- `scripts/docs/check.sh` PASS after regenerating `docs/reference/api-operations.md`
- integration `ok tests/integration 453.755s`
- `go test -race ./internal/engine ./internal/agent` PASS
- OpenTofu local plan/apply PASS; `TestManagedStateCLI` PASS for tofu and terraform
- Playwright `e2e/logs.spec.ts`: 5 passed
- Full Playwright and GitHub Actions are recorded on the pull request after push

## Residual limits

- History across organizations uses `GET /api/v1/pipelines` with global chronological pagination.
- Needs attention uses `GET /api/v1/attention` and a full server count. The dashboard shows the first eight items and the real total.
- A mutation without a unique organization still requires an explicit scoped entry.
- Terraform CLI ran in `TestManagedStateCLI/terraform`. The managed approval matrix still uses OpenTofu for plan, stale plan, and manual apply.
- Live screenshots cover the author gate, reviewer actions, and an expired approval. A separate destructive-plan screenshot was not recaptured in this lab set. Integration covers the server path.
- At 1280 and in Russian at 1440 the graph toolbar wraps onto a second row. Long Russian sidebar labels ellipsize and keep the full name in the link title.
- GitHub Actions for this branch are recorded on the pull request after push.

## Status

Local functional and visual work is on PR #96. This is not a merge, tag, or release. Do not treat a green CI run alone as readiness. GitHub Actions for the pushed head still have to finish.
