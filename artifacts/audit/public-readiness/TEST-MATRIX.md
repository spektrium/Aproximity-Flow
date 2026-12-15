# Test matrix

All local rows refer to be77e86b2d893a13cb2cff29842e80155646a59a plus the readiness changes in this PR. Linux amd64, Go 1.27.5, Node 24, Python 3.12, Docker rootless, PostgreSQL 18.7. GitHub results belong to the SHA shown on each linked run. Evidence links below point to the reviewed reports or reproducible workflow.

| Component | Command or workflow | Result | Evidence and limits |
| --- | --- | --- | --- |
| Backend and web | make check build | PASS | [Status](../../../STATUS.md) Go tests and vet, typecheck, lint, 45 Vitest tests and production build |
| Race | go test -race ./internal/engine ./internal/agent | PASS | [CI](../../../.github/workflows/ci.yml) two packages |
| Browser | npx playwright test --workers=1 | PASS | [Tour](../../../docs/portal/tour.md) 32 passed, Ansible passed separately on a fresh instance |
| Database and Docker | go test -timeout 40m -tags=integration ./tests/integration | FAIL | [Status](../../../STATUS.md) see retries and environment constraints |
| API and examples | openapi-typescript and scripts/ci/validate-config.sh | PASS | [Cookbook](../../../examples/README.md) generated types match, 53 examples and acceptance pipelines checked, Compose config validated |
| Portal | scripts/docs/check.sh and pages.py | PASS | [Documentation](DOCUMENTATION-REPORT.md) strict build and internal links |
| Security | gitleaks git --log-opts=--all --redact, govulncheck ./..., npm audit | PASS | [Exposure](PUBLIC-EXPOSURE-AUDIT.md) no reported vulnerabilities or detected Git secrets in local scans |
| Workflows | actionlint and bash scripts/github/test.sh | PASS | [Release](RELEASE-AUTOMATION-REPORT.md) static validation and version cases |
| Runner packages and SPDX | make deb sbom VERSION=0.3.2-rc.1 CHANNEL=testing | PASS | [Install](INSTALLATION-ACCEPTANCE.md) two architectures, amd64 apt lifecycle only |
| Local Compose | scripts/ci/smoke-test.sh images test | PASS | [Install](INSTALLATION-ACCEPTANCE.md) local runtime stages, HTTP worker |
| Full OCI | make images | BLOCKED | [Install](INSTALLATION-ACCEPTANCE.md) VFS storage exhausted |
| Release dispatch and multiarch | release.yml | NOT RUN | [Release](RELEASE-AUTOMATION-REPORT.md) workflow must first reach default branch |
| Protected publication | release.yml publish | NOT APPLICABLE | [Checklist](OWNER-CHECKLIST.md) no tag or publish authorized |
| Public installation | anonymous pull, downloads and HTTPS install | POST-PUBLICATION CHECK | [Install](INSTALLATION-ACCEPTANCE.md) requires public packages |
| GitHub Pages | docs.yml deploy | POST-PUBLICATION CHECK | [Documentation](DOCUMENTATION-REPORT.md) owner configuration required |
| Internal publication | Woodpecker and JFrog | NOT RUN | [Release](RELEASE-AUTOMATION-REPORT.md) private infrastructure |
