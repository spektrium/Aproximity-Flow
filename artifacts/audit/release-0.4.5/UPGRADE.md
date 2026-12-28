# Upgrade from 0.4.0

Published 0.4.0 requires schema 35. This branch requires schema 36.

## Migration

`migrations/00036_distribution_grant_kind.sql`:

- Deletes outstanding `distribution_grants` rows. Those grants live for 15 minutes and have no stored artifact kind, so the migration does not guess DEB versus binary.
- Adds `kind`, `sha256`, and `source`.
- Down removes those columns and checks. It does not restore deleted grants.

## Rehearsal

Disposable database `flow_upgrade`:

1. Migrated to 36, then down to 35.
2. Inserted user `upgrade-user` and one schema-35 grant.
3. Migrated up to 36.
4. Result: schema 36 applied, grant count 0, columns `kind`, `sha256`, `source` present, user `upgrade-user` still `active`.

`TestUpgradeFromV031TagKeepsHistory` also applied migrations through 00036 and kept historical rows. That test starts from the v0.3.1 migration set, not from a running 0.4.0 server volume.

## Rollback

Take a consistent backup of PostgreSQL, artifact storage, and keys before upgrade. Downgrade without that snapshot is not supported. Existing runners, projects, users, secrets, and runner identity are not rewritten by 00036. Private Distribution settings and the Ed25519 key remain the signed update channel.

## Not rehearsed here

A full 0.4.0 container upgrade with artifact volume, Infisical, and registered runners was not repeated after the schema-36 code change. Fresh Playwright installation passed on an empty database.
