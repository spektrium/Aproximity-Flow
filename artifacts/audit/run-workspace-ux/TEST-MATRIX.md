> Historical snapshot at d1ed8e4. See the [follow-up report](FINAL.md) and [native captures](FINAL-MANIFEST.md).

# Validation · NOT READY

Base and server `4f755c05badfeb853d7ee73deaa108ac57ae3d22`. Web implementation `bbe0af0540695f173f965d478d4ee064d12d5811`. The audit commit also keeps the pending changelog note outside version headings consumed by the release validator. No publication command was run. The GitHub policy test uses its own simulated distribution and negative cases.

## Commands and outcomes

Run from repository root unless indicated. Tests used a local server, PostgreSQL 18.7, rootless Docker and Chromium. No production tenant or credentials.

| Invocation | Outcome |
| --- | --- |
| In web, `npm ci --prefer-offline`, `npm run typecheck`, `npm run lint`, `npm test`, `npm run build` | PASS. 101 tests in 27 files. Final build used `npm run build -- --outDir /tmp/reviewdist` to avoid deleting assets during concurrent testing. Typecheck included. Vite chunk size warning. |
| `umask 022 && go test ./... && go vet ./...` | PASS. Under initial umask 077 the private-key permissions test failed. |
| `go test -race ./internal/engine/...` | PASS. Other packages were outside this race run. |
| With documentation/requirements.txt in a venv, `python -m unittest discover -s scripts/docs -p 'test_*.py'`, `sh scripts/docs/backfill-0.3.1.sh`, `sh scripts/docs/check.sh` | PASS. 6 tests, 99 HTML pages, 19 examples. Installed missing MkDocs and prepared the local stable docs first. |
| `bash scripts/github/test.sh` | PASS after installing shellcheck-py in the venv. |
| `sh scripts/ci/integration.sh` | FAIL after 908.499 s, eight failures. Repeated those eight with PostgreSQL 18 client tools and an explicit Docker host. Four passed, four still failed after 451.429 s. |
| In web, `npx playwright test --workers=2` | FAIL as a single run. 38/42 passed in 14.9 min. Isolated repeats of all four failures passed. This is not a clean full run on the final tree. |
| `node check.cjs` here | PASS on 37 saved after views including width, placement, row count, default scale, resize and Fit. |
| `node stress.cjs` here | PASS. A synthetic runner posts ANSI output over the real API. CSS fullscreen fallback is forced by rejecting requestFullscreen. The 90,000 px scroll position and search survived layout, Escape and collapse. See [counts](stress.json). |

### Integration failures

RestoreLocalInstallation, Schema31UpgradeAndHierarchyRestore, RestorePrivateDataBeforeManualConsumer and UpgradeFromV031TagKeepsHistory recovered on repeat. PipelineV2RunsCheckoutNetworkArtifactsAndRestart reached the 90 s wait at pipeline_v2_test.go:133. RunnerProcessRecoversDockerWithoutRepeatingCommand timed out at runner_cli_recovery_test.go:266. OpenTofuLocalStatePlanAndApply timed out at tofu_runtime_test.go:128. TrustedDockerBuildPushAndRun stopped in Docker preparation at trusted_docker_build_test.go:201. No root cause or green comparison against the base is established. The server code is unchanged.

The repeat used the CI script with the following replacement for the test command, with pg_dump and pg_restore from the PostgreSQL 18.7 container in /tmp/pg18.

```sh
export PATH=/tmp/pg18:$PATH
export AFLOW_TEST_DOCKER_HOST=$(hostname -I | cut -d' ' -f1)
export AFLOW_TEST_ANSIBLE_IMAGE=aflow-e2e-ansible:local
go test -v -run 'TestRestoreLocalInstallation|TestSchema31UpgradeAndHierarchyRestore|TestPipelineV2RunsCheckoutNetworkArtifactsAndRestart|TestRestorePrivateDataBeforeManualConsumer|TestRunnerProcessRecoversDockerWithoutRepeatingCommand|TestOpenTofuLocalStatePlanAndApply|TestTrustedDockerBuildPushAndRun|TestUpgradeFromV031TagKeepsHistory' -count=1 -timeout 40m -tags=integration ./tests/integration
```

