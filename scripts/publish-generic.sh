#!/bin/sh
# Upload the immutable release directory, then update the channel pointer.
# Versioned objects are not replaced. The channel manifest is the only mutable object.
set -eu

base=${ARTIFACTORY_URL:?Set ARTIFACTORY_URL}
repo=${GENERIC_REPOSITORY:?Set GENERIC_REPOSITORY}
token=${ARTIFACTORY_TOKEN:?Set ARTIFACTORY_TOKEN}
version=${VERSION:?Set VERSION}
channel=${RELEASE_CHANNEL:-stable}

if [ "$version" = "latest" ] || [ "$version" = "dev" ]; then
    echo "VERSION must be an immutable release version" >&2
    exit 2
fi

root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
src="$root/dist/release"
manifest="$src/manifest.json"
if [ ! -f "$manifest" ]; then
    echo "missing signed manifest" >&2
    exit 1
fi
if ! grep -q '"signature"' "$manifest"; then
    echo "refusing to publish an unsigned manifest" >&2
    exit 1
fi

base=${base%/}
prefix="$base/$repo/releases/$version"

upload() {
    file=$1
    remote=$2
    code=$(curl --silent --show-error --output /dev/null --write-out '%{http_code}' --head -H "Authorization: Bearer ${token}" "$remote" || true)
    if [ "$code" = "200" ]; then
        echo "refusing to overwrite $remote" >&2
        exit 1
    fi
    curl --fail --silent --show-error -H "Authorization: Bearer ${token}" -T "$file" "$remote" >/dev/null
}

upload_if() {
    file=$1
    rel=$2
    if [ -f "$file" ]; then
        upload "$file" "$prefix/$rel"
        echo "uploaded $rel"
    fi
}

upload_if "$manifest" manifest.json
upload_if "$src/SHA256SUMS" SHA256SUMS
upload_if "$src/sbom.spdx.json" sbom.spdx.json
upload_if "$src/binaries/linux-amd64/aproximity-runner" binaries/linux-amd64/aproximity-runner
upload_if "$src/binaries/linux-arm64/aproximity-runner" binaries/linux-arm64/aproximity-runner
for package in "$src"/deb/*.deb; do
    if [ -f "$package" ]; then
        upload_if "$package" "deb/$(basename "$package")"
    fi
done

pointer="$base/$repo/$channel/manifest.json"
curl --fail --silent --show-error -H "Authorization: Bearer ${token}" -T "$manifest" "$pointer" >/dev/null
echo "updated $channel"
