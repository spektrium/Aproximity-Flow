# Release artifact matrix

`scripts/github/inventory.py` rejects a directory that is missing a name, contains an extra file, or has an empty required file. Names use the product version, not the Debian `~` form. For version `VERSION`:

| Asset | Required |
|---|---|
| `aproximity-runner_VERSION_amd64.deb` | yes |
| `aproximity-runner_VERSION_arm64.deb` | yes |
| `aproximity-runner_VERSION_linux_amd64.tar.gz` | yes |
| `aproximity-runner_VERSION_linux_arm64.tar.gz` | yes |
| `flow_VERSION_linux_amd64.tar.gz` | yes |
| `flow_VERSION_linux_arm64.tar.gz` | yes |
| `sbom-server-linux-amd64.spdx.json` | yes |
| `sbom-server-linux-arm64.spdx.json` | yes |
| `sbom-runner-linux-amd64.spdx.json` | yes |
| `sbom-runner-linux-arm64.spdx.json` | yes |
| `sbom-docs-linux-amd64.spdx.json` | yes |
| `sbom-docs-linux-arm64.spdx.json` | yes |
| `sbom-aproximity-runner-deb-amd64.spdx.json` | yes |
| `sbom-aproximity-runner-deb-arm64.spdx.json` | yes |
| `sbom-aproximity-runner-linux-amd64.spdx.json` | yes |
| `sbom-aproximity-runner-linux-arm64.spdx.json` | yes |
| `sbom-flow-linux-amd64.spdx.json` | yes |
| `sbom-flow-linux-arm64.spdx.json` | yes |
| `compose.yml` | yes |
| `compose.runner.yml` | yes |
| `env.example` | yes |
| `aproximity-flow-VERSION-source.tar.gz` | yes |
| `docs-VERSION.tar.gz` | yes |
| `LICENSE` | yes |
| `THIRD_PARTY_NOTICES.md` | yes |
| `third-party-licenses.tar.gz` | yes |
| `sbom.spdx.json` | yes |
| `release-notes.md` | yes |
| `VERIFY.md` | yes |
| `build-statement.json` | yes |
| `release-manifest.json` | yes |
| `SHA256SUMS` | yes |

OCI tags are not GitHub Release files. The required tag is `VERSION`. Stable may also receive `X`, `X.Y`, and `latest` after the complete set is verified. Digests live in `release-manifest.json`.

`release-manifest.json` schema 2 carries product version, channel, repository, full commit, tag, created time, server, runner, CLI, platforms, database schema, runner protocol, module ABI, license, index digests, per-platform digests when the index supplied them, artifact sha256 values, SBOM names, and provenance instructions. `checksums_authenticate_publisher` is false. `slsa_level` is null.

No credentials, production `.env`, tokens, private keys, databases, or user configuration are in this list. The policy fixture and the publisher both reject an unexpected extra file.

Local evidence built real deb and CLI files, not this full matrix. OCI archives, component SBOMs, the docs archive, and `SHA256SUMS` for a complete public directory were not produced on this machine. See [DRY-RUN-RESULTS.md](DRY-RUN-RESULTS.md).
