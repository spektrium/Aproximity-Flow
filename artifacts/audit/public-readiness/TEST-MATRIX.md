# Test matrix

## Current result

Local Linux amd64. Go 1.27.5. Node from the workspace `npm`. Python 3.12 venv for MkDocs 1.6.1. PostgreSQL 16.16 for the one upgrade test. Docker is not installed. The commit under test is the one that contains this section. Earlier rows below stay as the previous record and are not evidence for this tree.

| Check | Command or workflow | Result | Limits |
| --- | --- | --- | --- |
| Go tests | `go test ./...` | PASS | Cached packages included. No integration tag |
| Go vet | `go vet ./...` | PASS | |
| Go race | `go test -race ./...` | PASS | All packages, not only engine and agent |
| Go fmt | `gofmt -l` on tracked Go files | PASS | |
| Frontend typecheck, lint, unit, build | `npm run typecheck`, `lint`, `test`, `build` | PASS | Vitest 47 tests, 13 files |
| OpenAPI types | `npm run generate:api` | PASS | Diff is the optional `source_url` field |
| Pipeline examples | `sh scripts/ci/validate-config.sh source` | PASS | Examples and acceptance YAML |
| Docs unit tests | `python3 -m unittest discover -s scripts/docs -p 'test_*.py'` | PASS | Includes stable-pointer cases |
| Docs strict build | `sh scripts/docs/check.sh` after backfill of 0.3.1 | PASS | 95 HTML pages, search index without internal docs |
| License metadata | `sh scripts/licenses/check.sh` | PASS | Hash of LICENSE and module names in notices |
| Release policy | `bash scripts/github/test.sh` | PASS | Temporary repos and fake gh/skopeo. No registry |
| actionlint | actionlint 1.7.7 | PASS | |
| gitleaks | 8.30.0 `git --redact --log-opts=--all` | PASS | 158 commits reported, 176 reachable. See exposure report |
| govulncheck | `GOTOOLCHAIN=go1.27.5 go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...` | PASS | No vulnerabilities found |
| npm audit | `npm audit --audit-level=high` in `web/` | PASS | 0 vulnerabilities at that threshold |
| Upgrade and restore | `TestUpgradeFromV031TagKeepsHistory` | PASS | PostgreSQL 16.16, not 18.7 |
| Markdown lint | markdownlint-cli2 0.18.1 on the edited community pages | PASS | Not the full published tree |
| Integration suite | `go test -tags=integration ./tests/integration` | NOT RUN | Needs Docker images and the CI database service. One test ran |
| Playwright app | `npx playwright test` | NOT RUN | Needs PostgreSQL in the app harness and Docker for several flows |
| Docs Chromium | `DOCS_BROWSER_URL=http://127.0.0.1:3050/Aproximity-Flow node scripts/docs/browser.mjs` | PASS | Navigation, Russian search, YAML copy, 390px width, dark theme. Preview label visible |
| Sign-in source link | Chromium against a local development server | PASS | `/healthz` `source_url` and the sign-in link were `https://github.com/spektrium/Aproximity-Flow`. Light and dark |
| Compose config | `docker compose config` | BLOCKED | `docker` is not installed |
| Image build, smoke, Trivy | CI `images` on `c0df322` | PASS | [images](https://github.com/spektrium/Aproximity-Flow/actions/runs/49566101739/job/152618633545). Earlier run on `4d1a192` failed because `.dockerignore` hid `THIRD_PARTY_NOTICES.md`. Trivy reported 0 findings for the runner image and binary; the job passed both image scans. QEMU is not native arm64 |
| Release rehearsal | `rehearsal / build` on `c0df322` | PASS | [rehearsal](https://github.com/spektrium/Aproximity-Flow/actions/runs/49566101746/job/152620019594). Built merge `6f698a8be4ab22e7441e98a1fc6265cd8942bf0e` as candidate `0.3.2-rc.1`. Assets included LICENSE, notices, source archive, both DEBs, both CLI archives, compose files, env example, docs archive, manifest, notes, SBOM and third-party license texts. Five-day artifact only. The `4d1a192` rehearsal failed on the same missing notices file |
| Multiarch release dry-run | same rehearsal job | PASS | Build-only. Not a publication and not a Git tag |
| Attestations | | NOT APPLICABLE | Not implemented. SHA256 is not publisher authentication |

## Previous record

All local rows refer to be77e86b2d893a13cb2cff29842e80155646a59a plus the readiness changes in this PR. Linux amd64, Go 1.27.5, Node 24, Python 3.12, Docker rootless, PostgreSQL 18.7. GitHub results belong to the SHA shown on each linked run. Evidence links below point to the reviewed reports or reproducible workflow.

| Component | Command or workflow | Result | Evidence and limits |
| --- | --- | --- | --- |
| Backend and web | make check build | PASS | [Status](../../../STATUS.md) Go tests and vet, typecheck, lint, 45 Vitest tests and production build |
| Race | go test -race ./internal/engine ./internal/agent | PASS | [CI](../../../.github/workflows/ci.yml) two packages |
| Browser | npx playwright test --workers=1 | PASS | [Tour](../../../docs/portal/tour.md) 32 passed, Ansible passed separately on a fresh instance |
| Database and Docker | go test -timeout 40m -tags=integration ./tests/integration | FAIL | [Status](../../../STATUS.md) see retries and environment constraints |
| API and examples | openapi-typescript and scripts/ci/validate-config.sh | PASS | [Cookbook](../../../examples/README.md) generated types match, 53 examples and acceptance pipelines checked, Compose config validated |
| Retry previously failing integration cases | go test -count=1 -tags=integration with targeted -run filters | PASS | [Status](../../../STATUS.md) Redis, Forgejo, checkout restart and trusted build each passed with fixture configuration |
| Migration and recovery | TestUpgradeFromV031TagKeepsHistory | PASS | [Install](INSTALLATION-ACCEPTANCE.md) PostgreSQL 18 dump and restore, schema 23 to 30 |
| Private package contract | make release and make verify-release | PASS | [Release](RELEASE-AUTOMATION-REPORT.md) disposable key and local checksums only |
| Portal | scripts/docs/check.sh and pages.py | PASS | [Documentation](DOCUMENTATION-REPORT.md) strict build and internal links |
| Security | gitleaks git --log-opts=--all --redact, govulncheck ./..., npm audit | PASS | [Exposure](PUBLIC-EXPOSURE-AUDIT.md) no reported vulnerabilities or detected Git secrets in local scans |
| Workflows | actionlint and bash scripts/github/test.sh | PASS | [Release](RELEASE-AUTOMATION-REPORT.md) static validation and version cases |
| Runner packages and SPDX | make deb sbom VERSION=0.3.2-rc.1 CHANNEL=testing | PASS | [Install](INSTALLATION-ACCEPTANCE.md) two architectures, amd64 apt lifecycle only |
| Local Compose | scripts/ci/smoke-test.sh images test | PASS | [Install](INSTALLATION-ACCEPTANCE.md) local runtime stages, HTTP worker |
| Full OCI | make images | BLOCKED | [Install](INSTALLATION-ACCEPTANCE.md) VFS storage exhausted |
| Hosted amd64 images | [PR job](https://github.com/spektrium/Aproximity-Flow/actions/runs/49549266547/job/152558762349) | PASS | 16f67680f7b524dbaaab3c51ba268a9c39132699, clean Ubuntu, Compose smoke and both Trivy scans |
| Manual release dispatch | release.yml | NOT RUN | [Release](RELEASE-AUTOMATION-REPORT.md) workflow must first reach default branch |
| Protected publication | release.yml publish | NOT APPLICABLE | [Checklist](OWNER-CHECKLIST.md) no tag or publish authorized |
| Public installation | anonymous pull, downloads and HTTPS install | POST-PUBLICATION CHECK | [Install](INSTALLATION-ACCEPTANCE.md) requires public packages |
| GitHub Pages | docs.yml deploy | POST-PUBLICATION CHECK | [Documentation](DOCUMENTATION-REPORT.md) owner configuration required |
| Internal publication | Woodpecker and JFrog | NOT RUN | [Release](RELEASE-AUTOMATION-REPORT.md) private infrastructure |
