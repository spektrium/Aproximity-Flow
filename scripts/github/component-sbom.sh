#!/usr/bin/env bash
# SBOM the files that are actually shipped. Syft is pinned by install-syft.sh.
set -euo pipefail
set -a
# shellcheck disable=SC1091
source dist/ci/release.env
set +a
command -v syft >/dev/null
scan() {
    local source=$1 destination=$2 name=$3
    shift 3
    syft "$source" -o "spdx-json=$destination" --source-name "$name" --source-version "$VERSION" "$@"
}
for part in server runner docs; do
    for arch in amd64 arm64; do
        scan "oci-archive:dist/ci/$part.oci.tar" "dist/public/sbom-$part-linux-$arch.spdx.json" "$part-$arch" \
            --platform "linux/$arch"
    done
done
for arch in amd64 arm64; do
    # Syft 1.58 has no deb: source scheme. file: selects the .deb archive cataloger.
    scan "file:dist/public/aproximity-runner_${VERSION}_${arch}.deb" \
        "dist/public/sbom-aproximity-runner-deb-$arch.spdx.json" "aproximity-runner-$arch"
    scan "file:dist/public/aproximity-runner_${VERSION}_linux_${arch}.tar.gz" \
        "dist/public/sbom-aproximity-runner-linux-$arch.spdx.json" "runner-binary-$arch"
    scan "file:dist/public/flow_${VERSION}_linux_${arch}.tar.gz" \
        "dist/public/sbom-flow-linux-$arch.spdx.json" "flow-$arch"
done
