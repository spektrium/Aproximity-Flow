# Test matrix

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
