# Failure and recovery

`scripts/github/publish.sh` is the writer. `stage` may create a draft and copy a missing version tag. `complete` undrafts and moves aliases only after attestations, asset bytes, and anonymous pull match. A trap reports a partial publication when a write already happened and tells the operator to retry the original artifact. It does not call the write a success.

GitHub concurrency group `release-publish-<ref>` with `cancel-in-progress: false` serializes retries of one tag. A different version uses a different group, so it does not cancel this one. GitHub can still cancel an older pending run that shares a group. There is no cross-service transaction between GHCR and Releases.

| Case | Implementation | Local fake result |
|---|---|---|
| First publication | draft, upload, version tags, then complete | PASS |
| Same bytes again | no second image copy and no second create | PASS |
| Same commit, RC then stable | distinct version tags, no `sha-` tag, different stored bytes | PASS |
| Existing matching version tag | copy skipped | PASS inside the republish case |
| Conflicting digest | refuse before create or copy | PASS, no WRITE |
| Existing draft | upload only missing names | covered by the upload loop; a second full success continues the draft |
| Partial assets | upload missing names while the release is a draft | PASS via the runner-copy retry |
| Asset name collision | fake `gh release upload` exits if the name exists | exercised when a second tag reused the asset store; production keys assets by release |
| Checksum mismatch | `sha256sum -c` fails before login | PASS, no WRITE |
| Extra asset | `diff -qr` fails | PASS as a failure |
| Server present, runner missing | runner copy is retried, server is not recopied | PASS |
| Docs missing | alias promotion does not run | PASS |
| Missing attestations | `gh attestation verify` fails before undraft when required | PASS, `latest` not moved |
| API rate limit or timeout before write | first tag read fails | PASS, no WRITE |
| GHCR connection refused | digest read fails before create | PASS, no WRITE |
| Expired workflow artifact | not simulated; the operator stops and does not rebuild over the tag | documented, NOT RUN as a timer |
| Two releases at once | separate concurrency groups | design, NOT RUN on Actions |
| Deleted or moved tag | `version.sh` and `gh api commits/<tag>` | PASS |
| Older stable after a newer stable | alias compare-and-swap | PASS for `latest` |
| RC or beta after stable | prerelease path skips alias promotion | PASS |
| Anonymous pull fails | refuse before aliases | PASS |
| Immutable published release missing a file | refuse, no upload | PASS |

`--clobber` is not used. Reads retry up to three times on timeout, rate limit, or 502/503. Writes are not retried inside the script. The operator reruns the job.

Stable documentation is not committed by the release job. `scripts/docs/record-stable.sh` only edits a checkout and tells the owner to merge it.
