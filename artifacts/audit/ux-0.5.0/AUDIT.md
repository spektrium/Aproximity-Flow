# UX audit 0.5.0

Base: `17591dbb7e879d34213ca4f403de0fba663648f9` (`main`, merge PR #95).

## Inventory

The repository contained 499 image files. They are not 499 current product screens. Relevant current sets:

- `docs/assets/screenshots/`: 13 tour screens. Some still show the older vertical DAG and approval on Environments.
- `artifacts/audit/post-0.4.0-operational-polish/screenshots/`: 36 screens after PR #95. Horizontal DAG and run-detail approval panel are current.
- `artifacts/audit/release-0.4.0/screenshots/`: 10 release screens.
- Other audit folders are historical, language/size duplicates, brand, or mockups.

Live baseline screenshots from this branch's starting UI are in `screenshots/before/`.

## Problems confirmed on the live app

| Severity | Route | Problem |
|---|---|---|
| P1 | `/` | Organization switcher, organization in the header and every project row, duplicate run navigation, large empty chart |
| P1 | `/pipelines#configurations` | Empty global Configurations asking to pick a project |
| P1 | project sidebar | Runs, YAML, schedules, variables, secrets, and modules mixed without definition / run / input / resource grouping |
| P1 | `/pipelines/:id` | Five-job DAG clipped at 1280 and sparse at 2560; numbered columns; jobs list duplicated under the graph |
| P1 | `/pipelines/:id` | Approval panel above the graph pushed the DAG below the fold; long technical IDs first |
| P2 | `/admin/runners` | Large KPI cards before the runner table |
| P2 | several forms | Native selects and icon-only actions |
| P2 | `/projects/:id` | Organization card on a single-organization install |

## Target navigation

Global: Overview, Projects, Runs, Needs attention, Teams and access when the user can manage an organization, Admin Area for platform admin.

Project: Overview; CI/CD (Definitions, Runs, Schedules, Environments); Configuration (Variables, Secrets, Pipeline YAML); Storage (Artifacts, Project files, Infrastructure state); Project management (Access, Audit, Settings).

Admin: System, Access, Execution, Integrations. Return to workspace is explicit.

## Organization model

See `docs/adr/0031-default-organization-and-scoped-ui.md`. Daily screens no longer require an organization choice. Multi-tenant isolation and delegated rights stay on the server.

## DAG and approvals

Run detail keeps a compact summary, then Graph / Jobs / Logs / Artifacts. Overview places the DAG beside the selected job inspector. Approval review happens in the inspector of the waiting job. Plan digest and long IDs stay in technical details. Environments keep policy, history, and locks.

## Residual limits

- Global attention uses existing run statuses (`failed`, `manual`, `blocked`). There is no new notification backend and no invented approval count.
- History across organizations is merged from the existing per-organization history API.
- A mutation without a unique organization still requires an explicit scoped entry.
- OpenTofu apply, reviewer/author E2E, and full Playwright matrix depend on a live runner and disposable fixtures.
