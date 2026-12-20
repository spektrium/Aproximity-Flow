# Feature completion matrix

SHA baseline: `d04c4ac894fb63200940c959c15a4727966e2d25`.
Statuses: COMPLETE, PARTIAL, BROKEN, COMPILE_ONLY, EXPERIMENTAL, NOT_IMPLEMENTED, DEFERRED.

| Feature | Backend | API | Database | UI | ACL | Tests | Docs | Status |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Identity, sessions, CSRF | yes | yes | yes | yes | session | identity integration, Playwright identity | yes | COMPLETE |
| Organizations and direct project roles | yes | yes | yes | yes | deny-by-default | identity and ACL tests | yes | COMPLETE |
| Hierarchical groups | yes, gated | yes, gated | schema 31/32 | yes, gated | manager is write + group.manage | `TestHierarchyActorOperationScopeMatrix`, restore test | yes | COMPLETE, default off |
| Custom roles | yes | yes | schema 32 catalog | yes | delegated catalog | ACL tests | yes | PARTIAL |
| Effective permissions | yes | yes | views | yes | sources | hierarchy tests | yes | COMPLETE |
| Platform admin isolation | yes | yes | membership required | admin nav | no project bypass | `TestForeignOrganizationProjectIsHidden` | yes | COMPLETE |
| Pipeline v1/v2/v3 compile and run | yes | yes | yes | yes | run permissions | compiler, integration, examples | yes | COMPLETE |
| Manual, retry, cancel, play | yes | yes | operator columns | yes | operator recheck | ACL and engine tests | yes | COMPLETE |
| Matrix and job groups | yes | yes | yes | yes | project | matrix tests | yes | COMPLETE |
| Inputs and snapshots | yes | yes | yes | yes | run | snapshot tests | yes | COMPLETE |
| Schedules runtime | yes | yes | pause and skip columns | yes | schedule.manage | schedule tests | yes | COMPLETE |
| Queue diagnostics | yes | yes | derived | yes | hides foreign runners | queue tests | yes | COMPLETE |
| Logs and SSE | yes | yes | yes | yes | job.logs.read, recheck | logs tests, revoke test | yes | COMPLETE |
| Artifacts | yes | yes | yes | yes | artifact.read | artifact tests | yes | COMPLETE |
| Private job data | yes | yes | yes | yes | inspect permission | private data tests | yes | PARTIAL |
| Project storage | yes | yes | yes | yes | storage permissions | storage tests | yes | COMPLETE |
| Managed state | yes | yes | yes | yes | state permissions | state tests | yes | COMPLETE |
| Environments, deploy, approve | yes | yes | yes | yes | environment grants | deploy tests | yes | COMPLETE |
| Git integrations and push webhook | yes | yes | yes | yes | org managers | git tests | yes | COMPLETE |
| Pull request trigger | warning only | no delivery | no | warning | untrusted PR rules exist | compiler warning | yes | COMPILE_ONLY |
| Runners, pause, drain, revoke | yes | yes | yes | admin UI | platform + org | runner tests | yes | COMPLETE |
| System status | yes | readyz | Goose version | yes | signed-in | readiness tests | yes | COMPLETE |
| Audit | yes | cursor, filters, CSV, project scope | audit_events | yes | platform admin for system audit; `audit.read` for project audit | audit tests | yes | PARTIAL |
| Analytics | no | no | no | unavailable | n/a | route test | yes | NOT_IMPLEMENTED |
| External secret providers / Infisical | no | no | no | no | n/a | none | plan only | NOT_IMPLEMENTED |
| Registries catalog | planned | no | no | no | n/a | feature catalog | yes | DEFERRED |
| HA and autoscaling | no | no | no | no | n/a | none | limitations | DEFERRED |
| Release pipeline | scripts | GitHub workflows | n/a | n/a | least privilege | policy tests | yes | PARTIAL |

Custom roles remain PARTIAL because they still include implicit Viewer read. Audit remains PARTIAL because retention is operator-managed. Release remains PARTIAL until a new owner-approved tag is published.
