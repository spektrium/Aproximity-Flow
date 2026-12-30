#!/usr/bin/env bash
# Run on a disposable native systemd VM, from an extracted verified-release.
set -euo pipefail
arch=$(dpkg --print-architecture)
case "$(uname -m):$arch" in x86_64:amd64|aarch64:arm64) ;; *) exit 78 ;; esac
test "$arch" = "${1:?pass amd64 or arm64}"
scripts=$(cd "$(dirname "$0")" && pwd)
python3 "$scripts/inventory.py" check public
(cd public && sha256sum --strict --quiet -c SHA256SUMS)
version=$(jq -er .version public/release-manifest.json)
jq -e --arg sha "${GITHUB_SHA:?set the expected revision}" --arg v "${VERSION:?set the expected version}" \
    '.commit==$sha and .version==$v' public/release-manifest.json >/dev/null
work=$(mktemp -d)
prefix=aflow-native-$(openssl rand -hex 8)
cleanup() {
    if [[ -n ${docs:-} ]]; then docker rm -f "$docs" >/dev/null; fi
    rm -rf "$work"
    for part in server runner docs; do docker image rm "$prefix/$part:$version" >/dev/null 2>&1 || true; done
}
trap cleanup EXIT
for part in server runner docs; do
    ref="ghcr.io/spektrium/aproximity-flow/$part:$version"
    archive="oci-archive:ci/$part.oci.tar"
    index=$(skopeo inspect --raw "$archive" | sha256sum | cut -d' ' -f1)
    jq -e --arg ref "$ref" --arg digest "sha256:$index" '.images[$ref]==$digest' public/release-manifest.json >/dev/null
    if [[ $part == server ]]; then
        server_index=$index
        platform=$(skopeo inspect --raw "$archive" | jq -er --arg arch "$arch" '.manifests[] | select(.platform.os=="linux" and .platform.architecture==$arch) | .digest')
    fi
    skopeo --override-arch "$arch" copy "$archive" "docker-archive:$work/$part.tar:$prefix/$part:$version"
    docker load -i "$work/$part.tar"
    test "$(docker inspect --format '{{.Architecture}}' "$prefix/$part:$version")" = "$arch"
done
test "$(docker inspect -f '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$prefix/server:$version")" = "$GITHUB_SHA"
(cd "$scripts/../.." && sh scripts/ci/smoke-test.sh ui "$prefix")
printf 'UI PASS revision=%s arch=%s index=sha256:%s platform=%s\n' "$GITHUB_SHA" "$arch" "$server_index" "$platform"
cp public/compose{,.runner}.yml public/"aproximity-runner_${version}_${arch}.deb" "$work/"
cp "$scripts"/{systemd-acceptance.sh,../ci/smoke-test.sh} "$work/"
tar -xzf "public/flow_${version}_linux_${arch}.tar.gz" -C "$work" ./flow
cd "$work"
test "$(./flow version)" = "$version"
docs=$(docker run -d --read-only --tmpfs /tmp:rw,noexec,nosuid,nodev,size=16m,mode=1777 "$prefix/docs:$version")
for _ in {1..15}; do
    if docker exec "$docs" wget -Y off -q -O /dev/null http://127.0.0.1:8080/healthz; then break; fi
    sleep 1
done
docker exec "$docs" wget -Y off -q -O /dev/null http://127.0.0.1:8080/healthz
docker rm -f "$docs"
docs=''
sudo env VERSION="$version" AFLOW_NATIVE_IMAGES="$prefix" AFLOW_SYSTEMD_RESULT=acceptance.txt \
    bash systemd-acceptance.sh "aproximity-runner_${version}_${arch}.deb"
grep -Fx 'registered-service=PASS' acceptance.txt
