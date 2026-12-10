#!/bin/sh
set -eu
test "${DOCS_PUBLIC_REVIEWED:-}" = true
: "${DOCS_RELEASE:?}" "${DOCS_REGISTRY:?}" "${DOCS_REPOSITORY:?}" "${CI_COMMIT_SHA:?}"
: "${DOCS_REGISTRY_USER:?}" "${DOCS_REGISTRY_PASSWORD:?}"
test "$(git rev-parse HEAD)" = "$CI_COMMIT_SHA"
sh scripts/docs/check-release.sh "$DOCS_RELEASE"
image="$DOCS_REGISTRY/$DOCS_REPOSITORY:$DOCS_RELEASE-$CI_COMMIT_SHA"
# One target compiles the published examples. The final image contains only the static server.
docker build -f documentation/Dockerfile --target pipeline-check .
docker build -f documentation/Dockerfile --build-arg DOCS_SOURCE_REF="$CI_COMMIT_SHA" \
    --build-arg DOCS_RELEASE="$DOCS_RELEASE" -t "$image" .
sh scripts/docs/smoke.sh "$image"
export DOCKER_CONFIG
DOCKER_CONFIG=$(mktemp -d)
trap 'rm -rf "$DOCKER_CONFIG"' EXIT
printf '%s' "$DOCS_REGISTRY_PASSWORD" | docker login "$DOCS_REGISTRY" --username "$DOCS_REGISTRY_USER" --password-stdin
docker push "$image"
docker image inspect --format '{{range .RepoDigests}}{{println .}}{{end}}' "$image" \
    | grep -F "$DOCS_REGISTRY/$DOCS_REPOSITORY@sha256:" > .docs-deploy-image
test "$(wc -l < .docs-deploy-image)" = 1
