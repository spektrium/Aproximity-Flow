# ADR 0002 — bootstrap pins

Status: accepted

## Context
Phase 00 needs a compilable server, an independent runner, PostgreSQL, migrations, and a typed HTTP contract. ADR 0001 selects the stack and does not pin versions. PostgreSQL 19.0 was released on 2026-11-19, thirteen days before this phase.

## Decision
- Go 1.27.4, chi v5.5.0, pgx v5.13.0, goose v3.30.2, sqlc v1.31.1, google/uuid v1.6.0.
- PostgreSQL 18.7 for Compose, tests, and CI. Revisit PostgreSQL 19 after a minor release.
- Node.js 24 for the Vue 3 client. Library versions are the ones resolved in `web/package-lock.json`.
- Module path `aproximity.dev/flow` until a repository remote is chosen.
- `platform_meta` is operational installation metadata, not a tenant aggregate. Rollback drops that table only.
- `GET /api/v1/features` returns an in-memory catalog. The persistent feature registry and its admin toggle stay in phase 11. Enabled capabilities in this build are `platform.health`, `platform.database`, and `platform.features`.
- `GET /healthz` and `GET /readyz` are unauthenticated probes. They do not return credentials, the install id, or SQL text.
- Automatic migration is off unless `AFLOW_AUTO_MIGRATE=true`. `migrate down` rolls back one version and requires `--yes`.
- Production refuses a database URL whose `sslmode` is not `require`, `verify-ca`, or `verify-full`.

## Consequences
Later phases extend the catalog and migrations. They do not treat the in-memory catalog as the durable feature registry. Changing the module path requires a coordinated import rewrite before publication.
