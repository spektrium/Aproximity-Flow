# Merge readiness

PR: https://github.com/spektrium/Aproximity-Flow/pull/90

Branch: `feature/external-secret-management`

## Verdicts

PR #90 MERGE READINESS: NOT READY

APROXIMITY FLOW 0.4.0 RELEASE READINESS: NOT READY

The self-hosted Infisical lifecycle, barrier tests, ACL matrix, one full integration run, load run, backup restore, and visual pass are recorded in this directory. They do not close the items below.

## Still open

- GitHub Actions on `e10374f72c3580b3380affb46e12abab8c7d6af0` failed in `browser`: `keeps production pages within the viewport in English and Russian` did not find `#content h1`. Organization, project settings, variables, and secrets pages now keep an `h1` while loading or after an error. Local Playwright after that change: 40 passed. CI on the fix commit is not finished.
- The empty provider list screen was NOT RUN. The lab organization already had a provider.
- Infisical Cloud US and Cloud EU are NOT RUN. No real cloud account was available. Mock cloud tests were not substituted.
- `TestReleaseS3TLSUploadAndLocalMigration`, `TestManagedStateS3`, and `TestRunnerSoak` were skipped. Those skips are NOT RUN.
- This VM ran Node 22.24.0 and PostgreSQL 16. CI uses Node 24 and PostgreSQL 18.7.
- After a Flow Server restart, logs of attempts that already delivered an external secret return HTTP 500. The response does not include the secret. The masks are memory-only.
- Saving an unchanged pipeline digest returns the earlier snapshot and does not make that snapshot current. The lab avoided this by changing a YAML comment. This is existing compiler behavior, not a new secret path.
- Release 0.4.0 still needs the separate runner, packaging, and owner checks.

## Closed in this pass

- Real self-hosted Infisical jobs through Flow Server and Runner, including v1, v2, v3, file delivery, manual start, reconnect, disable, outage, recovery, rotation, Ansible, OpenTofu, and registry.
- Deterministic barrier tests and the two-organization ACL matrix.
- `go test ./...`, `go vet ./...`, race tests, frontend checks, Playwright, migration tests, provider database restore, and 10/50/100 concurrent secret jobs.
- Visual defects found on the provider and secret screens were fixed and rechecked.
