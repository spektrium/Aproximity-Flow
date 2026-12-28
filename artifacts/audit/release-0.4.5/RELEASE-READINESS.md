# Release readiness

**Decision: NOT READY**

P0 public catalog and grant binding are implemented, and the local unit, integration, docs, and Playwright suites passed on the working tree. The release is not ready while required installation acceptance is blocked and the pushed head has no recorded CI result.

## Blockers

1. systemd DEB acceptance is BLOCKED on this VM (`tini` is PID 1). Owner needs a systemd host or CI native job for enrollment, service, doctor, revoke, and upgrade with identity preserved.
2. Native arm64 execution is BLOCKED on this amd64 host.
3. GitHub Actions for the pull request head must be green. A previous PR #96 browser run is not evidence for this change.
4. `scripts/github/prepare-release.sh 0.4.5` refuses to tag until the approved commit is on `origin/main`. Local build-only rehearsal of `v0.4.5-rc.1` on `070c8ff34d2b3b1e37b807720ab098ee063b80f7` produced packages, multiarch OCI archives, checksums, SBOM, and a publication plan with `writes: false`. That rehearsal is not a published release and does not replace CI on the pull request head.

## Owner commands after independent review and merge

Do not run these until the reviewed commit is on `main` and required checks are green:

```sh
git fetch origin main --tags
git checkout main
git pull origin main
sh scripts/github/prepare-changelog.sh 0.4.5
sh scripts/github/prepare-release.sh 0.4.5
```

Create tag `v0.4.5` only after that check succeeds on the owner-approved SHA. Do not publish an empty GitHub Release by hand. This agent does not tag, publish, or merge.

## Compatibility

- No runner protocol or Module ABI bump.
- Schema 36 is required. Short-lived download grants are revoked on upgrade.
- v1/v2/v3 documents, existing projects, users, groups, runners, state, secrets, and custom Distribution settings remain in scope.
- GitHub fallback is install metadata only.

## Local checks already run

See `TEST-MATRIX.md`. OpenTofu/Terraform: SKIP. systemd and native arm64 execution: BLOCKED. Local candidate packaging rehearsal: PASS, no publish.
