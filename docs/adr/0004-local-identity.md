# ADR 0004 — local identity

Status: accepted

## Context
Phase 02 adds the first accounts. The architecture already names Argon2id, secure cookies, CSRF, organizations as the access boundary, and a protected recovery command. `platform_meta.schema_phase` remains the readiness signal from phase 00.

## Decision
- Passwords use Argon2id with 19 MiB, time 2, parallelism 1, a 16-byte salt, and a 32-byte key. The stored string is PHC. Verification rejects a hash that names different parameters.
- The session cookie `aflow_session` is HttpOnly and SameSite=Lax. `Secure` is set only when `AFLOW_ENV=production`. The cookie value is random; the database stores its SHA-256. The CSRF cookie `aflow_csrf` is readable by the page. Mutations require the same value in `X-CSRF-Token`.
- `AFLOW_BOOTSTRAP_TOKEN` arms `POST /api/v1/auth/bootstrap`. An empty token makes that call 404. The first success inserts one administrator under a row lock and then the endpoint returns `bootstrap_closed`.
- Login failures for an unknown user, a wrong password, and a disabled user share one error. The limiter allows 8 attempts per 15 minutes for a remote address and username inside one process. It does not read `X-Forwarded-For`.
- A platform administrator is not a member of every organization. An object outside the caller's scope is 404. The last active platform administrator and the last organization owner cannot be removed.
- Identity SQL is written in the identity store. `db/schema.sql` still records the table shape. sqlc remains the generator for later query sets; this phase does not add a second query style for `platform_meta`.
- Recovery is `aproximity-server recover --username NAME --yes`. The new password is printed once and is not an argument.

## Consequences
Readiness still reports schema phase `00` after identity tables exist. Rolling back one migration removes identity and leaves `platform_meta`. A second rollback removes `platform_meta`. The audit table is written, and the audit screen stays planned.
