# Workflow architecture

Files stay in `.github/workflows/`. Permissions are checked by `scripts/github/workflow_graph.py`, which walks `uses: ./.github/workflows/` and fails if the caller grants less than the callee's maximum. `docs.yml` no longer contains `pages: write` or `id-token: write`, so `release.yml` and `weekly.yml` can call it with `contents: read`.

| Workflow | Trigger | Writes |
|---|---|---|
| `ci.yml` | `workflow_call`, plus its existing pull request and main triggers | none beyond job logs |
| `docs.yml` | `pull_request`, `workflow_dispatch`, `workflow_call` | read-only verification. On a main push made by a caller, it uploads the `pages-site` artifact |
| `pages.yml` | push to `main` | calls `docs.yml`, then deploys Pages only if `main` still points at `github.sha` |
| `package.yml` | `workflow_call` | builds and uploads `verified-release` for 30 days. No GHCR push |
| `release.yml` | tag `v*` and `workflow_dispatch` | tag push publishes through environment `release`. Dispatch stops at `plan` |
| `weekly.yml` | schedule and dispatch | calls `ci.yml` and `docs.yml`, then race tests. No release publication |

`pull_request_target` is rejected by the graph check. `continue-on-error` is rejected. Checkout steps set `persist-credentials: false`. External actions are pinned to 40-character SHAs.

## Release graph

`validate` → `checks` (`ci.yml`), `docs` (`docs.yml`) → `build` (`package.yml`) → `gate`. The gate runs with `if: always()` and fails unless validate, checks, docs, and build are all `success`. A failure, cancellation, or unexpected skip blocks publication.

On a tag push in `spektrium/Aproximity-Flow`, after the gate:

1. `publish-stage` downloads `verified-release` and `quality-gate`, checks the tag, checksums, and manifest, creates or continues a draft, uploads missing assets, and copies version tags that are absent or already equal. Concurrency group `release-publish-${{ github.ref }}`, `cancel-in-progress: false`. Environment `release`. Permissions: `contents: write`, `packages: write`.
2. `attest` uses the subject list from that stage. Permissions: `id-token: write`, `attestations: write`, `packages: write`, `contents: read`. Same concurrency group.
3. `publish` runs `publish.sh complete`. It requires attestations, checks anonymous pull, undrafts the release, and only then moves `latest`, major, and minor aliases. Same environment, group, and the four write scopes.

`workflow_dispatch` runs `plan` instead. `plan.sh` does not call `gh` or `skopeo`. The policy test puts failing stand-ins on `PATH` and checks that the log stays empty.

## Alias and identity policy

The required tag is the exact version. Stable aliases move only when this stable version is still the newest in that series and the current alias digest is absent or belongs to an older known stable of the same image. An unknown digest is a conflict. RC and beta do not move aliases. There is no `sha-<commit>` tag.

## What this session did not execute

GitHub Actions did not run this branch. `actionlint` 1.7.7 passed locally on the workflow files. That does not start the jobs.
