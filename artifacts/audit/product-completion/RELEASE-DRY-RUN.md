# Release dry-run

No tag was created. No image was pushed. No GitHub Release was published.

## Local checks

- `bash scripts/github/policy_test.sh` passed, including version diagnostics, conflict refusal, idempotent republish, anonymous-pull failure before undraft, and alias promotion rules.
- `bash scripts/github/test.sh` passed.
- `shellcheck -S warning scripts/github/*.sh` passed.
- `actionlint` passed.
- `scripts/github/prepare-release.sh` is available locally and refuses the current tree because CHANGELOG still starts at 0.3.5 and HEAD is not a release commit on main for a new version.

## Not run

- Multi-arch OCI image build. Docker is available in this environment after setup, but a full release image rehearsal was not executed in this turn.
- Native arm64 execution.
- Anonymous GHCR pull of a published package.
- DEB install on a clean VM and systemd acceptance.

The next real release must use a new tag after the owner decides the version and merges the changelog change.
