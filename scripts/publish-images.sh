#!/bin/sh
# Publish server and runner images. Credentials come from the environment and stdin, not from argv.
set -eu

registry=${REGISTRY:?Set REGISTRY}
namespace=${IMAGE_NAMESPACE:-aproximity}
version=${VERSION:?Set VERSION}
platforms=${TARGET_PLATFORMS:-linux/amd64}
channel=${RELEASE_CHANNEL:-stable}

if [ "$version" = "latest" ] || [ "$version" = "dev" ]; then
    echo "VERSION must be an immutable release version" >&2
    exit 2
fi
case "$channel" in
    stable|beta|testing) ;;
    *)
        echo "RELEASE_CHANNEL must be stable, beta, or testing" >&2
        exit 2
        ;;
esac

user=${REGISTRY_USERNAME:?Set REGISTRY_USERNAME}
token=${REGISTRY_TOKEN:?Set REGISTRY_TOKEN}

config_dir=${DOCKER_CONFIG:-}
if [ -z "$config_dir" ]; then
    config_dir=$(mktemp -d)
    trap 'rm -rf "$config_dir"' EXIT
    export DOCKER_CONFIG="$config_dir"
fi

printf '%s' "$token" | docker login "$registry" --username "$user" --password-stdin >/dev/null

if ! docker buildx version >/dev/null 2>&1; then
    echo "docker buildx is required" >&2
    exit 1
fi

root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
created=$(date -u +%Y-%m-%dT%H:%M:%SZ)
revision=${REVISION:-unknown}
source=${SOURCE:-https://github.com/spektrium/Aproximity-Flow}
license=${LICENSE:-AGPL-3.0-only}

for name in server runner; do
    if docker buildx imagetools inspect "$registry/$namespace/$name:$version" >/dev/null 2>&1; then
        echo "refusing to overwrite $name:$version" >&2
        exit 1
    fi
done

build_one() {
    name=$1
    file=$2
    docker buildx build \
        --platform "$platforms" \
        --file "$root/$file" \
        --build-arg "VERSION=$version" \
        --build-arg "REVISION=$revision" \
        --build-arg "CHANNEL=$channel" \
        --build-arg "CREATED=$created" \
        --build-arg "SOURCE=$source" \
        --build-arg "LICENSE=$license" \
        --tag "$registry/$namespace/$name:$version" \
        --tag "$registry/$namespace/$name:$channel" \
        --push \
        "$root"
}

build_one server deploy/server/Dockerfile
build_one runner deploy/runner/Dockerfile

for name in server runner; do
    docker buildx imagetools inspect "$registry/$namespace/$name:$version" >/dev/null
done

echo "published $registry/$namespace/server:$version and runner:$version"
