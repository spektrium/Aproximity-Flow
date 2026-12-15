# Release automation

## Current result

`bash scripts/github/test.sh` passed, including `scripts/github/policy_test.sh`. The policy script uses temporary Git repositories and stand-in `gh` and `skopeo` commands. Negative cases fail before a logged write, except the cases that are defined as a partial publication: a runner copy failure after the server copy, and a draft that cannot be published. Those two log the write that already happened and do not move `latest`. Same-digest republish does not copy images again. A different digest is refused. An older stable tag does not move `latest` when a newer stable tag exists. Fork, pull request, branch push and `workflow_dispatch` are refused before any write. Lightweight and annotated tags both peel to the commit, which matches `github.sha` on a tag push.

Official image names remain `ghcr.io/spektrium/aproximity-flow/server` and `ghcr.io/spektrium/aproximity-flow/runner`. Version tags and `sha-<full SHA>` tags are rejected when the remote digest differs. RC and beta do not move `latest`. Recovery steps are in [docs/operations/release-recovery.md](../../../docs/operations/release-recovery.md). GHCR and GitHub Releases are not one transaction. `SHA256SUMS` detects a changed file. It does not authenticate the publisher. Artifact attestations are not added in this change. The signed JFrog path is unchanged.

`actionlint` 1.7.7 reported no workflow findings. Docker, Trivy, a multiarch build and a live GHCR rehearsal did not run here: the `docker` command is not installed. The PR's `rehearsal` job is the build-only check after this branch is pushed. A green rehearsal is not a publication.

## Previous record



| Event | Checks | Output |
| --- | --- | --- |
| PR including forks | ci and documentation | Read-only checks and five-day artifacts. Changes to release tooling also run package.yml with a non-publishing candidate version |
| Main push | Same | Pages from checked main only |
| Weekly or weekly dispatch | Reusable CI, docs, full Go race and base image inspection | No deployment |
| Release dispatch | Validate candidate, reusable checks and packaging | Five-day build artifact only |
| Protected vX.Y.Z, -rc.N or -beta.N push | Check tag, main ancestry and changelog version, CI, docs, multiarch build and smoke | Approved release environment can write GHCR and GitHub Releases |

Production and prerelease publication use the same scripts/ci/build.sh as Woodpecker, Make targets and cmd/release SPDX generator. The GitHub adapter selects the public registry. Woodpecker retains its private signing keys, custom registry, JFrog paths and signed update manifest. Do not feed the flat GitHub inventory to the signed updater. No GitHub signing or attestations are claimed. Consider keyless attestations once plan and identity policy are verified.

- Images are ghcr.io/spektrium/aproximity-flow/server and runner. The server includes the web UI. The version and sha-FULLCOMMIT tags must be missing or digest-identical. Use a new commit to change version labels. No main, PR, dispatch or prerelease promotion. Only the highest stable tag may move latest after the release downloads compare byte-for-byte.
- The build stages Linux amd64 and arm64 OCI archives, validates their indexes, runs amd64 smoke and emulates arm64 version commands. Native arm64 acceptance remains required. Runner DEBs keep upstream filenames and Debian prerelease ordering. CLI tarballs use flow_VERSION_linux_ARCH.tar.gz. Server installation uses the image.
- Public assets include both DEBs, CLI archives, compose.yml, compose.runner.yml, env.example, docs archive, release notes, sbom.spdx.json, release-manifest.json and SHA256SUMS. Check the manifest commit, platform digests and SHA256SUMS. The recorded timestamp uses the source commit epoch. The SPDX generator covers Go and npm metadata, excluding base OS packages.
- Publication is serialized. Review the protected environment before approval. A draft holds assets before image publication. On failure inspect the step summary, draft, release and all tags. Retry only the failed publish job with the original immutable workflow artifact. Matching bytes can be reused. Differences or ambiguous access fail closed. Never retag or replace bytes to force recovery. If artifacts expire or conflict, investigate and choose a new approved version. A partial latest promotion must be reconciled using verified digests.
- The workflow cannot make registry and release writes atomic. Restrict other writers, prevent tag deletion, and review external changes before retry. The private JFrog and Woodpecker endpoints were not exercised.

No official tag, registry write or release was requested for this rehearsal. Run the build-only dispatch after the updated workflow exists on the default branch. Check the PR rehearsal result on the final commit. A rehearsal does not exercise write permissions or recovery from partial publication. For the private distribution contract make release and make verify-release passed locally with a disposable key. This key is never used for publication.
