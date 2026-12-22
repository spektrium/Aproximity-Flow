# Release 0.4.0 checklist

Do not tag or publish from this branch. Merge only after the required checks on the current pull request head are green.

Verified CI SHA before the closeout commit: `958f0577426056b14a713bfb8381a6421ffc9b70`. The commit that updates this checklist cannot contain its own CI result. Read that result from the pull request checks.

## Before merge

- [x] Required checks on `958f057`: `ci / go`, `ci / web`, `ci / browser`, `ci / images`, `ci / security`, `ci / workflows`, `documentation / verify`. All succeeded.
- [x] Required CI wall clock on that head: 10m14s. The 14 second overrun is not a release blocker. No check was disabled.
- [x] Closeout mask lifecycle, stored-log fail-closed read, and local S3-compatible smoke passed.
- [ ] Required checks on the head that contains this checklist are green. Confirm them on the pull request. Do not add a commit only to copy that SHA here.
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

## Post-publication acceptance

- Public installation from the published `v0.4.0` assets. This cannot be checked before publication.

## Still unverified

- Guest operating-system reboot. This environment has no `/dev/kvm`.
- Infisical Cloud US and Cloud EU. No cloud credentials were used.
- Downgrade from schema 35. Downgrade is not supported.
