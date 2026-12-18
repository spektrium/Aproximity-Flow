# Security report

## Actions hardening present in the workflows

- Top-level permissions are explicit. Write scopes are on `pages` deploy, `publish-stage`, `attest`, and `publish` only.
- `id-token: write` is on Pages deploy and on the attestation and completion jobs.
- Actions are pinned to commit SHAs. `workflow_graph.py` rejects an unpinned `uses`.
- `persist-credentials: false` on checkout steps.
- Tag and repository checks refuse a fork, a pull request, a branch push, and `workflow_dispatch` before any `gh` or `skopeo` call.
- Publication inputs go through the environment. The version script rejects newlines and overlong tags.
- Release artifact retention is 30 days. The graph check fails below that.
- Vulnerability exceptions that are missing a field or are past `expires` fail `scripts/github/vuln-policy.py`. The current file has an empty exception list.
- Fixed HIGH and CRITICAL findings in the server, runner, and docs archives fail the package job (`ignore-unfixed: true`, `exit-code: 1`). Unfixed findings for all three images are recorded with `exit-code: 0`.
- Gitleaks, govulncheck, npm audit, and the license check remain in `ci.yml` `security`. This session did not re-run them.

## What was run here

| Check | Command | Arch | Source | Result |
|---|---|---|---|---|
| Workflow permissions and pins | `python3 scripts/github/workflow_graph.py` | x86_64 | working tree on `3cde8f8` | PASS, via `bash scripts/github/test.sh` |
| actionlint 1.7.7 | `actionlint` | x86_64 | same tree | PASS |
| shellcheck 0.9.0 | `shellcheck -S warning scripts/github/*.sh` | x86_64 | same tree | PASS |
| Unauthorized publish | `bash scripts/github/policy_test.sh` | x86_64 | same tree | PASS, log empty before refusal |
| GHCR anonymity | `curl` tags list for server, runner, docs | n/a | live registry, 2026-12-17 | HTTP 401 `authentication required` |

## Not run

Trivy against built release images, gitleaks, govulncheck, and npm audit were not executed in this session. Image scan policy is implemented and unproven on an artifact. No SLSA level is claimed. `SHA256SUMS` is not a publisher signature.

Repository settings, secret scanning, push protection, and rulesets were not changed.
