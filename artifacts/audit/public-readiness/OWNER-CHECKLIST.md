# Owner checklist

## Before changing visibility

1. Review the PR, its actual head SHA and all checks. Verify screenshot rights and inspect the [tour](../../../docs/portal/tour.md), original design references, comparison image, reports and historical screenshots.
2. Resolve [licensing](LICENSE-REVIEW.md), contributor rights and notices. Approve [branding](../../../TRADEMARKS.md). Move restricted material to private storage. Review the [exposure report](PUBLIC-EXPOSURE-AUDIT.md), history, author data, all refs, issues, reviews, logs, Actions artifacts and package metadata. Revoke and rotate any exposures and approve cleanup separately.
3. In General set description to “Self-hosted CI/CD and infrastructure automation with distributed Docker runners”. Use https://spektrium.github.io/Aproximity-Flow/ once live. Upload [social preview](../../../docs/assets/branding/social-preview.png). Add topics ci-cd, devops, self-hosted, automation, golang, vue, docker, ansible, terraform, opentofu and infrastructure-as-code. Enable Issues and optionally Discussions.
4. Require reviewed PRs and successful go, web, browser, images, security and verify checks for main. Confirm exact names on the PR. Block force pushes and deletion. Restrict creation of v* tags to release maintainers and forbid modification and deletion.
5. Set Actions defaults to read-only. Require review of fork runs, restrict allowed actions, limit retention, audit existing secrets and remove private deployment credentials from public workflows. Protect the release environment with required reviewers, no self-approval and tags only. Restrict github-pages to main. Check plan availability before relying on these controls.
6. Enable private vulnerability reporting, secret scanning and push protection where available, Dependabot alerts and security updates. Verify the private reporting route. Keep auto-merge off.
7. Check GHCR package linkage, repository Actions access and token permissions for both images. Keep JFrog credentials in the trusted private pipeline. Review Pages access separately. Configure Settings → Pages → GitHub Actions only once content is cleared for exposure. If the private plan prevents this, repeat after visibility changes.
8. After reviewed merge, run release dispatch with a candidate tag string only. Verify multiarch output, manifests, notes, DEBs, restore and recovery. Confirm nothing was published. Resolve outstanding blockers before proceeding.

## Visibility and post-publication

9. The owner changes visibility manually. Verify anonymous repository and documentation access, Pages deployment, mobile layout, search, archive links and badges.
10. Create the agreed protected version tag only after review. Watch validation, all checks, build and the publication approval. Verify the release, asset list, checksums, OCI digests, prerelease flag and stable ordering. Review [recovery](RELEASE-AUTOMATION-REPORT.md) on any partial failure.
11. Manually check both packages are public. Use a fresh Docker config without login and pull both pinned images on real amd64 and arm64 hosts. Repeat the [installation rehearsal](INSTALLATION-ACCEPTANCE.md) with no private access and have an independent user follow the guide.