### Browser runs

Built the local server and runner in bin. Used development settings from .env.example with dedicated local databases uxcheck for captures and uxsuite for E2E. AFLOW_AUTO_MIGRATE and AFLOW_RUNNER_ALLOW_HTTP were true. Bind only to 127.0.0.1. Set AFLOW_HTTP_ADDR per port and AFLOW_WEB_DIR to the corresponding dist. Use separate random local secrets. Keep authentication files outside the repository.

```sh
docker build --secret id=session_ca,src=/etc/ssl/certs/ca-certificates.crt -t aflow-e2e-ansible:local tests/integration/testdata/ansible
export AFLOW_E2E_CHROMIUM_PATH=/usr/bin/chromium
export AFLOW_E2E_BASE_URL=http://127.0.0.1:3000
export AFLOW_E2E_RUNNER=../bin/aproximity-runner
export AFLOW_E2E_ANSIBLE_IMAGE=aflow-e2e-ansible:local
cd web
npx playwright test --workers=2
npx playwright test -c /tmp/uxpw.cjs --output=/tmp/logtests --workers=1 logs.spec.ts
npx playwright test -c /tmp/uxpw.cjs --output=/tmp/redo --workers=1 -g 'workspace history and project resources|streams real ansible'
npx playwright test -c /tmp/redoux.cjs --output=/tmp/redesignux --workers=1 -g 'keeps production pages within'
```

A first shared-server attempt hit sign-in throttling. The isolated full run timed out on workspace history, first Ansible output and the 300 s multilingual layout sweep. The new keyboard test tried to grow a graph already at its limit. It now shrinks and restores the graph. The repeat configs use e2e as testDir, same base URL, saved test identity, executablePath above, 60 s test and 10 s expect timeouts, default viewport for logs/engine and 1440 × 900 for redesign. No product assertions were disabled. Shell, matrix and Ansible reconnect tests use a real runner. The log test also injects specific delayed/error responses to check handling.

### Screenshots

Build isolated archives of web at both historical commits with `git archive SHA web | tar -x -C DIRECTORY`, link web/node_modules to the installed dependencies and run `npx vite build` inside each web directory. Serve pre96, before and after on 8082, 8083 and 8084. For a fresh disposable database use a copy of this audit folder at the same depth without runs.json. Supply UX_PASSWORD and AFLOW_BOOTSTRAP_TOKEN through the environment. The synthetic user is ada. Keep the resulting run IDs between invocations.

```sh
cd artifacts/audit/run-workspace-ux
UX_SETUP=1 node capture.cjs pre96
node capture.cjs before
node capture.cjs after
node stress.cjs
node check.cjs
```

The paired attempt and approval run used ports 3000 and 3001 for corrected and baseline assets on uxsuite. In a disposable copy of web/e2e at /tmp/pairux/e2e, link node_modules at the parent, copy pair.cjs alongside support.ts and append `await require('./pair.cjs')(page,name,test.info())` inside screenshot after the original capture. Point the repeat config at that directory. The additional baseline page inherits the same synthetic browser session. [Paired IDs](paired.json).

```sh
npx playwright test -c /tmp/pairux/playwright.config.cjs --output=/tmp/paired --workers=1 logs.spec.ts approval.spec.ts
```

PASS 3/3. Includes self-denial, observer denial, reviewer decision, rejection, duplicate decision, failed and historical attempts, search and retry. Remaining gaps include destructive plan binding, concurrent decisions, quorum and live permission revocation in this browser matrix. The tests do not establish every status, nested group path, focus transition or browser zoom combination. See [visual review](VISUAL-ACCEPTANCE.md).

An additional expiry case passed in 24.8 s. Run `node /workspace/Aproximity-Flow/artifacts/audit/run-workspace-ux/expiry.cjs` in the disposable e2e folder, then from web run `npx playwright test -c /tmp/pairux/playwright.config.cjs --output=/tmp/expiry --workers=1 expiry.spec.ts`. The server policy expires after 20 s. The reviewer sees the expired state and no approve button.
