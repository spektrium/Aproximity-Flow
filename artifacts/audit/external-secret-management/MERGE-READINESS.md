# Merge readiness

PR: https://github.com/spektrium/Aproximity-Flow/pull/90

Branch: `feature/external-secret-management`

Code under test: `f7fbb249e58d429f8e49a834def6b3140e4bff87`

## Verdicts

PR #90 MERGE READINESS: NOT READY

APROXIMITY FLOW 0.4.0 RELEASE READINESS: NOT READY

## Closed in this pass

- GitHub Actions on `f7fbb249e58d429f8e49a834def6b3140e4bff87` completed without a failed check. Browser Playwright: 40 passed. Evidence: `evidence/ci-f7fbb24.txt`.
- The earlier browser failure on `e10374f72c3580b3380affb46e12abab8c7d6af0` was the missing `#content h1` while organization, project settings, variables, and secrets pages were loading. The heading fix is in `f7fbb24`.
- Empty provider list: PASS in the browser. `evidence/screens/empty-providers-light-en-1440.png`, `evidence/screens/empty-providers-dark-ru-390.png`.
- One local integration run with S3 TLS and runner soak enabled: exit 0, 115 passed, 0 failed, 0 skipped. `evidence/integration.json`.
- Self-hosted Infisical lifecycle, barrier tests, ACL matrix, load, backup restore, and the earlier visual fixes remain recorded in this directory.

## Still open

- Infisical Cloud US and Cloud EU are NOT RUN. No real cloud account was available. Mock cloud tests were not substituted.
- GitHub Actions on the evidence commit that records these results are not finished at the time of this note. The green run above is `f7fbb24`.
- CI integration does not set `AFLOW_TEST_S3_ENDPOINT` or `AFLOW_SOAK_RUNNERS`. The local full suite did, and those tests passed there.
- This VM ran Node 22.24.0 and PostgreSQL 16. CI on `f7fbb24` used Node 24 and PostgreSQL 18.7 and passed.
- After a Flow Server restart, logs of attempts that already delivered an external secret return HTTP 500. The response does not include the secret. The masks are memory-only.
- Saving an unchanged pipeline digest returns the earlier snapshot and does not make that snapshot current. The lab avoided this by changing a YAML comment. This is existing compiler behavior, not a new secret path.
- Release 0.4.0 still needs the separate runner, packaging, and owner checks. No tag or release was created.
