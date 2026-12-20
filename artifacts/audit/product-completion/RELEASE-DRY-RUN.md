# Release dry-run

No tag was created. No image was pushed. No GitHub Release was published.

## Local checks

- `bash scripts/github/policy_test.sh` passed, including version diagnostics, conflict refusal, idempotent republish, anonymous-pull failure before undraft, alias promotion, a newer stable after a previous Release, a source-only Release, a missing blob, a rerun, and recovery after a partial image copy.
- `bash scripts/github/test.sh` passed.
- `shellcheck -S warning scripts/github/*.sh` passed.
- `actionlint` passed.
- `scripts/github/prepare-release.sh` is available locally and refuses the current tree because CHANGELOG still starts at 0.3.5 and HEAD is not a release commit on main for a new version.

## Not run

- Multi-arch OCI image build in this local environment. GitHub `rehearsal / build` on `b68d87a` built `0.3.5-rc.1`, ran Trivy and Syft, and passed amd64 systemd acceptance without publishing.
- Native arm64 execution.
- Anonymous GHCR pull of a published package.
- Independent DEB install outside that rehearsal.

The next real release must use a new tag after the owner decides the version and merges the changelog change.
