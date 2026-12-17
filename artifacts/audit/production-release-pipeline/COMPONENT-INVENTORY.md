# Component inventory

Public GitHub names stay `ghcr.io/spektrium/aproximity-flow/server` and `ghcr.io/spektrium/aproximity-flow/runner`. This change adds `ghcr.io/spektrium/aproximity-flow/docs` from `documentation/Dockerfile`. GitHub Pages remains the public portal. The CI builder and dev/test images are not release components.

| Component | Build path | Architectures | Release? |
|---|---|---|---|
| Server OCI | `scripts/ci/build.sh` → `deploy/server/Dockerfile` | linux/amd64, linux/arm64 | yes |
| Runner OCI | `scripts/ci/build.sh` → `deploy/runner/Dockerfile` | linux/amd64, linux/arm64 | yes |
| Docs OCI | `scripts/github/release-images.sh` when `CI_PIPELINE_EVENT=github` | linux/amd64, linux/arm64 | yes, GitHub only |
| `aproximity-runner` deb | `make deb` → `scripts/build-deb.sh` | amd64, arm64 | yes |
| Runner archive | `scripts/github/assets.sh` | linux/amd64, linux/arm64 | yes |
| Flow CLI archive | `scripts/github/assets.sh` via `make build-cli` | linux/amd64, linux/arm64 | yes |
| SPDX software SBOM | `make sbom` / `cmd/release sbom` | toolchain modules | yes |
| Component SBOMs | `scripts/github/component-sbom.sh` (Syft 1.58.0) | per image, deb, and archive | yes, when Syft runs |
| Compose, env example, source archive, docs archive, license, notices, checksums, manifest | `scripts/github/assets.sh` and `manifest.py` | n/a | yes |
| Signed JFrog update manifest | `cmd/release` and `scripts/ci/publish.sh` | existing channel | unchanged, not mixed with the public integrity manifest |

The docs image is built only on the GitHub path, before `docker buildx rm`. Woodpecker does not set `AFLOW_OCI_ATTEST`, so its indexes stay without the GitHub attestation manifests. The public manifest schema is 2. The signed distribution manifest stays on its own schema.

Windows and macOS are not official platforms. Alpha and SemVer build metadata are not release channels.

Technical versions in the public manifest come from `internal/engine/runners.go` (`CurrentProtocolVersion`, `ModuleABIMax`) and the highest `migrations/NNNNN_*.sql`. A local contract check expects schema 31, protocol 2, and ABI 1–3.
