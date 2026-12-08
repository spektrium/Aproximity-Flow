#!/bin/sh
# Exercise the release publisher on loopback. Never uses production credentials.
set -eu

project=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
build=${1:-$project/dist}
build=$(CDPATH= cd -- "$build" && pwd)
. "$build/ci/release.env"
: "${VERSION:?Missing VERSION from build metadata}"
test -f "$build/ci/server.oci.tar"
test -f "$build/ci/runner.oci.tar"

umask 077
work=$(mktemp -d)
work=$(CDPATH= cd -- "$work" && pwd)
http_pid=
registry_id=
docker_cli=$(command -v docker)

cleanup() {
    status=$?
    if [ "$status" -ne 0 ]; then
        for log in "$work"/*.log; do
            if [ -f "$log" ]; then tail -30 "$log" >&2; fi
        done
    fi
    if [ -n "$http_pid" ]; then kill "$http_pid" 2>/dev/null || true; fi
    if [ -n "$registry_id" ]; then "$docker_cli" rm -fv "$registry_id" >/dev/null 2>&1 || true; fi
    rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
mkdir -p "$work/project" "$work/bin"
cp -R "$project/scripts" "$project/deploy" "$project/docs" "$work/project/"
cp -R "$build" "$work/project/dist"

openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=127.0.0.1 \
    -addext subjectAltName=IP:127.0.0.1 -keyout "$work/tls.key" -out "$work/tls.crt" >/dev/null 2>&1
python3 "$project/tests/ci/artifactory_fixture.py" "$work" "$VERSION" > "$work/http.log" 2>&1 &
http_pid=$!
# Only the local TLS certificate is used by this registry. No host files are mounted.
registry_id=$("$docker_cli" create --label aflow.ci=publish-acceptance -p 127.0.0.1::5000 \
    -e REGISTRY_HTTP_TLS_CERTIFICATE=/tls.crt -e REGISTRY_HTTP_TLS_KEY=/tls.key \
    -e REGISTRY_HTTP_RELATIVEURLS=true registry:2)
"$docker_cli" cp "$work/tls.crt" "$registry_id:/tls.crt"
"$docker_cli" cp "$work/tls.key" "$registry_id:/tls.key"
"$docker_cli" start "$registry_id" >/dev/null
registry=$("$docker_cli" port "$registry_id" 5000/tcp)
for attempt in 1 2 3 4 5; do
    if [ -s "$work/port" ]; then break; fi
    sleep 1
done
artifactory=https://127.0.0.1:$(cat "$work/port")/artifactory

# Route only the login handshake through Skopeo so the dedicated local CA
# need not be installed in Docker's persistent host trust store.
cat > "$work/bin/docker" <<'SH'
#!/bin/sh
set -eu
if [ "$1" = login ]; then
    exec skopeo login --authfile "$DOCKER_CONFIG/config.json" --username "$4" --password-stdin "$2"
fi
exec "$AFLOW_FIXTURE_DOCKER" "$@"
SH
chmod +x "$work/bin/docker"
export AFLOW_FIXTURE_DOCKER=$docker_cli PATH="$work/bin:$PATH"
export SSL_CERT_FILE="$work/tls.crt" CURL_CA_BUNDLE="$work/tls.crt" NO_PROXY=127.0.0.1 no_proxy=127.0.0.1
for attempt in 1 2 3 4 5; do
    if curl --silent --fail --max-time 2 "https://$registry/v2/" >/dev/null; then break; fi
    sleep 1
done

cd "$work/project"
cat >> dist/ci/release.env <<ENV
REGISTRY=$registry
IMAGE_NAMESPACE=aproximity
ARTIFACTORY_URL=$artifactory
GENERIC_REPOSITORY=flow-generic
RELEASE_BASE_URL=$artifactory/flow-generic
DEBIAN_REPOSITORY=flow-debian-local
DEBIAN_DISTRIBUTION=noble
DEBIAN_COMPONENT=main
RELEASE_CHANNEL=testing
ENV
dist/ci/release-tool keygen --out "$work/keys" >/dev/null
export REGISTRY_USERNAME=fixture-user REGISTRY_TOKEN=fixture-token ARTIFACTORY_TOKEN=fixture-token
export RELEASE_PRIVATE_KEY=$(base64 -w0 "$work/keys/release-private.pem")
export RELEASE_PUBLIC_KEY=$(base64 -w0 "$work/keys/release-public.pem")
pointer="$work/objects/flow-generic/testing/manifest.json"
published="$work/objects/flow-generic/releases/$VERSION"

touch "$work/fail-debian"
if sh scripts/ci/publish.sh > "$work/partial.log" 2>&1; then
    echo 'Expected simulated Debian upload failure' >&2
    exit 1
fi
grep -Eq 'Upload failed \(HTTP 403\).*/flow-debian-local/' "$work/partial.log"
test ! -e "$pointer"

rm "$work/fail-debian"
sh scripts/ci/publish.sh > "$work/success.log" 2>&1
test "$(tail -1 "$work/puts")" = flow-generic/testing/manifest.json
sh scripts/ci/publish.sh > "$work/retry.log" 2>&1
test "$(grep -c '^flow-generic/testing/manifest.json$' "$work/puts")" = 2
test "$(grep -c '^flow-generic/releases/.*/manifest.json$' "$work/puts")" = 1

cp "$pointer" "$work/previous-pointer.json"
printf 'fixture checksum conflict\n' >> "$published/deb/aproximity-runner_${VERSION}_amd64.deb"
if sh scripts/ci/publish.sh > "$work/conflict.log" 2>&1; then
    echo 'Expected immutable artifact conflict' >&2
    exit 1
fi
grep -q 'Immutable artifact differs' "$work/conflict.log"
cmp "$pointer" "$work/previous-pointer.json"
echo 'Local TLS fixture: failure isolation, OCI digests, APT metadata, immutable retries and channel pointer passed'
