#!/bin/sh
# Upload .deb packages to an Artifactory Debian repository.
# The deploy URL and matrix properties are the documented local-repository upload.
# Repository signing is configured in Artifactory. This script does not disable APT verification.
set -eu

base=${ARTIFACTORY_URL:?Set ARTIFACTORY_URL}
repo=${DEBIAN_REPOSITORY:?Set DEBIAN_REPOSITORY}
distribution=${DEBIAN_DISTRIBUTION:?Set DEBIAN_DISTRIBUTION}
component=${DEBIAN_COMPONENT:-main}
token=${ARTIFACTORY_TOKEN:?Set ARTIFACTORY_TOKEN}
version=${VERSION:?Set VERSION}

case "$version" in
    dev)
        debver=0.0.0~dev
        ;;
    v*)
        debver=${version#v}
        ;;
    latest)
        echo "VERSION must be an immutable release version" >&2
        exit 2
        ;;
    *)
        debver=$version
        ;;
esac

root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
base=${base%/}

for arch in amd64 arm64; do
    package="$root/dist/release/deb/aproximity-runner_${debver}_${arch}.deb"
    if [ ! -f "$package" ]; then
        echo "missing $package" >&2
        exit 1
    fi
    target="$base/$repo/pool/aproximity-runner_${debver}_${arch}.deb;deb.distribution=${distribution};deb.component=${component};deb.architecture=${arch}"
    code=$(curl --silent --show-error --output /dev/null --write-out '%{http_code}' --head -H "Authorization: Bearer ${token}" "$base/$repo/pool/aproximity-runner_${debver}_${arch}.deb" || true)
    if [ "$code" = "200" ]; then
        echo "refusing to overwrite $arch package" >&2
        exit 1
    fi
    curl --fail --silent --show-error -H "Authorization: Bearer ${token}" -T "$package" "$target" >/dev/null
    echo "uploaded $arch"
done

meta="$base/$repo/dists/$distribution/InRelease"
code=$(curl --silent --show-error --output /dev/null --write-out '%{http_code}' --head -H "Authorization: Bearer ${token}" "$meta" || true)
if [ "$code" != "200" ]; then
    release="$base/$repo/dists/$distribution/Release"
    code=$(curl --silent --show-error --output /dev/null --write-out '%{http_code}' --head -H "Authorization: Bearer ${token}" "$release" || true)
    if [ "$code" != "200" ]; then
        echo "Debian metadata is not available yet. Confirm repository signing in Artifactory." >&2
        exit 1
    fi
    echo "Release is present. InRelease was not. Confirm the repository signing key."
else
    echo "InRelease is present"
fi
