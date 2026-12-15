#!/usr/bin/env bash
# GitHub has a flat asset namespace. Keep the signed, hierarchical JFrog contract separate.
set -euo pipefail
set -a
source dist/ci/release.env
mkdir dist/public
cp -L compose.yml compose.runner.yml LICENSE THIRD_PARTY_NOTICES.md dist/public/
if [ -d THIRD_PARTY_LICENSES ]; then
    tar --mtime="@$SOURCE_DATE_EPOCH" --owner=0 --group=0 --sort=name -czf "dist/public/third-party-licenses.tar.gz" THIRD_PARTY_LICENSES
fi
git archive --format=tar.gz --prefix="aproximity-flow-${VERSION}/" -o "dist/public/aproximity-flow-${VERSION}-source.tar.gz" HEAD
cp dist/release/{deb/*.deb,sbom.spdx.json} dist/public/
sed "s/^AFLOW_SERVER_VERSION=$/&$VERSION/;s|runner:$|runner:$VERSION|" env.example > dist/public/env.example
for file in compose.yml compose.runner.yml; do
    POSTGRES_PASSWORD=fixture AFLOW_DATABASE_URL=fixture docker compose --env-file dist/public/env.example -f "dist/public/$file" config --images |
        grep -Fx "$REGISTRY/$IMAGE_NAMESPACE/$(if [[ $file == compose.yml ]]; then echo server; else echo runner; fi):$VERSION"
done
for arch in amd64 arm64; do
    CGO_ENABLED=0 GOOS=linux GOARCH=$arch make build-cli CHANNEL="$RELEASE_CHANNEL"
    tar --mtime="@$SOURCE_DATE_EPOCH" --owner=0 --group=0 -czf "dist/public/flow_${VERSION}_linux_$arch.tar.gz" -C bin flow
done
tar -czf "dist/public/docs-$VERSION.tar.gz" -C dist/docs .
for part in server runner; do
    skopeo inspect --raw "oci-archive:dist/ci/$part.oci.tar" | cmp - "dist/ci/$part.manifest"
done
python3 scripts/github/manifest.py
(cd dist/public && sha256sum * >SHA256SUMS && sha256sum --strict -c SHA256SUMS)
