#!/bin/sh
# Build the documentation image on the same clock and platforms as the GitHub release.
# Woodpecker does not call this script. The signed JFrog channel does not publish this image.
set -eu
set -a
. ./dist/ci/release.env
set +a
provenance=false
sbom_flag=false
if [ "${AFLOW_OCI_ATTEST:-}" = 1 ]; then
    provenance=mode=max
    sbom_flag=true
fi
archive=dist/ci/docs.oci.tar
builder=${AFLOW_DOCS_BUILDER:?documentation image needs the release buildx builder}
stable=$(tr -d '[:space:]' < documentation/stable)
if [ ! -f "documentation/archives/$stable/index.html" ]; then
    echo "documentation/archives/$stable is missing; run scripts/docs/backfill-released.sh before the image build" >&2
    exit 1
fi
# The portal treats DOCS_RELEASE as a stable X.Y.Z directory. RC and beta keep that
# argument empty so the site stays a preview; OCI labels still carry the candidate version.
docs_release=$VERSION
case $VERSION in
    *-*) docs_release= ;;
esac
docker buildx build --builder "$builder" --platform "$TARGET_PLATFORMS" \
    --file documentation/Dockerfile --provenance="$provenance" --sbom="$sbom_flag" \
    --tag "$REGISTRY/$IMAGE_NAMESPACE/docs:$VERSION" \
    --build-arg "VERSION=$VERSION" --build-arg "REVISION=$REVISION" \
    --build-arg "CREATED=$CREATED" --build-arg "SOURCE=$SOURCE" --build-arg "LICENSE=$LICENSE" \
    --build-arg "DOCS_SOURCE_REF=$REVISION" --build-arg "DOCS_RELEASE=$docs_release" \
    --output "type=oci,dest=$archive,rewrite-timestamp=true" .
skopeo inspect --raw "oci-archive:$archive" > dist/ci/docs.manifest
jq -e '[.manifests[] | select((.annotations["vnd.docker.reference.type"] // "") != "attestation-manifest") | .platform | .os + "/" + .architecture] | sort == ["linux/amd64","linux/arm64"]' \
    dist/ci/docs.manifest >/dev/null
skopeo --override-os linux --override-arch arm64 inspect --config "oci-archive:$archive" |
    jq -e --arg version "$VERSION" --arg revision "$REVISION" --arg license "$LICENSE" \
        '.os == "linux" and .architecture == "arm64" and
         .config.Labels["org.opencontainers.image.version"] == $version and
         .config.Labels["org.opencontainers.image.revision"] == $revision and
         .config.Labels["org.opencontainers.image.licenses"] == $license and
         .config.User == "101:101"' >/dev/null
