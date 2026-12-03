#!/bin/sh
# Check local checksums and, when a public key is set, the manifest signature.
set -eu

root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
dir="$root/dist/release"
sums="$dir/SHA256SUMS"
manifest="$dir/manifest.json"

if [ ! -f "$sums" ] || [ ! -f "$manifest" ]; then
    echo "release files are missing" >&2
    exit 1
fi

(
    cd "$root"
    sha256sum -c "$sums"
)

key=${RELEASE_SIGNING_PUBLIC_KEY_FILE:?Set RELEASE_SIGNING_PUBLIC_KEY_FILE}
go run "$root/cmd/release" verify --manifest "$manifest" --key "$key"

if [ "${VERIFY_IMAGES:-}" = "true" ]; then
    registry=${REGISTRY:?Set REGISTRY}
    namespace=${IMAGE_NAMESPACE:-aproximity}
    version=${VERSION:?Set VERSION}
    for name in server runner; do
        docker buildx imagetools inspect "$registry/$namespace/$name:$version"
    done
fi

echo "release verified"
