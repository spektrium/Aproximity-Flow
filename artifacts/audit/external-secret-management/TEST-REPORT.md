# Test report

Baseline SHA: `43918af75005d62f7535d18518310f241f94e856`.

## Current result

Head checked: `b4306482341e52771e6ef3e89ef1fe8e85875980`.

- GitHub Actions on that commit: CI and release rehearsal succeeded. Browser: 40 passed. Integration: ok in 446.551s. `evidence/ci-b430648.txt`.
- The previous code commit `f7fbb249e58d429f8e49a834def6b3140e4bff87` also passed the same checks. `evidence/ci-f7fbb24.txt`.
- Local full integration run with S3 TLS and soak enabled: exit 0, 115 passed, 0 failed, 0 skipped, 435.087s. `evidence/integration.json`.
- Empty provider list: PASS. `VISUAL-ACCEPTANCE.md`.
- Infisical Cloud US/EU: NOT RUN.

The current acceptance run is also recorded in `REQUIREMENTS-TRACEABILITY.md`, `INTEGRATION-MATRIX.md`, and `evidence/`. The notes below are the earlier baseline run and are not the current verdict.

Commands run in this environment:

- `go test ./...` exit 0. `go vet ./...` exit 0.
- `go test ./internal/secretprovider -run TestInfisicalLoginAndResolve` exit 0. The test uses `httptest` as Infisical Universal Auth and v4 secret retrieval.
- `AFLOW_TEST_DATABASE_URL=postgres://flow:flow@127.0.0.1:5432/flow?sslmode=disable go test -tags=integration ./tests/integration -run TestExternalSecretProviderLifecycle -count=1` exit 0. Schema landed on 34. Create response did not contain the client secret. The binding row stored an empty value. Path traversal was rejected.
- `cd web && npm run typecheck && npm run lint && npm test && npm run build` exit 0. Vitest: 16 files, 68 tests.
- Full `go test -tags=integration ./tests/integration -count=1 -timeout 25m` exit 1 after 580s. Failures included Docker socket permission denied for the unprivileged test user and timeouts while runners waited for Docker. `TestProtectedVariablesStayOffUnprotectedJobs` and `TestMigrationReadinessRollback` also failed on the first schema-34 downgrade behavior.
- After adjusting those two tests, `go test -tags=integration ./tests/integration -count=1 -timeout 180s -run 'TestProtectedVariablesStayOffUnprotectedJobs|TestMigrationReadinessRollback|TestExternalSecretProviderLifecycle'` exit 0. That rerun is not the full suite.
- `sudo docker pull infisical/infisical:v0.167.29` later exited 0. Digest `sha256:f734ecff139662a9fe37af530706fda2cbef8510ddd35a360ef427a71385542a`.
- `go test -tags infisical -count=1 -timeout 60s -run TestInfisicalLiveContract ./internal/secretprovider` exit 0 against that instance on `http://127.0.0.1:8085`. The test checks the adapter only. It does not run a Flow pipeline.
- `go test ./internal/secretprovider ./internal/variables ./internal/engine` exit 0 after the schema 35 edits. Cached results. This is not `go test ./...` and not the full integration package.
- Infisical Cloud acceptance: NOT RUN.

This is not a claim that one summed rerun equals a single green full integration pass.
