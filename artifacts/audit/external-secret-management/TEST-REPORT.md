# Test report

Baseline SHA: `43918af75005d62f7535d18518310f241f94e856`.

Commands run in this environment:

- `go test ./...` exit 0. `go vet ./...` exit 0.
- `go test ./internal/secretprovider -run TestInfisicalLoginAndResolve` exit 0. The test uses `httptest` as Infisical Universal Auth and v4 secret retrieval.
- `AFLOW_TEST_DATABASE_URL=postgres://flow:flow@127.0.0.1:5432/flow?sslmode=disable go test -tags=integration ./tests/integration -run TestExternalSecretProviderLifecycle -count=1` exit 0. Schema landed on 34. Create response did not contain the client secret. The binding row stored an empty value. Path traversal was rejected.
- `cd web && npm run typecheck && npm run lint && npm test && npm run build` exit 0. Vitest: 16 files, 68 tests.
- Full `go test -tags=integration ./tests/integration -count=1 -timeout 25m` exit 1 after 580s. Failures included Docker socket permission denied for the unprivileged test user and timeouts while runners waited for Docker. `TestProtectedVariablesStayOffUnprotectedJobs` and `TestMigrationReadinessRollback` also failed on the first schema-34 downgrade behavior.
- After adjusting those two tests, `go test -tags=integration ./tests/integration -count=1 -timeout 180s -run 'TestProtectedVariablesStayOffUnprotectedJobs|TestMigrationReadinessRollback|TestExternalSecretProviderLifecycle'` exit 0. That rerun is not the full suite.
- `sudo docker pull infisical/infisical:v0.167.29` exit 1, registry 429. Real self-hosted Infisical was not started.
- Infisical Cloud acceptance: NOT RUN.

This is not a claim that one summed rerun equals a single green full integration pass.
