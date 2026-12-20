# Release root cause

## Failed run

- Release: https://github.com/spektrium/Aproximity-Flow/releases/tag/v0.3.6
- Workflow: https://github.com/spektrium/Aproximity-Flow/actions/runs/50286168074
- Validate job: 155104568119
- Commit: `d04c4ac894fb63200940c959c15a4727966e2d25`

## Cause

`scripts/github/version.sh` compared the tag version with the first `##` heading in `CHANGELOG.md`. For tag `v0.3.6` the heading was `0.3.5`. The check failed closed and blocked packaging. The comparison itself was correct. The tag was created before the changelog heading existed, and the failure printed no expected or actual version.

## Fix

Validation stays in place. `version.sh` now prints the reason, expected version, actual heading, tag, commit, and channel, and writes a job summary. `scripts/github/prepare-release.sh` checks SemVer, an unused tag, the changelog heading, placeholder notes, and that HEAD is on `origin/main`. It does not create a tag or publish a release.

This change does not move `v0.3.6`, does not republish `v0.3.3` or `v0.3.5`, and does not assign the next version. The owner chooses the next version, updates CHANGELOG, merges to main, and only then creates a new tag.
