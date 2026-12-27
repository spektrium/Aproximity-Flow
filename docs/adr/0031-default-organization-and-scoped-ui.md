# ADR 0031 — default organization and scoped UI

Status: accepted

## Context

Aproximity Flow keeps organizations as the isolation boundary in the API and database. The 0.4 UI asked the operator to pick an organization on every daily action. Self-hosted installs are usually one instance, many users, and many projects. Creating a personal organization for every account would fragment membership and hide shared projects.

## Decision

- Bootstrap creates one `Default` / `default` organization in the same transaction as the first administrator, and only when no organization exists.
- After startup, `EnsureDefaultOrganization` creates that organization only when setup is complete and the database still has none. Existing organizations, IDs, names, memberships, projects, ACL, and secrets stay unchanged.
- New users are not joined automatically and do not receive owner, admin, project, or secret access.
- The daily UI lists projects the signed-in user can already see. A single organization is selected internally. Two or more organizations do not auto-pick the first organization for mutations.
- Organization administration stays on `/organizations` and in Admin Area. Delegated organization managers keep membership and group operations without `platform.admin.access`.
- Inside a project, tenant scope comes from the project identity, not from the last `localStorage` workspace value.
- No schema migration is required.

## Consequences

Legacy URLs for organizations, projects, and `?project=` remain. Direct access still fails closed on the server. Multi-tenant installs keep separate tenants. Duplicate project names show the organization only when needed to tell them apart.
