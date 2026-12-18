# SBOM and provenance

## Software SBOM

`internal/release.SPDX` still writes SPDX 2.3 for Go modules and direct npm packages. `creationInfo.created` uses `CREATED` or `SOURCE_DATE_EPOCH` when one is set, otherwise the wall clock. A unit test sets `SOURCE_DATE_EPOCH=1700000000` and expects `2023-11-14T22:13:20Z`. The document must not contain the word `signature`.

Command: `go test ./internal/release`. Architecture x86_64. Source: working tree on `3cde8f8b6c8cc19c1048b41b751a2027fd1e0432`. Result: PASS.

This SBOM is the toolchain bill. It is not an image or package scan.

## Component SBOMs

`scripts/github/install-syft.sh` pins Syft v1.58.0. amd64 archive sha256 `8bf6b1b9f1cd0b9eaca595f8f4b45f5d2815850a5b0f78d31fac0023772d24e8`. arm64 archive sha256 `3d9c44f7ce58599d3bd81461dfec1db79d0df5590485376831b079896448b1e2`. `component-sbom.sh` scans each OCI archive per platform and the deb and tar archives.

The rehearsal on `e8fb23e` reached this step. Syft rejected `deb:` because that is not a source scheme in 1.58.0. The script now passes the package as `file:`. A local Syft 1.58.0 scan of a fixture `aproximity-runner_0.3.5-rc.1_amd64.deb` wrote package `aproximity-runner` version `0.3.5-rc.1` with type `deb`. The OCI and tar component SBOMs from that GitHub run were not saved: the job stopped on the first deb. Do not treat the script's presence as a complete generated SBOM.

## Provenance

GitHub package builds set `AFLOW_OCI_ATTEST=1`, which selects Buildx `--provenance=mode=max` and `--sbom=true`. The manifest checker then requires two attestation manifests in addition to linux/amd64 and linux/arm64. Woodpecker leaves the flag unset, so its indexes stay without those manifests.

The release workflow attests with `actions/attest-build-provenance@4d101475d8b20a2381f78447822ac1eab6504dd8` and `actions/attest@1e69f48acb82d1966a394da916b4c1698aa569d6`, both tagged v4.2.2 and resolved as lightweight commits. `publish.sh complete` runs `gh attestation verify` when `AFLOW_REQUIRE_ATTESTATIONS=1`. Dry-run and `plan.sh` do not push attestations.

`build-statement.json` records `signed: false` and `slsa_level: null`. Verification steps are in `VERIFY.md`, generated at package time, and in [docs/operations/release-recovery.md](../../../docs/operations/release-recovery.md). Checksum verification, registry authentication, and build provenance are separate.

No attestation was published. No SLSA level is claimed. OCI provenance generation was NOT RUN because Docker is not installed.
