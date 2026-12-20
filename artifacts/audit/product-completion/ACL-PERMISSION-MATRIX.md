# ACL permission matrix

Deny by default. A platform administrator does not receive project contents from the platform role. Organization owner and admin fold to project admin. Group manager is project `write` plus `group.manage`.

## Built-in roles

| Permission | Viewer `read` | Developer `write` | Maintainer `admin` | Group manager | Org owner/admin |
| --- | --- | --- | --- | --- | --- |
| project.read, pipeline.read, artifact.read, job.logs.read, storage.project.read, secret.metadata | yes | yes | yes | yes | yes |
| pipeline.write, pipeline.run, pipeline.retry, pipeline.cancel, job.manual.run, schedule.manage, variable.manage, storage.project.write | no | yes | yes | yes | yes |
| pipeline.run_protected, secret.manage, environment.manage, state.*, storage.project.manage, storage.private_data.inspect, audit.read | no | no | yes | no | yes |
| environment.deploy, environment.approve | separate environment grant; owner/admin include both | separate | yes by role | no | yes |
| group.manage | no | no | no | yes | yes |
| project.members.manage | no | no | no | no | yes |
| runner.manage, platform.admin | no | no | no | no | platform admin only, and runner actions still need organization access |

## Delegable custom-role catalog

`project.read`, `pipeline.read`, `pipeline.write`, `artifact.read`, `job.logs.read`, `pipeline.run`, `pipeline.retry`, `pipeline.cancel`, `job.manual.run`, `pipeline.run_protected`, `schedule.manage`, `variable.manage`, `secret.metadata`, `secret.manage`, `environment.manage`, `environment.deploy`, `environment.approve`, `storage.project.read`, `storage.project.write`, `storage.project.manage`, `storage.private_data.inspect`, `state.read`, `state.write`, `state.manage`, `state.force_unlock`, `audit.read`.

Not delegable: secret values, `runner.manage`, `platform.admin`, organization ownership.

Custom role assignment currently also grants Viewer read through `coalesce(builtin,'read')`. That compatibility behavior is unchanged.

## Levels

| Level | What is checked |
| --- | --- |
| Platform | users, system audit, distribution, feature catalog |
| Organization | membership, members, Git integrations, hierarchy directory |
| Group | structure edits for managers; grants remain additive |
| Project | `Project.Allows` after `effective_project_memberships` |
| Environment | deploy/approve grants plus ref and policy |
| Execution | initiator, Play/Retry operator, lease, Start, credentials |
| Runner identity | enrollment token, lease fencing, protocol |

## Role management

Create, edit, clone, delete after assignments are gone, assign, revoke, and effective-permission display exist on the hierarchy screens when `AFLOW_HIERARCHY=on`. Delete of a role that still has bindings is refused by the foreign key and shown as a conflict.
