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
key=${RELEASE_SIGNING_PUBLIC_KEY_FILE:?Set RELEASE_SIGNING_PUBLIC_KEY_FILE}
files=$("${GO:-go}" run "$root/cmd/release" verify --manifest "$manifest" --key "$key" --root "$src" --version "$version" --channel "$channel" --list)

base=${base%/}
prefix="$base/$repo/releases/$version"

upload() {
    file=$1
    remote=$2
    code=$(curl --silent --show-error --output /dev/null --write-out '%{http_code}' --head -H "Authorization: Bearer ${token}" "$remote")
    case "$code" in
        404) ;;
        200) echo "refusing to overwrite $remote" >&2; exit 1 ;;
        *) echo "cannot establish that $remote is absent (HTTP $code)" >&2; exit 1 ;;
    esac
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

for path in $files; do
    upload "$src/$path" "$prefix/$path"
    echo "uploaded $path"
done
upload_if "$src/SHA256SUMS" SHA256SUMS
# Older signed manifests did not list the SBOM.
if ! printf '%s\n' "$files" | grep -Fxq sbom.spdx.json; then
    upload_if "$src/sbom.spdx.json" sbom.spdx.json
fi
upload "$manifest" "$prefix/manifest.json"

pointer="$base/$repo/$channel/manifest.json"
curl --fail --silent --show-error -H "Authorization: Bearer ${token}" -T "$manifest" "$pointer" >/dev/null
echo "updated $channel"
