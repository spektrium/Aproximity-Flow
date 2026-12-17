# Dry-run results

The full release path builds OCI images, runs Trivy and Syft, installs a deb under systemd, and then stops before GHCR and GitHub Release writes. This machine can run the part that does not need Docker or systemd.

## What ran

`bash scripts/github/test.sh` executes the version rules, the workflow graph, the vulnerability-policy parser, the product-contract reader, shellcheck, and `policy_test.sh`. The publication cases use a fake `gh` and a fake `skopeo` whose digest is the sha256 of bytes stored under a tag key. A later inspect returns those bytes, or "manifest unknown" when the key is absent. It does not echo the local archive's digest unless a copy stored that archive.

`plan.sh` wrote `publication-plan.json` with `writes: false` and did not call the stand-in `gh` or `skopeo`. Result: PASS for that rehearsal boundary.

`make deb VERSION=0.3.5-rc.1` produced both runner packages. `deb-inspect.sh` checked package name, Debian version `0.3.5~rc.1`, architecture, `Depends: adduser, ca-certificates`, maintainer scripts, the binary, the unit, `LICENSE`, and the absence of secret-like paths. Result: PASS for metadata. It does not install the package.

The linux/amd64 CLI archive was extracted and `flow version --json` matched the rehearsal version and the baseline commit. Result: PASS for that binary. The arm64 CLI archive was not built in the pair comparison. The arm64 runner binary was built and identified with `file`. It was not executed.

## What did not run

No `scripts/ci/build.sh`. No docs image. No `arm-smoke.sh`. No `component-sbom.sh`. No `assets.sh` full inventory, because that script also runs Compose and needs the OCI archives and docs preview. No `systemd-acceptance.sh`. No upload and no `docker pull`.

The rehearsal candidate remains `v0.3.5-rc.1` until the owner inserts a new changelog heading. It is not a Git tag and was not pushed.

Planned publication operations, from `plan.sh`, once a real artifact exists:

- create or continue a draft GitHub Release for the exact version tag
- upload missing assets without replacing bytes
- publish server, runner, and docs OCI indexes by version tag
- record GitHub artifact attestations for those index digests
- publish the draft only after checksums, digests, and anonymous pull succeed
- move major, minor, and latest aliases only for a stable release that is still the newest in that series

Those operations were not performed.
