#!/bin/sh
set -eu

# The worker checkout may contain stale ignored outputs when invoked locally.
rm -rf dist/ci dist/release
sh scripts/ci/prepare-release.sh
set -a
. ./dist/ci/release.env
set +a

export CHANNEL=$RELEASE_CHANNEL
make deb
make sbom
go build -trimpath -o dist/ci/release-tool ./cmd/release

builder=aflow-ci-$(od -An -N8 -tx1 /dev/urandom | tr -d ' \n')
local_prefix=$builder
docker_config=$(mktemp -d)
export DOCKER_CONFIG=$docker_config
cleanup() {
    if [ -n "$builder" ]; then docker buildx rm "$builder" >/dev/null 2>&1 || true; fi
    for component in server runner docs; do
        docker image rm "$local_prefix/$component:$VERSION" >/dev/null 2>&1 || true
    done
    rm -rf "$docker_config"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

set -- --driver-opt image=moby/buildkit:v0.23.2
for variable in HTTP_PROXY HTTPS_PROXY NO_PROXY http_proxy https_proxy no_proxy; do
    eval "value=\${$variable:-}"
    if [ -n "$value" ]; then
        # Buildx parses driver options as CSV. NO_PROXY can contain commas.
        option=$(printf 'env.%s=%s' "$variable" "$value" | sed 's/"/""/g')
        set -- "$@" --driver-opt "\"$option\""
    fi
done
if [ -n "${BUILD_CA_FILE:-}" ]; then
    ca=$(jq -nc --arg file "$BUILD_CA_FILE" '$file')
    printf '[registry."docker.io"]\n  ca = [%s]\n' "$ca" > "$docker_config/buildkitd.toml"
    set -- "$@" --buildkitd-config "$docker_config/buildkitd.toml"
fi
docker buildx create --name "$builder" --driver docker-container "$@" >/dev/null

provenance=false
sbom_flag=false
if [ "${AFLOW_OCI_ATTEST:-}" = 1 ]; then
    provenance=mode=max
    sbom_flag=true
fi
for component in server runner; do
    archive="dist/ci/$component.oci.tar"
    set --
    if [ -n "${BUILD_CA_FILE:-}" ]; then set -- --secret "id=build-ca,src=$BUILD_CA_FILE"; fi
    docker buildx build --builder "$builder" --platform "$TARGET_PLATFORMS" \
        --file "deploy/$component/Dockerfile" --provenance="$provenance" --sbom="$sbom_flag" \
        --tag "$REGISTRY/$IMAGE_NAMESPACE/$component:$VERSION" \
        --build-arg "VERSION=$VERSION" --build-arg "REVISION=$REVISION" \
        --build-arg "CHANNEL=$CHANNEL" --build-arg "CREATED=$CREATED" \
        --build-arg "SOURCE=$SOURCE" --build-arg "LICENSE=$LICENSE" \
        --build-arg "VITE_AFLOW_SOURCE_URL=$SOURCE/commit/$REVISION" \
        --build-arg "SOURCE_DATE_EPOCH=$SOURCE_DATE_EPOCH" \
        --build-arg HTTP_PROXY --build-arg HTTPS_PROXY --build-arg NO_PROXY \
        --output "type=oci,dest=$archive,rewrite-timestamp=true" "$@" .
    skopeo inspect --raw "oci-archive:$archive" > "dist/ci/$component.manifest"
    # Use the current Docker CLI for load. Skopeo's daemon transport in Debian
    # bookworm uses an API version that newer Docker engines reject.
    skopeo --override-os linux --override-arch amd64 copy "oci-archive:$archive" \
        "docker-archive:$docker_config/smoke.tar:$local_prefix/$component:$VERSION"
    docker load --input "$docker_config/smoke.tar"
    rm "$docker_config/smoke.tar"
    layers=$(skopeo --override-os linux --override-arch amd64 inspect --config "oci-archive:$archive" |
        jq -ce '.rootfs.diff_ids')
    if [ "$TARGET_PLATFORMS" != linux/amd64 ]; then
        jq -e '[.manifests[] | select((.annotations["vnd.docker.reference.type"] // "") != "attestation-manifest") | .platform | .os + "/" + .architecture] | sort == ["linux/amd64","linux/arm64"]' \
            "dist/ci/$component.manifest" >/dev/null
        if [ "${AFLOW_OCI_ATTEST:-}" = 1 ]; then
            jq -e '[.manifests[] | select(.annotations["vnd.docker.reference.type"] == "attestation-manifest")] | length >= 2' \
                "dist/ci/$component.manifest" >/dev/null
        fi
        skopeo --override-os linux --override-arch arm64 inspect --config "oci-archive:$archive" |
            jq -e '.os == "linux" and .architecture == "arm64"' >/dev/null
    fi
    docker image inspect "$local_prefix/$component:$VERSION" |
        jq -e --arg version "$VERSION" --arg revision "$REVISION" --arg license "$LICENSE" --argjson layers "$layers" \
            '.[0] | .Architecture == "amd64" and .RootFS.Layers == $layers and
             .Config.Labels["org.opencontainers.image.version"] == $version and
             .Config.Labels["org.opencontainers.image.revision"] == $revision and
             .Config.Labels["org.opencontainers.image.licenses"] == $license' >/dev/null
done

if [ "${CI_PIPELINE_EVENT:-}" = github ]; then
    AFLOW_DOCS_BUILDER=$builder sh scripts/github/release-images.sh
fi
docker buildx rm "$builder"
builder=
sh scripts/ci/smoke-test.sh release "$local_prefix"
