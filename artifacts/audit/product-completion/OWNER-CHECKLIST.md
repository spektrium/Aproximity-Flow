# Owner checklist

This pull request does not change repository settings, create tags, or publish images.

## Before merge

1. Review schema 32, the manager-to-developer compatibility change, and the expanded custom-role catalog.
2. Keep hierarchy off until the owner accepts `TestHierarchyActorOperationScopeMatrix` on an isolated copy. The automated matrix passed; default remains off.
3. Do not merge this branch into protected `main` without the owner's decision.

## Repository settings

Use the existing production checklist in `artifacts/audit/production-release-pipeline/OWNER-CHECKLIST.md` and add:

4. Protect tags `v*`. Do not move `v0.3.3`, `v0.3.5`, or `v0.3.6`.
5. Keep the `release` environment approvable by the single maintainer.
6. Required checks remain `ci / go`, `ci / web`, `ci / browser`, `ci / images`, `ci / security`, `ci / workflows`, and `documentation / verify`.
7. GHCR packages stay private until the owner chooses public visibility. Anonymous pull is required before a public install claim.
8. Pages remains the `pages` workflow from `main`.

## Next release

9. Choose the next version. Do not reuse 0.3.6.
10. Run `sh scripts/github/prepare-changelog.sh X.Y.Z`, replace placeholder notes, then `sh scripts/github/prepare-release.sh X.Y.Z`.
11. Open a pull request, wait for required checks, merge to `main`.
12. Create the new tag on that verified commit.
13. Let the workflow build, attest, and complete the draft. Do not publish an empty GitHub Release by hand.
14. After publication, verify anonymous pulls, DEB install, Compose smoke, and native arm64 separately from QEMU.

## Installation acceptance still required

- Clean VM install and upgrade from schema 23, 29, 30, and 31.
- Backup and restore of database, keys, and artifacts.
- systemd runner service.
- Independent public installation.
