#!/bin/sh
set -eu

die() { printf '%s\n' "$*" >&2; exit 2; }
export LC_ALL=C
. ./scripts/ci/release.env

commit=$(git rev-parse HEAD)
[ "$commit" = "${CI_COMMIT_SHA:?Woodpecker commit SHA is required}" ] || die 'Checkout SHA differs from CI_COMMIT_SHA'
[ -z "$(git status --porcelain --untracked-files=normal)" ] || die 'The checkout differs from the Git commit'
case "${CI_PIPELINE_EVENT:-}" in
    github)
        # GitHub uses the same builder, never the Artifactory publisher.
        sh scripts/github/version.sh "v$VERSION" > /dev/null
        REGISTRY=ghcr.io
        IMAGE_NAMESPACE=spektrium/aproximity-flow
        TARGET_PLATFORMS=linux/amd64,linux/arm64
        RELEASE_BASE_URL=$SOURCE/releases/download/v$VERSION
        ;;
    tag)
        tag=${CI_COMMIT_TAG:-}
        printf '%s\n' "$tag" | grep -Eq '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$' || die 'A release tag must be vX.Y.Z'
        [ "${CI_COMMIT_REF:-}" = "refs/tags/$tag" ] || die 'Tag and ref differ'
        [ "$(git rev-parse --verify "refs/tags/$tag^{commit}")" = "$commit" ] || die 'Local tag does not point to the checkout'
        VERSION=${tag#v}
        RELEASE_CHANNEL=stable
        ;;
    manual)
        [ "${CI_COMMIT_BRANCH:-}" = main ] && [ "${AFLOW_CI_ACTION:-}" = release ] || die 'Manual release requires main and AFLOW_CI_ACTION=release'
        : "${VERSION:?Set VERSION for a manual release}"
        RELEASE_CHANNEL=${RELEASE_CHANNEL:-testing}
        [ "$RELEASE_CHANNEL" = testing ] || die 'Stable releases require a protected vX.Y.Z tag'
        ;;
    *) die 'Only explicit manual releases and version tags can publish' ;;
esac

printf '%s\n' "$VERSION" | grep -Eq '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z]+([.-][0-9A-Za-z]+)*)?$' &&
    [ "${#VERSION}" -le 63 ] || die 'VERSION must be X.Y.Z or X.Y.Z-prerelease'
case "$TARGET_PLATFORMS" in
    linux/amd64|linux/amd64,linux/arm64) ;;
    *) die 'TARGET_PLATFORMS must be linux/amd64 or linux/amd64,linux/arm64' ;;
esac

printf '%s\n' "$REGISTRY" | grep -Eq '^[a-z0-9][a-z0-9.-]*(:[0-9]+)?$' || die 'Set REGISTRY to a Docker registry host[:port]'
printf '%s\n' "$IMAGE_NAMESPACE" | grep -Eq '^[a-z0-9]+([._/-][a-z0-9]+)*$' || die 'Invalid IMAGE_NAMESPACE'
for value in "$DEBIAN_REPOSITORY" "$DEBIAN_DISTRIBUTION" "$DEBIAN_COMPONENT" "$GENERIC_REPOSITORY" "$LICENSE"; do
    printf '%s\n' "$value" | grep -Eq '^[A-Za-z0-9][A-Za-z0-9._-]*$' || die 'Invalid repository, distribution, component or license'
done
ARTIFACTORY_URL=${ARTIFACTORY_URL%/}
RELEASE_BASE_URL=${RELEASE_BASE_URL:-$ARTIFACTORY_URL/$GENERIC_REPOSITORY}
RELEASE_BASE_URL=${RELEASE_BASE_URL%/}
set -- "$RELEASE_BASE_URL" "$SOURCE"
if [ "$CI_PIPELINE_EVENT" != github ]; then set -- "$@" "$ARTIFACTORY_URL"; fi
for value do
    printf '%s\n' "$value" | grep -Eq '^https://[a-zA-Z0-9][a-zA-Z0-9.-]*(:[0-9]+)?(/[A-Za-z0-9._/-]+)?$' || die 'Set HTTPS ARTIFACTORY_URL, RELEASE_BASE_URL and SOURCE without credentials or query'
done

# One timestamp for the version, OCI labels, bundles and signed manifest.
SOURCE_DATE_EPOCH=$(git show -s --format=%ct "$commit")
CREATED=$(date -u -d "@$SOURCE_DATE_EPOCH" +%Y-%m-%dT%H:%M:%SZ)
install -d dist/ci
{
    for name in VERSION RELEASE_CHANNEL TARGET_PLATFORMS REGISTRY IMAGE_NAMESPACE ARTIFACTORY_URL \
        DEBIAN_REPOSITORY DEBIAN_DISTRIBUTION DEBIAN_COMPONENT GENERIC_REPOSITORY RELEASE_BASE_URL SOURCE LICENSE \
        SOURCE_DATE_EPOCH CREATED; do
        eval "value=\${$name}"
        printf '%s=%s\n' "$name" "$value"
    done
    printf 'REVISION=%s\n' "$commit"
} > dist/ci/release.env
printf 'Release %s (%s), commit %s, platforms %s\n' "$VERSION" "$RELEASE_CHANNEL" "$commit" "$TARGET_PLATFORMS"
