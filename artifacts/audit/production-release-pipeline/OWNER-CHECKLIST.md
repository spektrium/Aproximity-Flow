# Owner checklist

Do this after review. This pull request does not change settings, create tags, or publish images. The project has one maintainer, so the release environment must be approvable by that maintainer alone.

## Branch protection for `main`

1. Settings → Rules → Rulesets → New branch ruleset. Enforcement: Active. Target: `main`.
2. Restrict deletions. Block force pushes. Require a pull request before merging.
3. Require status checks: `ci / go`, `ci / web`, `ci / browser`, `ci / images`, `ci / security`, `ci / workflows`, `documentation / verify`. Add them only after GitHub has shown those names on a green run of this branch. A docs-only pull request still needs `documentation / verify`.
4. Do not require a second reviewer that does not exist. The maintainer must be able to merge their own reviewed release change.

## Tag protection

5. New tag ruleset. Target: `v*`, or a pattern that matches `vX.Y.Z`, `vX.Y.Z-rc.N`, and `vX.Y.Z-beta.N`.
6. Restrict who can create those tags to the maintainer.
7. Block updates and deletions. Do not allow moving `v0.3.3` or `v0.3.5`.
8. Leave historical tags where they are. See [HISTORICAL-RELEASE-RECOVERY.md](HISTORICAL-RELEASE-RECOVERY.md).

## Release environment

9. Settings → Environments → New environment `release`.
10. Required reviewers: the maintainer, if GitHub requires a reviewer record. Do not add a second person. A wait timer is optional and should stay short enough that the maintainer can approve their own release.
11. Deployment branches: protected tags only, if that limit is available. Do not include `main` or pull request refs.
12. No production secrets are required for the GitHub path. `GITHUB_TOKEN` is the publisher. Do not add a PAT unless a later run proves `packages: write` cannot create the first package.

## GHCR

13. After the first real publish, open `ghcr.io/spektrium/aproximity-flow/server`, `runner`, and `docs`.
14. Link each package to `spektrium/Aproximity-Flow`. Grant Actions from this repository.
15. Change visibility to public only when the maintainer wants anonymous pulls. Until then, anonymous pull fails and the workflow must not be described as a public install. On 2026-12-17 all three tag-list URLs returned 401.
16. Confirm an anonymous `docker pull` of the exact version tag, then of the digest, from a machine that is not logged in.

## Pages, Actions, scanning

17. Pages source remains the GitHub Actions workflow `pages.yml`. Confirm the `github-pages` environment still deploys only from `main` and that the deploy job refuses a `github.sha` that is no longer `main`.
18. Settings → Actions → General → Workflow permissions: read by default. The release and Pages jobs request their own writes.
19. Require approval for first-time contributors and for pull requests from outside collaborators, if those toggles exist.
20. Enable secret scanning and push protection if the plan includes them. Do not disable them to make a release pass.
21. Immutable releases, if the account offers them, fit this lifecycle only when the one allowed publish transition is draft to published. The workflow edits a draft and then publishes it once. It must not need a second edit of an immutable published release. If the product's immutable-release switch forbids that final edit, leave the switch off and rely on the script's refusal to upload into a published release.

## First real release

22. Choose the next version. Run `scripts/github/prepare-changelog.sh X.Y.Z`, write the notes, commit, and merge to `main`. Do not reuse 0.3.5. `v0.3.5-rc.1` is only a rehearsal label.
23. On current `main`, create an annotated tag `vX.Y.Z-rc.N` or `vX.Y.Z` at that commit. Push only that tag.
24. Approve the `release` environment when the gate is green.
25. Watch stage, attest, and complete. If complete fails on anonymous pull, make the three packages public and rerun complete. Do not rebuild.
26. From another machine, check `SHA256SUMS`, `gh attestation verify`, and `docker pull` by digest.
27. Only then open a pull request that moves the stable documentation pointer. The release job must not push to `main`.
