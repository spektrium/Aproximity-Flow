# 0.4.5 baseline

- Working branch: `fix/0.4.5-production-polish`
- Base: `origin/main` `984bc5f8312e80575feadec76acbd3a7ba7fa75d` (merge of PR #96). Checked head of PR #96: `2ffcddc2748a54b2d95ef58ae4a6b3d1a1e47a4e`.
- After `git fetch origin main --tags`, `origin/main` was still `984bc5f8312e80575feadec76acbd3a7ba7fa75d`.
- Published stable release: `v0.4.0` (2026-12-22). Tag commit `3bb374886eb1d9f4c27648dfd98abec5f115348c`.
- `v0.4.5` is absent locally and on GitHub (`gh api .../releases/tags/v0.4.5` returned 404). `v0.3.7` remains a draft.
- Server schema on this branch: 36. Runner protocol 2. Module ABI 1–3.
- This change does not tag, publish, merge, or push to `main`.

## Scope

Public runner installation when private Distribution is unset, grant kind binding, approval inspector consistency, team access for an empty delegated group, attention/history pagination and capability, server search, and visual polish of the current design system. Scheduler, engine protocol, ACL model, Infisical, storage, and the pipeline compiler were not rewritten.

## Published v0.4.0 assets rechecked

- `release-manifest.json`: schema 2, tag `v0.4.0`, commit `3bb374886eb1d9f4c27648dfd98abec5f115348c`, runner protocol 2, Module ABI `[1,2,3]`.
- Runner image index: `ghcr.io/spektrium/aproximity-flow/runner:0.4.0` digest `sha256:447a7642d19b43af8b3fed3e053b487671fafa3901e09faf06172bb00cf28b7b`.
- Cached DEB, tar.gz, compose, and manifest checksums matched `SHA256SUMS` for the files present in `/tmp/aflow-v040`.
