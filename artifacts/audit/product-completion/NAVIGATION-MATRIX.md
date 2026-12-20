# Navigation matrix

The existing workspace identity is unchanged. Administration stays a separate context.

## Workspace

| Entry | Route | Visible when |
| --- | --- | --- |
| Dashboard | `/` | signed in |
| Projects | `/projects` | signed in |
| Groups | `/organizations/:id/access` | hierarchy enabled and an organization is selected |
| All pipelines | `/pipelines` | signed in; no automatic first-project selection |
| YAML, artifacts, storage, environments, states | existing resource routes | signed in; project query preserved when a project is open |
| Import | `/projects/import` | organization manager |

## Organization

| Entry | Route |
| --- | --- |
| Overview | `/organizations/:id` |
| Groups and subgroups | `/organizations/:id/access` when hierarchy is enabled |
| Members | organization page |
| Git integrations | `/integrations` for managers |

## Project

| Section | Route |
| --- | --- |
| Overview | `/projects/:id` |
| Runs and configurations | `/pipelines?project=` |
| YAML | `/configuration?project=` |
| Schedules | `/projects/:id/schedules` |
| Variables and secrets | `/projects/:id/pipelines/variables` and `/secrets` |
| Environments and states | resource routes with `project` |
| Artifacts and project storage | resource routes with `project` |
| Effective permissions | `/projects/:id/access` |
| Settings and members | `/projects/:id/settings` |

## Administration

| Entry | Route | Visible when |
| --- | --- | --- |
| System overview | `/admin` | `platform.admin.access` |
| Users | `/admin/users` | platform admin |
| System audit | `/admin/audit` | platform admin |
| Runners | `/admin/runners` | platform admin |
| Distribution | `/admin/distribution` | platform admin |
| Network profiles | `/admin/infrastructure` | platform admin |
| Return to workspace | `/` | platform admin |

`/schedules` without a project asks the user to select a project. `/analytics` remains unavailable.
