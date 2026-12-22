# Release 0.4.0 checklist

Do not tag or publish from this branch. Merge only after the required checks on the pull request are green.

## Before merge

- [ ] Required checks on this head: `ci / go`, `ci / web`, `ci / browser`, `ci / images`, `ci / security`, `ci / workflows`, `documentation / verify`.
- [ ] Record the wall-clock time of that CI run in the pull request. The local integration package took 406s. The last `main` run was about 8m35s and is not this head.
- [ ] Confirm the diff does not add a product feature, a new dependency, or a second versioning system.

## After merge, before a tag

1. `git fetch origin main` and check out the merged SHA.
2. `sh scripts/github/prepare-release.sh 0.4.0` must print that SHA. It refuses any commit that is not on `origin/main`.
3. Create `v0.4.0` only when you decide to publish. Do not move `v0.3.3`, `v0.3.5`, `v0.3.6`, or the draft `v0.3.7`.
4. `git tag -a v0.4.0 -m "Aproximity Flow 0.4.0" <merged-sha>`
5. `git push origin refs/tags/v0.4.0`
6. Watch the release workflow. It publishes only for a tag push in `spektrium/Aproximity-Flow` after the quality gate. A `workflow_dispatch` rehearsal does not publish.
7. Confirm the release assets, checksums, and GHCR digests. Do not create an empty GitHub Release by hand.
8. From a machine that is not logged in, pull the pinned server and runner digests. A failed anonymous pull is not a successful public install.
9. Record the stable documentation archive:

```sh
git fetch origin tag v0.4.0
sh scripts/docs/record-stable.sh 0.4.0 "$(git rev-parse v0.4.0^{commit})"
```

## Still not accepted

- Public installation from a published release.
- Guest operating-system reboot.
- Infisical Cloud US and Cloud EU.
- S3-compatible storage in this environment.
- Downgrade from schema 35.
