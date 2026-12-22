# Aproximity Flow 0.4.0 — final audit

Base SHA: `9c4e3fc11423267f49bd7c9494e429130d365a67`

Branch: `release/0.4.0-final-hardening`.

Verified CI SHA before this closeout: `958f0577426056b14a713bfb8381a6421ffc9b70`. Required checks on that commit passed. This report is updated in the following commit, so it does not embed that commit's own SHA. The pull request description records the required-check result for the head that contains this report. A later commit whose only purpose is to rewrite the SHA is not required.

PR #91 is already in the base. This change does not tag, publish, or merge.

**Closeout status:** no remaining product P0 or P1 was confirmed in this pass. Required checks for the current pull request head must be green before merge. Public installation from the future `v0.4.0` assets is post-publication acceptance. Guest reboot and Infisical Cloud US/EU remain unverified.

## Findings

| Severity | Found | Fixed here | Remaining |
|---|---:|---:|---:|
| P0 | 0 | 0 | 0 |
| P1 | 2 | 2 | 0 |
| P2 | 7 | 7 | 0 known product defects in the checked scope |
| P3 | 1 | 1 | 0 |

### P1

- Cancelled running job could still finish as `succeeded`. `FinishWithOutputs` ignored `cancel_requested` while `Start` honored it. `internal/engine/store.go`. A late success or failure after cancel is stored as `canceled` and does not publish outputs. `unknown` stays `unknown`. Checked by `TestCancelDuringRunOverridesLateSuccess`.
- External secret masks expired after 15 minutes, and `ForgetAttempt` was not called from the server. New log chunks then failed closed, and a long job could lose redaction. Masks now live until the attempt commits a terminal state. Checked by `internal/secretprovider/masks_test.go`, `TestExternalSecretMasksFollowTerminalCommit`, `TestExternalSecretMasksClearedAfterLostLease`, and the live Infisical smoke.

Retry of one job after a pipeline cancel does not resume cancelled siblings. `TestRetryAfterPipelineCancelDoesNotResumeCanceledSiblings` passed. That path is an explicit operator action, not a P1.

### P2

- Environment variable list returned plaintext non-protected values to any reader of the environment. Values now require `secret.manage` or `environment.manage`.
- Cache download did not require `artifact.read`.
- Weekly image inspection treated `--platform` as an image name.
- A stale resume of a lost assignment could accept the same attempt again. The runner now returns lease lost and keeps `unknown-<attempt>.json`.
- `#configurations` without a project left the main area empty. It now asks for a project.
- A failed schedule action replaced the whole list. The list stays, and the error is separate.
- Job queue reasons and malformed log events no longer throw uncaught in the browser.
- Secret-provider and Git import screens no longer auto-select the first project.
- `RedactStored` treated every external-mask error as a restart. A stored read now skips external re-masking only when the masks are gone. A database or lookup failure stays fail-closed. New chunks are still rejected when masks are gone. Checked by `TestExternalSecretMasksFollowTerminalCommit`.

### P3

- Profile copy said theme and language stay in the header. They stay in the account menu. Rechecked in the browser.

v1 and v2 documents have no explicit secret list. Those jobs receive every project secret allowed by the attempt policy. v3 receives only the secrets named by the trusted plan, and only when that policy allows them. This is documented in `docs/variables.md`, `docs/pipeline/specification.md`, `docs/pipeline/v3/specification.md`, and `docs/security.md`.

## Mask lifecycle

Masks are forgotten only after the terminal transaction commits. A rollback leaves the masks in place and the attempt running. Cancel of a running job keeps the masks until finish, so the last log chunk can still be redacted. A lost lease clears the masks only after recovery commits. After commit, a new chunk is rejected and is not stored. The runner uploads the final log before `finish`.

## Checks

