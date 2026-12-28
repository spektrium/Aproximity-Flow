# Findings

| ID | Severity | Location | Status |
|---|---|---|---|
| F1 | P0 | `internal/distribution/service.go` `Current()` required a private key and URLs, so a clean install could not offer GitHub assets | Fixed |
| F2 | P0 | `web/src/pages/NewRunnerView.vue` showed unavailable methods and a download grant without a private repository | Fixed |
| F3 | P0 | `internal/distribution/service.go` `Grant`/`Consume` bound os/arch/version; `kind` came from the query | Fixed, schema 36 |
| F4 | P0 | Install commands in `command.go` / `instructions.go` could continue after a failed download or checksum | Fixed |
| F5 | P1 | `JobInspector.vue` left stale approval context, hid errors, and let an older poll overwrite a newer result | Fixed |
| F6 | P1 | Teams navigation ignored a delegated manager of an empty group | Fixed via `team_access` |
| F7 | P2 | Attention `can_act`, total on an out-of-range page, and an open cursor during follow-up queries | Fixed |
| F8 | P2 | Global search raced on input/close and fanned out definition requests | Fixed with server search and separate catalog generation |
| F9 | P2 | Inspector header overlap, clipped Artifacts tab, attention row padding, small-graph empty canvas | Fixed in CSS and rechecked on screenshots |
| F10 | P2 | `docs/installation/public.md` still described the public channel as unpublished | Fixed |

## F1 / F2 — public install catalog

Reproduction on baseline: with no Distribution settings, the wizard had no usable public DEB/Compose/binary path.

Fix: `InstallCatalog()` uses GitHub Releases only when no custom source is configured and the public catalog is enabled. `Current()` stays the signed private channel used by runner updates. Public URLs are not stored as user settings. A configured custom source that is missing a key, manifest, or valid signature fails closed.

Regression: `internal/distribution/public_test.go`, including `TestCustomSourceDoesNotFallBackToGitHub` and `TestDevBuildDoesNotInventAPublishedRunner`.

## F3 — grant kind

Reproduction: a grant created for one artifact kind could be presented with another `kind` query value because consume matched only os/arch/version.

Fix: `migrations/00036_distribution_grant_kind.sql` deletes outstanding 15-minute grants instead of guessing kind, then stores `kind`, `sha256`, and `source`. `Consume` requires the same kind, checksum, and custom source.

Regression: `TestDownloadGrantIsBoundToArtifactKind`. Upgrade rehearsal: one schema-35 grant was revoked; user `upgrade-user` remained.

## F4 — fail-closed install

Fix: generated commands run in a subshell with `set -eu`. `TestFailClosedDebStopsBeforeInstall` checks that install does not run after a bad checksum.

## F5 — approval context

Fix: job context loads use an abort controller and generation. Errors stay visible. Stale responses are ignored. Approval actions stay disabled while context is stale.

## F6 — empty group manager

Fix: organization list returns `team_access` from owner/admin role, a manager binding, or `group.manage`. The sidebar uses that flag. A dedicated integration test for an empty delegated group was not added in this pass.

## F7 / F8 — attention and search

Attention closes the cursor before count and action refinement, returns the real total, and applies `mine` before pagination. Search uses `GET /api/v1/search`. Catalog loading uses its own generation so typing does not drop project hits.

## F9 — visual

Rechecked after the CSS change: gate inspector at 1440/1280/768/390, dark RU 1280, attention light EN and dark RU, expanded 160-job group, Compose logs. Artifacts wraps instead of clipping at 1280. Small graphs no longer fill the leftover viewport.

## Remaining

- systemd enrollment, doctor, and service restart: BLOCKED (PID 1 is `tini`).
- Native arm64 execution: BLOCKED on this amd64 host.
- OpenTofu/Terraform: SKIP, tools not installed.
- Approval E2E covers author, reviewer, observer, self-approval denial, and duplicate 409. Quorum with two reviewers, concurrent approve/reject, live permission revocation, expiry, and a deliberately delayed response were not added as separate Playwright cases.
- GitHub Actions on the pull request head are not yet recorded here.
