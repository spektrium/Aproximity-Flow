# Owner checklist

Do these steps yourself. This repository's settings were not changed by the readiness work. Required approvals stay at 0 while there is one maintainer. Do not turn on both a required reviewer and "prevent self-review" on the release environment. That combination would make a release impossible.

The check names below are the job names reported by the Checks API on `5362f311c727181c4c9f5f20beae8a11c2b3f5bb`: `go`, `web`, `browser`, `images`, `security`, `verify`. After this PR's next push, confirm those same names on the new run before saving the ruleset. Do not require `rehearsal / build` or `deploy`. Those jobs are conditional.

## Before changing visibility

1. Read the final HEAD, this checklist, [license](LICENSE-REVIEW.md), [exposure](PUBLIC-EXPOSURE-AUDIT.md) and [trademarks](../../../TRADEMARKS.md). Confirm you have the rights to license the program as AGPL-3.0-only. The license file is already the unmodified GNU text. Rights in contributions, the logo, the social preview and historical screenshots are still your decision. The Woodpecker-branded reference images are gone from the current tree and remain in Git history until you authorize a rewrite.
2. In Settings → General set the description to `Self-hosted CI/CD and infrastructure automation with distributed Docker runners`. Set the website to `https://spektrium.github.io/Aproximity-Flow/`. Add topics: `ci-cd`, `devops`, `self-hosted`, `automation`, `golang`, `vue`, `docker`, `ansible`, `terraform`, `opentofu`, `infrastructure-as-code`. Enable Issues. Upload `docs/assets/branding/social-preview.png` only if you accept publishing that image.
3. Create a branch ruleset named `Protect main`. Target the default branch. Set it Active. Restrict deletions. Block force pushes. Require a pull request before merging. Require conversation resolution. Require status checks: `go`, `web`, `browser`, `images`, `security`, `verify`. Require branches to be up to date. Required approvals: 0.
4. Protect release tags with two rulesets so a bypass for creating a tag does not loosen existing tags.
   - `Create release tags`. Target `refs/tags/v*`. Restrict who can create. Include yourself and, when it exists, the release automation identity. Do not grant this to the repository's write role.
   - `Protect release tags`. Target `refs/tags/v*`. Block updates and deletions. Bypass only for yourself, and do not use that bypass to move or delete a tag that already points at a published release.
5. Settings → Actions → General. Workflow permissions: read. Require approval for first-time contributors and for workflows from outside collaborators. Review Actions and organization secrets. Production credentials, JFrog tokens and signing keys stay out of this public repository's Actions secrets. Allow the pinned actions this repository already uses, or GitHub's own actions plus the pinned SHAs in the workflows.
6. Create environment `release`. Deployment branches: selected tags matching `v*.*.*` and `v*.*.*-rc.*` and `v*.*.*-beta.*`, if the plan allows tag filters. If the plan cannot express those patterns, limit the environment to protected tags and create tags only through the ruleset above. Do not add a required reviewer until a second maintainer exists. Record that independent approval is absent. Environment secrets are unnecessary for GHCR when the job uses `GITHUB_TOKEN` with `packages: write`.
7. Environment `github-pages`. Deployment branch: main only.
8. Security, where the plan and visibility allow it: Dependabot alerts, Dependabot security updates, secret scanning, push protection, and private vulnerability reporting. Private vulnerability reporting is the channel named in SECURITY.md. Confirm you can receive those reports. If a control is missing on the current plan, write that down. Do not invent another mailbox.
9. After the first publish, open both GHCR packages `ghcr.io/spektrium/aproximity-flow/server` and `ghcr.io/spektrium/aproximity-flow/runner`. Link them to this repository. Grant Actions from this repository. Make both packages public. From a machine that is not logged in, pull a pinned version. `latest` is not the install you document.
10. Settings → Pages → Source: GitHub Actions. Confirm the deployment comes from main and that the site answers without a GitHub login after the repository is public.

## After merge, still before a public release

11. Change visibility only after you accept the remaining blockers in [FINAL-READINESS.md](FINAL-READINESS.md). Merge does not publish images or change visibility.
12. The first public versions are for testing and evaluation. Do not describe them as production-ready.
13. To publish, push an annotated or lightweight tag `vX.Y.Z`, `vX.Y.Z-rc.N` or `vX.Y.Z-beta.N` that points at a commit on main and matches CHANGELOG. Watch the release workflow. Approve the `release` environment if GitHub still asks. Confirm the built commit SHA. A workflow_dispatch rehearsal builds only and does not publish. Its version string is not a Git tag.
14. If publication stops part-way, follow [docs/operations/release-recovery.md](../../../docs/operations/release-recovery.md). GHCR and GitHub Releases are not one transaction.
15. After a stable tag publishes, record its documentation:

```sh
git fetch origin tag vX.Y.Z
sh scripts/docs/record-stable.sh X.Y.Z "$(git rev-parse vX.Y.Z^{commit})"
```

Merge that change to main. The next documentation deployment on main publishes the new stable archive. An RC does not replace stable.

## Previous checklist

The earlier text required reviewers and no self-approval on the release environment. That instruction is withdrawn for the current single-maintainer project.
