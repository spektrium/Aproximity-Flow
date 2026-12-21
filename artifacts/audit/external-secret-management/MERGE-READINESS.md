# Merge readiness

PR: https://github.com/spektrium/Aproximity-Flow/pull/90

Branch: `feature/external-secret-management`

Baseline main: `43918af75005d62f7535d18518310f241f94e856`

## Verdicts

PR #90 MERGE READINESS: NOT READY

APROXIMITY FLOW 0.4.0 RELEASE READINESS: NOT READY

Completing this PR would not make the 0.4.0 release ready. Runner hardening, runner packaging, and the final product audit are separate.

## Still blocking the PR

- Flow pipelines have not run against the real Infisical instance. The adapter contract has. See `REAL-INFISICAL-E2E.md`.
- Cloud acceptance is NOT RUN.
- Barrier tests for cancel, lease expiry, runner revoke, session invalidation, protection changes, provider disable, credential rotation, mapping edits, policy edits, and permission loss during resolution are not written.
- The full integration package has not passed in one run. Docker is available with `sudo` and not to the unprivileged test user.
- Load runs at 10, 50, and 100 concurrent jobs were not executed.
- The ACL matrix for two organizations and the listed roles was not executed.
- Visual acceptance of the provider and secret screens was not executed.
- Backup, restore, and rollback of a database that contains providers were not executed.
- GitHub Actions on the commit that contains schema 35 have not finished.

## Closed enough to keep

Selective v3 resolution, disabled process proxy, broader denied address classes, HMAC delivery fingerprints, compare-and-swap rotation, token-cache generation, builtin-only mask SQL, and schema 35 policy revision are in the working tree with the tests named in `FINDINGS-AND-REMEDIATION.md`. Those tests do not close the list above.
