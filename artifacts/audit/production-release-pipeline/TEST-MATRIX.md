# Test matrix

Source for local commands: working tree based on `3cde8f8b6c8cc19c1048b41b751a2027fd1e0432`, before the pull-request commit. Architecture: x86_64 unless noted. A row is PASS only when that command finished with status 0 in this session.

| Check | Command | Result |
|---|---|---|
| Flow version, lint, compile unit tests | `go test ./cmd/flow` | PASS |
| SPDX clock | `go test ./internal/release` | PASS |
| Engine package | `go test ./internal/engine` | PASS |
| gofmt of touched Go files | `gofmt -l cmd/flow internal/release internal/engine/runners.go` | PASS, no output |
| Version, workflow graph, vuln policy, product contract, shellcheck, publication policy | `bash scripts/github/test.sh` | PASS. Final line: `Release policy checks passed`. Changelog head during the run was 0.3.5 |
| actionlint 1.7.7 | `actionlint` | PASS |
| Debian control, scripts, and secret-like paths | `sh scripts/github/deb-inspect.sh` on the rehearsal debs | PASS |
| CLI from the built linux/amd64 binary | `flow version`, `flow --version`, `flow version --json` | PASS |
| CLI lint of `examples/docs/first-run.yaml` | `bin/flow lint examples/docs/first-run.yaml` | PASS, exit 0 |
| CLI lint of `/dev/null` | `bin/flow lint /dev/null` | PASS as a negative case, exit 1 |
| Two deb builds | `make deb` twice, then `cmp` | PASS, checksums in [REPRODUCIBILITY-REPORT.md](REPRODUCIBILITY-REPORT.md) |
| Two CLI archives | tar twice, then `cmp` | PASS |
| Product contract | inside `test.sh`: schema 31, protocol 2, ABI `[1, 2, 3]` | PASS |
| Debian ordering | `deb_version` and `dpkg --compare-versions` for `0.4.0~beta.1` < `0.4.0~rc.1` < `0.4.0` | PASS inside `policy_test.sh` |
| Stateful fake registry | `policy_test.sh` | PASS. Covered below |
| GHCR tags list | `curl` server, runner, docs | NOT a pass. HTTP 401 |

`policy_test.sh` passed these cases on the fake registry: tag outside main, moved tag, deleted tag, changelog mismatch, invalid SemVer, alpha rejected, unauthorized event and repository with an empty command log, conflicting version digest with no write, identical republish with three version copies and one release create, older stable not moving `latest`, runner copy failure then retry, docs copy failure, undraft failure, RC not moving `latest`, anonymous pull failure, missing quality gate, remote tag SHA mismatch, API rate limit, registry connection refused, unexpected asset, checksum mismatch, immutable published release with missing assets, missing attestations, RC then stable from one commit with different index bytes and no `sha-` tag, `plan.sh` with no `gh` or `skopeo` call, and rehearsal refusal of a tag push.

## Not run, not PASS

| Check | Blocker | Result |
|---|---|---|
| `go test ./...`, `go vet ./...`, race, PostgreSQL integration | not started in this session | NOT RUN |
| Frontend typecheck, ESLint, Vitest, production build, Playwright | not started | NOT RUN |
| OpenAPI, auth, runner protocol, pipeline v1/v2/v3, secrets, Terraform | existing suites not started | NOT RUN |
| Gitleaks, govulncheck, npm audit, Trivy, license script | not started | NOT RUN |
| Multiarch OCI build and arm smoke | Docker is not installed | BLOCKED |
| Syft component SBOMs | Syft 1.58.0 `file:` on a fixture deb | PASS for that fixture; full set NOT RUN |
| Native arm64 execution | host is x86_64 | BLOCKED |
| systemd acceptance | `/run/systemd/system` is absent. Script exits 78 and records BLOCKED. Not executed | BLOCKED |
| Upgrade from a previous public deb | no historical package was published. Script records `upgrade=NOT_AVAILABLE` when run | NOT AVAILABLE |
| Anonymous image pull of a published digest | packages are not public; nothing was published | NOT RUN |
| GitHub Actions of this branch | not pushed at the time of these local commands | NOT RUN |
| Clean-hardware install | no VM | NOT RUN |

QEMU version smoke is not recorded as systemd or native arm64 acceptance.
