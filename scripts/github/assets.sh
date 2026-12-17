#!/usr/bin/env bash
# GitHub has a flat asset namespace. Keep the signed, hierarchical JFrog contract separate.
set -euo pipefail
set -a
# shellcheck disable=SC1091
source dist/ci/release.env
set +a
umask 022
mkdir -p dist/public
cp -L compose.yml compose.runner.yml LICENSE THIRD_PARTY_NOTICES.md dist/public/
tar --mtime="@$SOURCE_DATE_EPOCH" --owner=0 --group=0 --numeric-owner --sort=name \
    -czf dist/public/third-party-licenses.tar.gz THIRD_PARTY_LICENSES
git archive --format=tar.gz --prefix="aproximity-flow-${VERSION}/" \
    -o "dist/public/aproximity-flow-${VERSION}-source.tar.gz" HEAD
cp dist/release/deb/*.deb dist/release/sbom.spdx.json dist/public/
sed "s/^AFLOW_SERVER_VERSION=$/&$VERSION/;s|runner:$|runner:$VERSION|" env.example > dist/public/env.example
for file in compose.yml compose.runner.yml; do
    component=runner
    if [[ $file == compose.yml ]]; then component=server; fi
    POSTGRES_PASSWORD=fixture AFLOW_DATABASE_URL=fixture docker compose --env-file dist/public/env.example -f "dist/public/$file" config --images |
        grep -Fx "$REGISTRY/$IMAGE_NAMESPACE/$component:$VERSION"
done

native=amd64
case "$(uname -m)" in
    aarch64|arm64) native=arm64 ;;
    x86_64) native=amd64 ;;
esac
for arch in amd64 arm64; do
    runner_stage=$(mktemp -d)
    install -m 0755 "dist/release/binaries/linux-$arch/aproximity-runner" "$runner_stage/aproximity-runner"
    install -m 0644 LICENSE THIRD_PARTY_NOTICES.md "$runner_stage/"
    tar --mtime="@$SOURCE_DATE_EPOCH" --owner=0 --group=0 --numeric-owner --sort=name \
        --mode=u+rwX,go+rX,go-w -czf "dist/public/aproximity-runner_${VERSION}_linux_${arch}.tar.gz" -C "$runner_stage" .
    rm -rf "$runner_stage"
    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" make build-cli CHANNEL="$RELEASE_CHANNEL"
    cli_stage=$(mktemp -d)
    install -m 0755 bin/flow "$cli_stage/flow"
    install -m 0644 LICENSE THIRD_PARTY_NOTICES.md "$cli_stage/"
    tar --mtime="@$SOURCE_DATE_EPOCH" --owner=0 --group=0 --numeric-owner --sort=name \
        --mode=u+rwX,go+rX,go-w -czf "dist/public/flow_${VERSION}_linux_${arch}.tar.gz" -C "$cli_stage" .
    rm -rf "$cli_stage"
    if [[ $arch == "$native" ]]; then
        check=$(mktemp -d)
        tar -xzf "dist/public/flow_${VERSION}_linux_${arch}.tar.gz" -C "$check"
        test "$("$check/flow" version)" = "$VERSION"
        test "$("$check/flow" --version)" = "$VERSION"
        "$check/flow" version --json | jq -e --arg sha "$REVISION" '.revision==$sha and .version=="'"$VERSION"'"' >/dev/null
        "$check/flow" lint examples/docs/first-run.yaml
        "$check/flow" compile examples/docs/first-run.yaml >/dev/null
        if "$check/flow" lint examples/docs/first-run.yaml /dev/null; then
            echo "invalid pipeline was accepted" >&2
            exit 1
        fi
        tar -xzf "dist/public/aproximity-runner_${VERSION}_linux_${arch}.tar.gz" -C "$check"
        test "$("$check/aproximity-runner" version)" = "$VERSION"
        test "$("$check/aproximity-runner" --version)" = "$VERSION"
        rm -rf "$check"
    fi
done
tar --mtime="@$SOURCE_DATE_EPOCH" --owner=0 --group=0 --numeric-owner --sort=name \
    -czf "dist/public/docs-$VERSION.tar.gz" -C dist/docs .
for part in server runner docs; do
    skopeo inspect --raw "oci-archive:dist/ci/$part.oci.tar" | cmp - "dist/ci/$part.manifest"
done
bash scripts/github/component-sbom.sh
python3 scripts/github/manifest.py
(cd dist/public && rm -f SHA256SUMS && sha256sum -- * > SHA256SUMS && sha256sum --strict -c SHA256SUMS)
python3 scripts/github/inventory.py check dist/public
