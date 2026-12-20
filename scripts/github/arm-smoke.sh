#!/usr/bin/env bash
# QEMU can execute the arm64 binaries. It is not systemd acceptance and it is not a native arm64 host.
set -euo pipefail
set -a
# shellcheck disable=SC1091
source dist/ci/release.env
set +a
inspect_config() {
    skopeo --override-os linux --override-arch "$2" inspect --config "oci-archive:dist/ci/$1.oci.tar"
}
for part in server runner docs; do
    skopeo --override-os linux --override-arch arm64 copy "oci-archive:dist/ci/$part.oci.tar" \
        "docker-archive:$RUNNER_TEMP/${part}-arm.tar:smoke/$part:arm64"
    docker load -i "$RUNNER_TEMP/${part}-arm.tar"
    inspect_config "$part" arm64 | jq -e --arg version "$VERSION" --arg revision "$REVISION" --arg license "$LICENSE" \
        '.os=="linux" and .architecture=="arm64" and
         .config.Labels["org.opencontainers.image.version"]==$version and
         .config.Labels["org.opencontainers.image.revision"]==$revision and
         .config.Labels["org.opencontainers.image.licenses"]==$license' >/dev/null
    inspect_config "$part" amd64 | jq -e '.os=="linux" and .architecture=="amd64"' >/dev/null
done
inspect_config server amd64 | jq -e '.config.User=="flow" or .config.User=="flow:flow" or .config.User=="65532:65532"' >/dev/null
inspect_config docs amd64 | jq -e '.config.User=="101:101"' >/dev/null
test "$(docker run --platform linux/arm64 --rm smoke/server:arm64 --version)" = "$VERSION"
test "$(docker run --platform linux/arm64 --rm smoke/runner:arm64 version)" = "$VERSION"
docker run --platform linux/arm64 --rm --user 65532:65532 --entrypoint /bin/sh smoke/server:arm64 -ec 'test -r /etc/ssl/certs/ca-certificates.crt && test -s /usr/share/zoneinfo/Europe/Berlin'
docker run --platform linux/arm64 --rm --user 65532:65532 --entrypoint /bin/sh smoke/server:arm64 -ec 'test -s /app/web/index.html && test -w /app/data/artifacts'
docker run --platform linux/arm64 --rm --entrypoint /bin/sh smoke/runner:arm64 -c 'test -s /etc/ssl/certs/ca-certificates.crt'
container=$(docker run -d --platform linux/arm64 --read-only \
    --tmpfs /tmp:rw,noexec,nosuid,nodev,size=16m,mode=1777 smoke/docs:arm64)
trap 'docker rm -f "$container" >/dev/null' EXIT
ready=0
for _ in 1 2 3 4 5 6 7 8 9 10; do
    if docker exec "$container" wget -Y off -q -O /dev/null http://127.0.0.1:8080/healthz; then
        ready=1
        break
    fi
    sleep 1
done
if [[ $ready -ne 1 ]]; then
    docker logs "$container" >&2 || true
    exit 1
fi
echo "arm64 image smoke checked version, labels, CA certificates, server frontend and docs health"
