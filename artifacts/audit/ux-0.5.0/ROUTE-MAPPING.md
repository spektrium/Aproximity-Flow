# Route and permission mapping

| Old entry | New place | Permission | Notes |
|---|---|---|---|
| Dashboard `/` | Overview `/` | signed in | Accessible projects and runs only |
| Organizations in daily sidebar | Admin Area or Teams and access | org manager or platform admin | Deep link `/organizations` kept |
| Running / Failed / Manual sidebar | Runs filters `?status=` | `pipeline.read` | URL state kept |
| Global Configurations | Project Definitions | `pipeline.read` | `/pipelines#configurations` asks for a project |
| Pipeline YAML | Project Configuration | `pipeline.read` | `/configuration?project=` |
| Modules catalog | Help/search and definition editor | existing module read | Write stays project-scoped |
| Artifacts / storage / state in global nav | Project Storage | matching read permission | Direct URLs kept |
| Approval on Environments | Run inspector of the waiting job | `environment.approve` / reject flags | Environments keep policy and history |
| Admin runners / users / system | Admin Area | `platform.admin.access` | Project operators cannot register runners |
| Account settings | Profile menu | signed in | Unchanged auth |

Legacy project, organization, pipeline, and job URLs remain. Unauthorized direct access still returns the existing 403/404 behaviour.
