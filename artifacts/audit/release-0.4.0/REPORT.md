# Aproximity Flow 0.4.0 — final audit

Base SHA: `9c4e3fc11423267f49bd7c9494e429130d365a67`

Measured head SHA: `43c4ce7c559e9963afeb6c6b91435798c94fb9dd`. A later documentation commit may move the pull request head. The branch is `release/0.4.0-final-hardening`.

PR #91 is already in that base. This change does not tag, publish, or merge.

**Release status: NOT READY.**

The code fixes below are in this branch. Required GitHub Actions on `43c4ce7` passed. Public installation from published assets, guest reboot, Infisical Cloud, and S3 are not accepted yet.

## Findings

| Severity | Found | Fixed here | Remaining |
|---|---:|---:|---:|
| P0 | 0 | 0 | 0 |
| P1 | 2 | 2 | 0 |
| P2 | 6 | 6 | 0 known product defects in the checked scope |
| P3 | 1 | 1 | 0 |

### P1

- Cancelled running job could still finish as `succeeded`. `FinishWithOutputs` ignored `cancel_requested` while `Start` honored it. `internal/engine/store.go`. A late success or failure after cancel is stored as `canceled` and does not publish outputs. `unknown` stays `unknown`. Checked by `TestCancelDuringRunOverridesLateSuccess`.
- External secret masks expired after 15 minutes, and `ForgetAttempt` was not called from the server. New log chunks then failed closed, and a long job could lose redaction. Masks now live until the attempt commits a terminal state. Stored chunks remain readable after a restart. New chunks still fail closed when masks are gone. Values are not written to PostgreSQL. Checked by `internal/secretprovider/masks_test.go`, the barrier test, and the live Infisical smoke.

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

### P3

- Profile copy said theme and language stay in the header. They stay in the account menu. Rechecked in the browser.

v1 and v2 still resolve every secret allowed by attempt policy because those documents have no explicit secret list. v3 requests only named secrets. This is documented and was not changed.

## Checks

| Check | Status | Evidence |
|---|---|---|
| Backend unit tests and vet | PASS | `go test ./...` and `go vet ./...`, Go 1.27.5, exit 0 |
| Race, engine/agent/secretprovider/variables | PASS | `go test -race` exit 0 |
| Full integration | PASS | `go test -timeout 40m -tags=integration ./tests/integration`, `ok 406.380s`. Local PostgreSQL 16. CI uses 18.7. S3 and soak skipped when their environment is unset. |
| Cancel, retry, upgrade regressions | PASS | targeted integration rerun, including `TestUpgradeFromV031TagKeepsHistory` 0.76s |
| Frontend | PASS | typecheck, eslint, 68 Vitest, production build. Node 22.24.0 locally; CI uses 24. |
| Playwright | PASS | 40 passed in 3.5 minutes against the production build and PostgreSQL |
| Browser acceptance | PASS | login, dashboard, All pipelines without selecting the first project, configurations empty state, profile copy, light/dark and RU, hidden secrets, runners, sign-out. Screenshots in `screenshots/`. Unauthenticated `/api/v1/auth/me` returns 401. Login rate limit is 8 attempts per 15 minutes. |
| Docs | PASS | `DOCS_WORK_DIR=/tmp/aflow-docs-040b bash scripts/docs/check.sh`, 99 HTML pages, pipeline examples valid |
| CLI | PASS | `flow` help and `version`, runner help, missing YAML exit 2, invalid YAML exit 1, doctor/health fail closed without a config |
| Compose install smoke | PASS | local `aflow-ci` images, enrollment, pipeline, artifact. Not an anonymous pull of a published release. |
| Backup and restore | PASS | `flow_e2e` dump restored to `flow_e2e_restore`: 5 users, 38 projects, 20 runs, schema 35 |
| Upgrade fixture | PASS | schema path exercised by `TestUpgradeFromV031TagKeepsHistory`. Published releases `v0.3.3`, `v0.3.5` and `v0.3.6` have no assets. Draft `v0.3.7` is not a published stable install. Downgrade is not supported. |
| Infisical adapter | PASS | `go test -tags infisical -run TestInfisicalLiveContract`, 0.23s, self-hosted |
| Infisical Flow and runner | PASS | run `77219917-3c6e-4bd9-b984-0dffa4b63cb3`, project `2997b958-362a-4304-93dc-e5186b26a143`, attempt `3d639635-7a19-41f8-9bbd-2fe37ae81ab9`. v3 job requested only `USED`. Log contains `SECRET_PRESENT` and not the secret value. The value is absent from the variables row, runner log and server log. |
| Infisical Cloud US/EU | NOT RUN | no cloud credentials |
| OpenTofu lifecycle | PASS | covered by the integration suite `TestOpenTofuLocalStatePlanAndApply`. Host has no tofu binary; the test uses `ghcr.io/opentofu/opentofu:1.8`. |
| S3-compatible storage | NOT RUN | `AFLOW_TEST_S3_ENDPOINT` unset |
| Guest reboot | BLOCKED | this VM has no `/dev/kvm` |
| Public install from published assets | BLOCKED | no published release currently contains installable assets |
| Release scripts | PASS | `bash scripts/github/test.sh` exit 0. `v0.4.0` is stable and `v0.4.0-rc.1` is testing. No registry write and no tag. |
| Required GitHub Actions for `43c4ce7` | PASS | [ci 51102823883](https://github.com/spektrium/Aproximity-Flow/actions/runs/51102823883) and [documentation 51102823686](https://github.com/spektrium/Aproximity-Flow/actions/runs/51102823686). `go`, `web`, `browser`, `images`, `security`, `workflows`, and `verify` succeeded. Release-branch rehearsal jobs also succeeded and did not publish. |
| PR CI wall clock | PASS | Required checks ran from 15:58:24Z to 16:08:10Z, 9m46s. Inside the 5–10 minute budget. `go` took 9m37s; integration inside it took 456.947s. `browser` took 5m29s after `web`. `web` 56s, `images` 2m10s, `security` 37s, `workflows` 50s, `verify` 6m43s. Go and npm caches hit. The documentation workflow, including native amd64/arm64 rehearsal, finished at 16:14:59Z, 16m35s. That rehearsal is not the ordinary required set. |

## Security

No new P0 was confirmed. Trust still comes from the server: a pipeline file cannot mark itself protected, choose a privileged runner, or release a secret denied by policy. Manual launch without a verified ref stays `manual_without_ref` and does not receive secrets. Default secret policy requires a protected ref and a protected runner.

Docker is not a security boundary for a hostile workload. Ordinary jobs do not receive the Docker socket. Exactly-once is not promised for external side effects. A lost lease leaves the job `unknown`.

External secret values and Infisical access tokens are not stored in PostgreSQL. Masks live in server memory until the attempt closes and are lost on restart. After restart, already stored log chunks remain readable; a new chunk without masks is rejected.

## Execution semantics

A completed pipeline does not return to running except through an explicit retry or rerun. Cancel wins over a late success. A stale runner resume does not execute the old attempt again. Downstream jobs still wait for required dependencies. v3 receives only the secrets named by the trusted plan.

## Remaining non-blocking limits

See `KNOWN_LIMITATIONS.md`. Pull requests are still not delivered. Hierarchy is off by default. Public GHCR and an independent install remain pending until the owner publishes. No SLSA level is claimed.
