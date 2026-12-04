#!/bin/sh
set -eu

public_key=${1:?Supply the release public PEM}
: "${VERSION:?}" "${REGISTRY:?}" "${IMAGE_NAMESPACE:?}" "${SOURCE_DATE_EPOCH:?}"
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

mkdir -p "$stage/server/certs" "$stage/runner/certs"
cp deploy/server/compose.yaml deploy/server/compose.external-db.yaml deploy/server/compose.distribution.yaml \
    deploy/server/traefik.dynamic.example.yaml "$stage/server/"
cp deploy/runner/compose.yaml deploy/runner/compose.ca.yaml deploy/runner/compose.trusted.yaml \
    deploy/runner/compose.nosocket.yaml "$stage/runner/"
cp docs/ci/bootstrap-deployment.md "$stage/server/README.md"
cp docs/ci/bootstrap-deployment.md "$stage/runner/README.md"
install -m 0644 "$public_key" "$stage/server/release-public.pem"
install -m 0644 "$public_key" "$stage/server/certs/release-public.pem"

{
    sed -e "s|^AFLOW_SERVER_IMAGE=.*|AFLOW_SERVER_IMAGE=$REGISTRY/$IMAGE_NAMESPACE/server|" \
        -e "s|^AFLOW_SERVER_VERSION=.*|AFLOW_SERVER_VERSION=$VERSION|" \
        -e "s|^AFLOW_RUNNER_IMAGE=.*|AFLOW_RUNNER_IMAGE=$REGISTRY/$IMAGE_NAMESPACE/runner|" \
        -e "s|^AFLOW_RUNNER_REGISTRY=.*|AFLOW_RUNNER_REGISTRY=$REGISTRY|" \
        -e "s|^AFLOW_RUNNER_RELEASE_CHANNEL=.*|AFLOW_RUNNER_RELEASE_CHANNEL=$RELEASE_CHANNEL|" \
        -e "s|^AFLOW_RUNNER_DISTRIBUTION_URL=.*|AFLOW_RUNNER_DISTRIBUTION_URL=$RELEASE_BASE_URL|" \
        -e "s|^AFLOW_RUNNER_APT_URL=.*|AFLOW_RUNNER_APT_URL=$ARTIFACTORY_URL/$DEBIAN_REPOSITORY|" \
        -e "s|^AFLOW_RUNNER_APT_DISTRIBUTION=.*|AFLOW_RUNNER_APT_DISTRIBUTION=$DEBIAN_DISTRIBUTION|" \
        -e "s|^AFLOW_RUNNER_APT_COMPONENT=.*|AFLOW_RUNNER_APT_COMPONENT=$DEBIAN_COMPONENT|" \
        -e 's|^AFLOW_RUNNER_SIGNING_PUBLIC_KEY_FILE=.*|AFLOW_RUNNER_SIGNING_PUBLIC_KEY_FILE=/etc/aflow/distribution/release-public.pem|' \
        deploy/server/.env.example
    printf '\nCOMPOSE_FILE=compose.yaml:compose.distribution.yaml\n'
} > "$stage/server/.env.example"

{
    sed "s|^AFLOW_RUNNER_IMAGE=.*|AFLOW_RUNNER_IMAGE=$REGISTRY/$IMAGE_NAMESPACE/runner:$VERSION|" deploy/runner/.env.example
    printf '\nCOMPOSE_FILE=compose.yaml:compose.ca.yaml\n'
} > "$stage/runner/.env.example"

for component in server runner; do
    out="dist/release/deployment/$component"
    mkdir -p "$out"
    # Preserve the same names, permissions and timestamp for identical inputs.
    tar -C "$stage" --sort=name --mtime="@$SOURCE_DATE_EPOCH" --mode='u+rwX,go+rX,go-w' \
        --owner=0 --group=0 --numeric-owner -czf "$out/aflow-$component-deploy-$VERSION.tar.gz" "$component"
    unpack="$stage/verify-$component"
    mkdir "$unpack"
    tar -xzf "$out/aflow-$component-deploy-$VERSION.tar.gz" -C "$unpack"
    (
        cd "$unpack/$component"
        docker compose --env-file .env.example config --quiet
        if [ "$component" = server ]; then
            docker compose --env-file .env.example -f compose.external-db.yaml -f compose.distribution.yaml config --quiet
            cmp release-public.pem certs/release-public.pem
        else
            for variant in trusted nosocket; do
                docker compose --env-file .env.example -f "compose.$variant.yaml" -f compose.ca.yaml config --quiet
            done
        fi
    )
done
