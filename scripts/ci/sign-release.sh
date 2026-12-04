#!/bin/sh
# Generate and verify all signed local release files. Print the verified paths.
set -eu
set -a
. ./dist/ci/release.env
set +a
private_key=${1:?Supply the signing key path}
public_key=${2:?Supply the verification key path}
root=dist/release
verify=dist/ci/release-tool
temp=$(mktemp -d)
trap 'rm -rf "$temp"' EXIT

sh scripts/ci/bundles.sh "$public_key"
printf '# Aproximity Flow %s\n\nChannel: %s\nCommit: %s\nOCI platforms: %s\n\nSee %s/blob/%s/CHANGELOG.md for the change history.\n' \
    "$VERSION" "$RELEASE_CHANNEL" "$REVISION" "$TARGET_PLATFORMS" "$SOURCE" "$REVISION" > "$root/release-notes.md"

set --
for component in server runner; do
    skopeo inspect --raw "oci-archive:dist/ci/$component.oci.tar" > "$temp/$component.manifest"
    cmp "dist/ci/$component.manifest" "$temp/$component.manifest"
    sum=$(sha256sum < "$temp/$component.manifest")
    set -- "$@" --image "$REGISTRY/$IMAGE_NAMESPACE/$component:$VERSION@sha256:${sum%% *}"
done
set -- "$@" --image-platform linux/amd64
if [ "$TARGET_PLATFORMS" != linux/amd64 ]; then set -- "$@" --image-platform linux/arm64; fi
"$verify" manifest --version "$VERSION" --channel "$RELEASE_CHANNEL" --commit "$REVISION" \
    --released-at "$CREATED" --module-abi 1 --base-url "$RELEASE_BASE_URL" --root "$root" --out "$root" \
    --notes "$root/release-notes.md" --key "$private_key" "$@" >&2
"$verify" verify --manifest "$root/manifest.json" --key "$public_key" --root "$root" \
    --version "$VERSION" --channel "$RELEASE_CHANNEL" --list > "$temp/files"
[ "$(wc -l < "$temp/files")" -eq 8 ]
cat "$temp/files"
(cd "$root" && sha256sum --strict -c SHA256SUMS) >&2
