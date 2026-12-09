#!/bin/sh
# Called only by the release publisher with the immutable build outputs present.
set -eu
set -a
. ./dist/ci/release.env
set +a
: "${REGISTRY_USERNAME:?}" "${REGISTRY_TOKEN:?}" "${ARTIFACTORY_TOKEN:?}" \
  "${RELEASE_PRIVATE_KEY:?}" "${RELEASE_PUBLIC_KEY:?}"

umask 077
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
export DOCKER_CONFIG="$work/docker"
mkdir "$DOCKER_CONFIG"

printf '%s' "$RELEASE_PRIVATE_KEY" | base64 -d > "$work/private.pem"
printf '%s' "$RELEASE_PUBLIC_KEY" | base64 -d > "$work/public.pem"
# Reject control characters and curl config metacharacters in a bearer token.
case "$ARTIFACTORY_TOKEN" in
    *[!A-Za-z0-9._~+/=-]*) echo 'Invalid Artifactory bearer token format' >&2; exit 2 ;;
esac
printf 'header = "Authorization: Bearer %s"\n' "$ARTIFACTORY_TOKEN" > "$work/curl.conf"
unset RELEASE_PRIVATE_KEY RELEASE_PUBLIC_KEY ARTIFACTORY_TOKEN

root=dist/release
generic="$ARTIFACTORY_URL/$GENERIC_REPOSITORY"
debian="$ARTIFACTORY_URL/$DEBIAN_REPOSITORY"
prefix="releases/$VERSION"

sh scripts/ci/sign-release.sh "$work/private.pem" "$work/public.pem" > "$work/files"
rm -f "$work/private.pem"
printf '%s\n' SHA256SUMS manifest.json >> "$work/files"
for component in server runner; do
    cp "dist/ci/$component.manifest" "$work/$component.manifest"
done

printf '%s\n' "$REGISTRY_TOKEN" | docker login "$REGISTRY" -u "$REGISTRY_USERNAME" --password-stdin
unset REGISTRY_TOKEN

fail() { printf '%s\n' "$*" >&2; exit 1; }
http() {
    curl --config "$work/curl.conf" --silent --show-error --proto '=https' \
        --connect-timeout 15 --max-time 300 --write-out '%{http_code}' "$@"
}

# Existing bytes may be reused. All other statuses fail closed, including auth
# failures. Compare GET responses because a HEAD cannot prove file contents.
file_probe() {
    local state
    state=$(http --output "$work/response" "$2")
    case "$state" in
        200) cmp -s "$root/$1" "$work/response" || fail "Immutable artifact differs: $2" ;;
        404) ;;
        *) fail "Cannot inspect artifact (HTTP $state): $2" ;;
    esac
    printf '%s\n' "$state"
}

file_put() {
    local state checksum
    checksum=$(sha256sum < "$root/$1")
    state=$(http --output "$work/response" --header "X-Checksum-Sha256: ${checksum%% *}" \
        --upload-file "$root/$1" "$2")
    case "$state" in 200|201|204) ;; *) fail "Upload failed (HTTP $state): $2" ;; esac
}

immutable() {
    state=$(file_probe "$1" "$2")
    if [ "$state" = 404 ]; then file_put "$1" "${3:-$2}"; fi
    [ "$(file_probe "$1" "$2")" = 200 ] || fail "Cannot read back: $2"
}

image_probe() {
    if skopeo inspect --authfile "$DOCKER_CONFIG/config.json" --raw "docker://$2" > "$work/remote" 2> "$work/oci-error"; then
        cmp -s "$work/$1.manifest" "$work/remote" || fail "OCI digest differs: $2"
        printf '%s\n' present
    elif grep -Eiq 'manifest unknown|name unknown' "$work/oci-error"; then
        printf '%s\n' absent
    else
        fail "Cannot inspect OCI reference: $2"
    fi
}

image_copy() {
    skopeo copy --all --preserve-digests --authfile "$DOCKER_CONFIG/config.json" "$1" "docker://$2"
}

# Preflight every immutable destination before the first upload. JFrog ACLs
# deny overwrite on immutable paths, closing the preflight/upload race.
while IFS= read -r file; do file_probe "$file" "$generic/$prefix/$file" >/dev/null; done < "$work/files"
for arch in amd64 arm64; do
    file="deb/aproximity-runner_${VERSION}_$arch.deb"
    file_probe "$file" "$debian/pool/${file##*/}" >/dev/null
