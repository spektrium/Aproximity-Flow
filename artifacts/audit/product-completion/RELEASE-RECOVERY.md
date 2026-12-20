# Release recovery

GHCR and GitHub Releases are not one transaction. Recovery uses the original verified artifact.

## Order

1. Quality gate writes `dist/quality-gate.json`. A failed gate uploads that report.
2. Packaging builds one commit and version.
3. Publication writes version tags and a draft release with assets.
4. Anonymous pull of each index and required platform digest must succeed.
5. Only then is the draft published.
6. Stable aliases move only from published non-draft releases, and only when this version is the newest published stable in that series.

## Failure cases

- Published release without assets: refuse. Do not republish `v0.3.3`, `v0.3.5`, or `v0.3.6`.
- Digest conflict: fail the workflow. Do not overwrite a published binary or image.
- Anonymous pull failure: leave the release as a draft. Do not move `latest`.
- Partial image copy: retry the publish job with the original artifact. Do not rebuild another commit under the same tag.
- Older release job: alias promotion is serialized by the `release-alias-promotion` concurrency group and refuses to move an alias backward onto an older digest when a newer published release owns it.

## Operator steps

1. Read the job summary and `quality-gate` artifact.
2. If the draft exists and assets match the original digests, rerun the publish job.
3. If a published release is incomplete, stop and ask the owner. Do not move the tag.
4. Confirm anonymous pull of the version tag and digest from a logged-out machine before calling the install public.
