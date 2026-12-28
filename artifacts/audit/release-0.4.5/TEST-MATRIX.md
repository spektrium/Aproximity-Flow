# Test matrix

Local results below were run on the uncommitted working tree that became this branch. GitHub Actions on the pushed head are recorded on the pull request after they finish.

| Check | Result | Evidence |
|---|---|---|
| `go test ./...` and `go vet ./...` | PASS | exit 0 |
| `go test -race ./internal/engine ./internal/agent ./internal/distribution ./internal/identity` | PASS | distribution 1.104s; other packages cached on this machine after the same tree |
| Frontend typecheck, lint, Vitest, build | PASS | 25 files, 94 tests |
| `scripts/docs/backfill-released.sh` and `scripts/docs/check.sh` | PASS | 99 HTML pages |
| `bash scripts/github/test.sh` | PASS | release policy checks passed |
| `go test -tags=integration ./tests/integration` | PASS | `ok ... 401.650s` |
| Full Playwright, workers=2 | PASS | 42 passed (3.6m) |
| Schema 35 → 36 upgrade rehearsal | PASS | grant count 1 → 0; user `upgrade-user` kept; columns kind/sha256/source present |
| `TestUpgradeFromV031TagKeepsHistory` | PASS | included in the integration package; migrates through 00036 |
| Public v0.4.0 manifest and runner asset checksums | PASS | schema 2, protocol 2 |
| amd64 DEB install | PASS | package `aproximity-runner 0.4.0` |
| arm64 DEB on amd64 | PASS | dpkg refused the architecture mismatch |
| systemd runner service acceptance | BLOCKED | PID 1 is `tini` |
| Native arm64 | BLOCKED | host is amd64 |
| OpenTofu/Terraform | SKIP | binaries not installed |
| Build-only `v0.4.5-rc.1` package/OCI rehearsal | PASS locally | DEB `0.4.5~rc.1` amd64/arm64, OCI indexes for server/runner/docs on both platforms, SHA256SUMS, SBOM, public manifest schema 2, Compose smoke PASS, publication plan `writes: false`. No registry or release write. |

## Playwright

The suite includes identity, runner registration, engine graphs, logs/SSE, approvals with two extra browser contexts, redesign layout across themes/locales/widths, and live Ansible/matrix output.

## Not claimed

A green result on another SHA is not acceptance for this head. CI links belong on the pull request after the pushed commit is checked.
