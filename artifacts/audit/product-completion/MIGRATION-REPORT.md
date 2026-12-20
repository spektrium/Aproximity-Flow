# Migration report

Baseline schema: 31. This change adds `migrations/00032_acl_runtime.sql`. Released migrations were not edited.

## Schema 32

- Expands `access_roles.permissions` CHECK to the delegable catalog.
- Adds `job_runs.operator_id`, `operator_action`, `queued_at`.
- Adds `job_attempts.operator_id` and `initiator_id`.
- Adds `pipeline_schedules.paused`, `last_skip_reason`, `last_skip_at`.
- Recreates `project_sources` so group manager maps to `write` plus `group.manage`.

The server requires Goose version 32. Readiness reports the applied version, the required version, and whether migrations are current.

## Upgrade

`TestUpgradeFromV031TagKeepsHistory` applies migrations `00001`–`00023` from the v0.3.1 set, writes historical rows, then upgrades through 32. `TestHierarchyUpgrade` and `TestMigrationReadinessRollback` cover later downs.

Direct project memberships are unchanged. Existing projects keep a null group until an operator moves them.

## Rollback

Down from 32 refuses if hierarchy rows, expanded custom-role permissions, or Play/Retry operators exist. Empty databases can roll back to the schema 31 views and the four-permission CHECK.

An incompatible downgrade of a populated schema 32 database is not supported. Restore the backup taken before migration.

## Hierarchy switch

Hierarchy remains off unless the DSN contains `aflow.hierarchy=on` or the process sets `AFLOW_HIERARCHY=on`. Every pooled connection receives the same setting. Turning the switch off hides inherited grants without deleting rows. All server instances must use the same value.

## Backup

Upgrade and restore still require a coordinated copy of PostgreSQL, artifact files, and encryption keys. `TestSchema31UpgradeAndHierarchyRestore` migrates 31→32, keeps direct assignments, enables hierarchy, and restores effective rights from `pg_dump`. A full production backup/restore rehearsal of a live installation was not performed here.
