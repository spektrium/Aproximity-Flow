#!/bin/sh
# Run the pinned builder on the same Docker engine as the Woodpecker step.
set -eu

mode=${1:?Use integration, build, or publish}
case "$mode" in integration|build|publish) ;; *) exit 2 ;; esac
docker info >/dev/null
if [ -z "${BUILD_CA_FILE:-}" ] && [ -r /etc/aflow-ci/ca-bundle.pem ]; then
    BUILD_CA_FILE=/etc/aflow-ci/ca-bundle.pem
fi
suffix=$(od -An -N8 -tx1 /dev/urandom | tr -d ' \n')
builder_tag=aflow-ci-builder:"$suffix"
worker=aflow-ci-worker-"$suffix"
lock=

cleanup() {
    docker rm -fv "$worker" >/dev/null 2>&1 || true
    if [ -n "$lock" ]; then docker rm -v "$lock" >/dev/null 2>&1 || true; fi
    docker image rm "$builder_tag" >/dev/null 2>&1 || true
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# Keep registry login outside the agent's persistent Docker client configuration.
set --
if [ -n "${BUILD_CA_FILE:-}" ]; then
    set -- --secret "id=build-ca,src=$BUILD_CA_FILE"
fi
docker build "$@" -f build/ci-builder/Dockerfile -t "$builder_tag" build/ci-builder

if [ "$mode" = publish ]; then
    # Reserve the name atomically on the dedicated engine. Never remove another job's lock.
    lock=$(docker create --name aflow-ci-publish-lock "$builder_tag" true)
    set -- -e REGISTRY_USERNAME -e REGISTRY_TOKEN -e ARTIFACTORY_TOKEN -e RELEASE_PRIVATE_KEY -e RELEASE_PUBLIC_KEY
else
    set -- --network host --mount type=bind,src=/var/run/docker.sock,dst=/var/run/docker.sock \
        -e AFLOW_TEST_DOCKER_HOST -e AFLOW_CI_ACTION -e CI_PIPELINE_EVENT -e CI_COMMIT_SHA \
        -e CI_COMMIT_TAG -e CI_COMMIT_BRANCH -e CI_COMMIT_REF \
        -e VERSION -e RELEASE_CHANNEL -e TARGET_PLATFORMS -e REGISTRY -e IMAGE_NAMESPACE -e ARTIFACTORY_URL \
        -e DEBIAN_REPOSITORY -e DEBIAN_DISTRIBUTION -e DEBIAN_COMPONENT -e GENERIC_REPOSITORY \
        -e RELEASE_BASE_URL -e SOURCE -e LICENSE
fi
if [ -n "${BUILD_CA_FILE:-}" ]; then
    set -- "$@" -e BUILD_CA_FILE=/tmp/ci-build-ca.pem
fi

set -- "$@" -e HTTP_PROXY -e HTTPS_PROXY -e NO_PROXY -e http_proxy -e https_proxy -e no_proxy
docker create --name "$worker" --label "aflow.ci=$suffix" "$@" "$builder_tag" \
    sh -ec '
        if [ -n "${BUILD_CA_FILE:-}" ]; then
            cp "$BUILD_CA_FILE" /usr/local/share/ca-certificates/aflow-ci.crt
            update-ca-certificates
        fi
        exec sh "scripts/ci/$1.sh"
    ' worker "$mode" >/dev/null

# The checkout lives in a Woodpecker volume. The host daemon cannot bind a
# step-local path. Transfer the checkout through Docker instead.
if [ "$mode" = publish ]; then set --; else set -- --exclude='./dist'; fi
tar "$@" --exclude='./web/node_modules' --exclude='./web/dist' --exclude='./data' \
    --exclude='./artifacts' --exclude='./keys' --exclude='./.env' --exclude='./runner.json' -cf - . |
    docker cp - "$worker:/src"
if [ -n "${BUILD_CA_FILE:-}" ]; then
    docker cp "$BUILD_CA_FILE" "$worker:/tmp/ci-build-ca.pem"
fi
docker start -a "$worker"
if [ "$mode" = build ]; then
    mkdir -p dist
    rm -rf dist/ci dist/release
    docker cp "$worker:/src/dist/ci" dist/
    docker cp "$worker:/src/dist/release" dist/
fi
