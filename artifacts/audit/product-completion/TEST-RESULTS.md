# Test results

Baseline: `d04c4ac894fb63200940c959c15a4727966e2d25`.
Working branch: `cursor/product-completion-acl-release-3919`.
The exact commit SHA is the tip of that branch after the logical commits. Checks below ran on the working tree that became those commits.

Environment: Go 1.27.5, Node 22.24.0, PostgreSQL 16.16, Docker 29.1.3, Chrome 157 at `/usr/local/bin/google-chrome`.

## Passed

| Check | Result |
| --- | --- |
| `gofmt -l` | clean |
| `go test ./...` | pass |
| `go vet ./...` | pass |
| `go test -race` identity, engine, deploy, artifacts, tfstate, variables, compiler, git | pass |
| `go test -tags=integration ./tests/integration` | pass, 321.774s, PostgreSQL and Docker |
| ACL subset including operator revoke, environment re-grant, group manager, custom role, audit cursor, paused schedule | pass |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm test` | 56 Vitest tests pass |
| `npm run build` and `npm run build:preview` | pass |
| `npm run generate:api` | generated `web/src/api/schema.d.ts` matches OpenAPI |
| Playwright | 36 passed in 2.9m against the real server, PostgreSQL, runner, and Ansible image |
| `scripts/docs/check.sh` | pass |
| `scripts/ci/validate-config.sh` | pass |
| `bash scripts/github/policy_test.sh` | pass |
| `bash scripts/github/test.sh` | pass |
| `shellcheck -S warning scripts/github/*.sh` | pass |
| `actionlint` | pass |
| `npm audit --omit=dev` | 0 vulnerabilities |
| Signed-in browser pass of status, schedules, pipelines, configuration, audit | pass on desktop and 390 px, light EN and dark RU |

Playwright used the system Chrome because the Playwright browser cache was empty. Live execution tests started a real runner.

## Not run

| Check | Reason |
| --- | --- |
| gitleaks, govulncheck, Trivy, Syft | tools are not installed in this environment |
| Multi-arch OCI image rehearsal | not executed in this turn |
| DEB install, systemd, Compose smoke of built release images | not executed in this turn |
| Native arm64 execution | this machine is amd64; QEMU is not treated as equivalent |
| Anonymous GHCR pull of a published package | no publication was requested |
| Backup and restore of a live installation | schema upgrade tests ran; a live install restore did not |
| Full Actor × Operation matrix as one generated suite | covered by targeted HTTP and integration tests, not one generated matrix |

No existing test was disabled or weakened to obtain a pass.
