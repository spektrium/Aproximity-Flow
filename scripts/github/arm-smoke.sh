#!/usr/bin/env bash
set -euo pipefail
for part in server runner; do
    skopeo --override-os linux --override-arch arm64 copy "oci-archive:dist/ci/$part.oci.tar" \
        "docker-archive:$RUNNER_TEMP/${part}-arm.tar:smoke/$part:arm64"
    docker load -i "$RUNNER_TEMP/${part}-arm.tar"
    flag=version
    if [[ $part == server ]]; then flag=--version; fi
    test "$(docker run --platform linux/arm64 --rm "smoke/$part:arm64" "$flag")" = "$VERSION"
done
