# Final readiness

Baseline `3cde8f8b6c8cc19c1048b41b751a2027fd1e0432`. The pull-request head is the commit that contains this file. No tag was created. No GitHub Release was edited. No image was pushed. Repository settings were not changed.

## Verdicts

1. **CI quality-gate readiness: passed on `e8fb23e`.** The `ci` workflow, including the browser job, passed. `actionlint` 1.7.7 and shellcheck 0.9.0 passed locally. A full local `go test ./...` and the frontend suites were not repeated in the later image-fix commits.

2. **Release-build readiness: partial.** On `e8fb23e` the rehearsal built the images, passed smokes, deb inspection, systemd acceptance, and Trivy for server, runner, and docs on amd64 and arm64. Syft 1.58.0 then rejected the `deb:` source scheme, so the component SBOM set and `SHA256SUMS` were not finished. A local fixture `.deb` scanned with `file:` produced package `aproximity-runner` `0.3.5-rc.1`. That GitHub run has not been accepted.

3. **Publication-implementation readiness: ready for review, not live.** `publish.sh` and the stateful fake registry covered conflict, retry, partial copy, RC then stable from one commit, missing attestations, checksum failure, and anonymous-pull failure. The fake is not GHCR.

4. **Live publication acceptance: not accepted.** No protected tag was pushed and no publication job ran.

5. **Public installation readiness: not accepted.** All five GitHub Releases have zero assets. Anonymous tag-list requests for server, runner, and docs returned HTTP 401. No independent install was attempted.

There is no overall production-ready verdict.

## First real release

Follow [OWNER-CHECKLIST.md](OWNER-CHECKLIST.md). Choose a new version, update the changelog, merge, push one annotated tag, approve environment `release`, and rerun only the original artifact if a step fails. Make the three GHCR packages public and prove an anonymous pull before documenting a public install. Move the stable docs pointer in a later pull request.