| Check | Status | Evidence |
|---|---|---|
| Backend unit tests and vet | PASS | Earlier `go test ./...` and `go vet ./...`, Go 1.27.5. This closeout reran `go test` for secretbridge, variables, secretprovider, logs, and engine, and `go vet -tags=integration` for the changed packages. |
| Race, engine/agent/secretprovider/variables | PASS | Earlier `go test -race` exit 0. Not rerun in this closeout. |
| Full integration | PASS | Earlier local run `ok 406.380s` on PostgreSQL 16. CI on `958f057`: `ok 467.059s` on PostgreSQL 18.7. This closeout did not rerun the full matrix. |
| Mask lifecycle | PASS | `TestExternalSecretMasksFollowTerminalCommit`, `TestExternalSecretMasksClearedAfterLostLease`, `TestExternalSecretRedactFailsClosedAfterMaskLoss`. |
| Frontend | PASS | Earlier typecheck, eslint, 68 Vitest, production build. Not rerun in this closeout. |
| Playwright | PASS | Earlier 40 passed. Not rerun in this closeout. |
| Browser acceptance | PASS | Earlier login, dashboard, All pipelines, configurations empty state, profile, themes, hidden secrets, runners, sign-out. |
| Docs | PASS | `DOCS_WORK_DIR=/tmp/aflow-docs-040c bash scripts/docs/check.sh`, 99 HTML pages. |
| CLI | PASS | Earlier help, version, missing YAML, invalid YAML. Not rerun in this closeout. |
| Compose install smoke | PASS | Earlier local images. Not a public pull of a published release. |
| Backup and restore | PASS | Earlier `flow_e2e` restore: 5 users, 38 projects, 20 runs, schema 35. |
| Upgrade fixture | PASS | Earlier `TestUpgradeFromV031TagKeepsHistory`. Downgrade is not supported. |
| Infisical adapter | PASS | Earlier self-hosted `TestInfisicalLiveContract`, 0.23s. |
| Infisical Flow and runner | PASS | Earlier run `77219917-3c6e-4bd9-b984-0dffa4b63cb3`. The requested secret was absent from the log. |
| Infisical Cloud US/EU | NOT RUN | no cloud credentials |
| OpenTofu lifecycle | PASS | Earlier integration `TestOpenTofuLocalStatePlanAndApply`. |
| S3-compatible storage | PASS | Local SeaweedFS 3.80 with TLS on `127.0.0.1:9443`. MinIO images were not pullable in this environment. `TestReleaseS3TLSUploadAndLocalMigration` 0.91s and `TestManagedStateS3` 0.58s. Upload, download, checksum round-trip, and denial for a user outside the project passed. |
| Guest reboot | BLOCKED | this VM has no `/dev/kvm` |
| Public install from `v0.4.0` assets | NOT APPLICABLE | post-publication acceptance. The tag does not exist yet. |
| Release scripts | PASS | Earlier `bash scripts/github/test.sh`. No registry write and no tag. |
| Required GitHub Actions for `958f057` | PASS | [ci 51107185119](https://github.com/spektrium/Aproximity-Flow/actions/runs/51107185119) and [documentation 51107183331](https://github.com/spektrium/Aproximity-Flow/actions/runs/51107183331). |
| PR CI wall clock on `958f057` | PASS | Required checks took 10m14s. The 14 second overrun is not a release blocker. No check was disabled. The current head's duration is recorded on the pull request after those checks finish. |

## Security

No new P0 was confirmed. Trust still comes from the server. Manual launch without a verified ref stays `manual_without_ref` and does not receive secrets. Default secret policy requires a protected ref and a protected runner.

Docker is not a security boundary for a hostile workload. Exactly-once is not promised. A lost lease leaves the job `unknown`.

External secret values and Infisical access tokens are not stored in PostgreSQL. A stored log chunk is written only after ingest redaction. After restart, that stored chunk remains readable. A new chunk without masks is rejected. A stored read does not hide a mask lookup failure.

## Remaining limits

Guest reboot was not executed. Infisical Cloud US/EU was not executed. Pull requests are still not delivered. Hierarchy stays off by default. See `KNOWN_LIMITATIONS.md`.
