# HTTP authorization matrix

Source map: `docs/audit/access.tsv`. This table records the checks added or rechecked in this change. Hidden objects return 404. Authenticated callers without the required permission receive 403 where the handler distinguishes the two.

| Operation | Anonymous | Member without project | Viewer | Developer | Maintainer | Group manager | Custom role | Org admin | Platform admin without membership | Disabled or revoked | Runner |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| GET project | 401 | 404 | 200 | 200 | 200 | 200 if hierarchy on | 200 if granted or implicit read | 200 | 404 | 401/404 | n/a |
| Save pipeline | 401 | 404 | 403 | 201 | 201 | 201 if hierarchy on | only with pipeline.write | 201 | 404 | deny | n/a |
| Start run | 401 | 404 | 403 | 201 | 201 | 201 | only with pipeline.run | 201 | 404 | deny | n/a |
| Play / retry / cancel | 401 | 404 | 403 | allowed | allowed | play/retry/cancel as developer | only matching permission | allowed | 404 | deny | n/a |
| Protected run | 401 | 404 | 403 | 403 | allowed | 403 | only with pipeline.run_protected | allowed | 404 | deny | n/a |
| Schedules list | 401 | 404 | 200 | 200 | 200 | 200 | pipeline.read or Viewer | 200 | 404 | deny | n/a |
| Schedule pause/resume | 401 | 404 | 403 | 204 | 204 | 204 | only with schedule.manage | 204 | 404 | deny | n/a |
| Logs and SSE | 401 | 404 | 200 | 200 | 200 | 200 | job.logs.read or Viewer | 200 | 404 | deny after revoke | runner append uses lease |
| Secrets values | never returned by management APIs | | | | | | | | | | issued only to a trusted attempt |
| State | 401 | 404 | 403 | 403 | 200 | 403 | only with state permission | 200 | 404 | deny | attempt credential |
| System audit list/export | 401 | 403 | 403 | 403 | 403 | 403 | 403 | 403 | 200 | deny | n/a |
| Project audit | 401 | 404 | 403 | 403 | 200 | 403 | only with audit.read | 200 | 404 | deny | n/a |
| Hierarchy access API | 401 | 404 if hierarchy off | 404 if hierarchy off | same | same | directory if manager | no role admin | 200 if hierarchy on | 404 without membership | deny | n/a |

Cross-organization reads are covered by `TestForeignOrganizationProjectIsHidden`, `TestIdentityBootstrapSessionAndScope`, and `TestHierarchyActorOperationScopeMatrix`. The last test walks two independent organizations across project, pipeline, artifact, variable, environment, schedule, state, audit, log, and write operations.