done
for component in server runner; do
    image_probe "$component" "$REGISTRY/$IMAGE_NAMESPACE/$component:$VERSION" >/dev/null
done

for component in server runner; do
    image="$REGISTRY/$IMAGE_NAMESPACE/$component:$VERSION"
    if [ "$(image_probe "$component" "$image")" = absent ]; then
        image_copy "oci-archive:dist/ci/$component.oci.tar" "$image"
    fi
    [ "$(image_probe "$component" "$image")" = present ] || fail "OCI reference is missing: $image"
done
for arch in amd64 arm64; do
    file="deb/aproximity-runner_${VERSION}_$arch.deb"
    target="$debian/pool/${file##*/}"
    immutable "$file" "$target" "$target;deb.distribution=$DEBIAN_DISTRIBUTION;deb.component=$DEBIAN_COMPONENT;deb.architecture=$arch"
done
while IFS= read -r file; do
    immutable "$file" "$generic/$prefix/$file"
done < "$work/files"

. ./scripts/deb-version.sh
package_version=$(deb_version "$VERSION")

# Wait for JFrog's asynchronous APT index. Validate the indexed version,
# architecture and checksum as well as the raw artifact read-back above.
for arch in amd64 arm64; do
    index="$debian/dists/$DEBIAN_DISTRIBUTION/$DEBIAN_COMPONENT/binary-$arch/Packages.gz"
    file="deb/aproximity-runner_${VERSION}_$arch.deb"
    sha=$(sha256sum < "$root/$file")
    attempt=0
    while :; do
        state=$(http --output "$work/packages.gz" "$index")
        case "$state" in
            200)
                gzip -dc "$work/packages.gz" > "$work/packages"
                if awk -v version="$package_version" -v architecture="$arch" -v sum="${sha%% *}" '
                    BEGIN { RS=""; FS="\n" }
                    { delete field; for (i=1; i<=NF; i++) {
                        key=$i; sub(/:.*/, "", key)
                        val=$i; sub(/^[^:]*:[ \t]*/, "", val)
                        field[key]=val
                    } }
                    field["Package"] == "aproximity-runner" && field["Version"] == version &&
                        field["Architecture"] == architecture && field["SHA256"] == sum { found=1 }
                    END { exit !found }
                ' "$work/packages"; then break; fi
                ;;
            404) ;;
            *) fail "Cannot verify APT index (HTTP $state): $index" ;;
        esac
        attempt=$((attempt + 1))
        [ "$attempt" -lt 24 ] || fail "APT index does not contain $VERSION/$arch with the published checksum"
        sleep 5
    done
done

# An indexed package is not sufficient for clients that require signed APT metadata.
apt_release="$debian/dists/$DEBIAN_DISTRIBUTION"
case "$(http --output "$work/inrelease" "$apt_release/InRelease")" in
    200) grep -q '^-----BEGIN PGP SIGNED MESSAGE-----' "$work/inrelease" || fail 'APT InRelease is not signed' ;;
    404)
        [ "$(http --output "$work/response" "$apt_release/Release")" = 200 ] &&
            [ "$(http --output "$work/response" "$apt_release/Release.gpg")" = 200 ] &&
            [ -s "$work/response" ] || fail 'APT Release or Release.gpg is missing'
        ;;
    *) fail 'Cannot read APT InRelease' ;;
esac

# OCI aliases are convenient discovery. The signed Generic pointer is the
# channel of record and is the last mutation across repositories.
for component in server runner; do
    image="$REGISTRY/$IMAGE_NAMESPACE/$component"
    image_copy "docker://$image:$VERSION" "$image:$RELEASE_CHANNEL"
    [ "$(image_probe "$component" "$image:$RELEASE_CHANNEL")" = present ] || fail "Missing OCI channel: $image:$RELEASE_CHANNEL"
done
file_put manifest.json "$generic/$RELEASE_CHANNEL/manifest.json"
[ "$(file_probe manifest.json "$generic/$RELEASE_CHANNEL/manifest.json")" = 200 ] || fail 'Channel read-back failed'
printf 'Published %s (%s), commit %s\n%s/%s/manifest.json\n' \
    "$VERSION" "$RELEASE_CHANNEL" "$REVISION" "$RELEASE_BASE_URL" "$RELEASE_CHANNEL"
jq -r '.images[] | "\(.reference)@\(.digest)"' "$root/manifest.json"
