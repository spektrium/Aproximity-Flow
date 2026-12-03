#!/bin/sh
# Check portable checksums, the manifest signature, and each signed artifact.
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
    cd "$dir"
    sha256sum -c "$sums"
)

key=${RELEASE_SIGNING_PUBLIC_KEY_FILE:?Set RELEASE_SIGNING_PUBLIC_KEY_FILE}
"${GO:-go}" run "$root/cmd/release" verify --manifest "$manifest" --key "$key" --root "$dir" \
    --version "${RELEASE_VERIFY_VERSION:-}" --channel "${RELEASE_VERIFY_CHANNEL:-}"

if [ "${VERIFY_IMAGES:-}" = "true" ]; then
    registry=${REGISTRY:?Set REGISTRY}
    namespace=${IMAGE_NAMESPACE:-aproximity}
    version=${VERSION:?Set VERSION}
    for name in server runner; do
        docker buildx imagetools inspect "$registry/$namespace/$name:$version"
    done
fi

echo "release verified"
