#!/bin/sh
set -eu

mode=${1:?Use release, images, compose, installed or ui}
case "$mode" in release|images|compose|installed|ui) ;; *) exit 2 ;; esac
images=${2:?Local image prefix is required}
version=${VERSION:?VERSION is required}
project=aflow-ci-smoke-$(od -An -N8 -tx1 /dev/urandom | tr -d ' \n')
work=$(mktemp -d)
tls_id=
package_id=
compose_started=false
runner_started=false

server_file=deploy/server/compose.yaml
runner_file=deploy/runner/compose.yaml
if [ "$mode" = installed ]; then
    server_file=compose.yml
    runner_file=compose.runner.yml
fi
compose() { docker compose -p "$project" -f "$server_file" -f "$work/server.yaml" "$@"; }
runner() { docker compose -p "$project-runner" -f "$runner_file" -f "$work/runner.yaml" "$@"; }
cleanup() {
    status=$?
    if [ "$runner_started" = true ]; then
        if [ "$status" -ne 0 ]; then runner logs --tail=80 || true; fi
        runner down -v --remove-orphans >/dev/null 2>&1 || true
    fi
    if [ "$compose_started" = true ]; then
        if [ "$status" -ne 0 ]; then compose logs --tail=80 || true; fi
        compose down -v --remove-orphans >/dev/null 2>&1 || true
    fi
    if [ -n "$tls_id" ]; then docker rm -fv "$tls_id" >/dev/null 2>&1 || true; fi
    if [ -n "$package_id" ]; then docker rm -fv "$package_id" >/dev/null 2>&1 || true; fi
    docker volume rm "$project-tls" >/dev/null 2>&1 || true
    rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
umask 077

[ "$(docker run --rm "$images/server:$version" --version)" = "$version" ]
if [ "$mode" != ui ]; then [ "$(docker run --rm "$images/runner:$version" version)" = "$version" ]; fi

if [ "$mode" = release ]; then
    . ./scripts/deb-version.sh
    package_version=$(deb_version "$version")
    if [ "$package_version" != "$version" ]; then
        dpkg --compare-versions "$package_version" lt "${version%%-*}"
    fi
    for arch in amd64 arm64; do
        package="dist/release/deb/aproximity-runner_${version}_$arch.deb"
        [ "$(dpkg-deb -f "$package" Package)" = aproximity-runner ]
        [ "$(dpkg-deb -f "$package" Version)" = "$package_version" ]
        [ "$(dpkg-deb -f "$package" Architecture)" = "$arch" ]
        [ "$(dpkg-deb -f "$package" Depends)" = 'adduser, ca-certificates' ]
        dpkg-deb -R "$package" "$work/deb-$arch"
        test -f "$work/deb-$arch/lib/systemd/system/aproximity-runner.service"
        test -f "$work/deb-$arch/etc/aproximity-runner/runner.json.example"
        for script in postinst prerm postrm; do test -x "$work/deb-$arch/DEBIAN/$script"; done
        test -x "$work/deb-$arch/usr/bin/aproximity-runner"
        cmp "$work/deb-$arch/usr/bin/aproximity-runner" "dist/release/binaries/linux-$arch/aproximity-runner"
    done
    dist/release/binaries/linux-amd64/aproximity-runner version --json |
        jq -e --arg version "$version" --arg revision "$REVISION" '.version == $version and .revision == $revision' >/dev/null
    # Upgrade a lower-version fixture and verify postinst preserves the enrolled identity.
    mv "$work/deb-amd64" "$work/previous"
    sed -i "s/^Version:.*/Version: $package_version~ci/" "$work/previous/DEBIAN/control"
    dpkg-deb --root-owner-group --build "$work/previous" "$work/previous.deb" >/dev/null
    set --
    for var in http_proxy https_proxy no_proxy; do
        eval "value=\${$var:-}"
        if [ -n "$value" ]; then set -- "$@" -e "$var"; fi
    done
    package_id=$(docker create --label "aflow.ci=$project" "$@" debian:bookworm-slim sh -ec '
        apt-get update -qq -o APT::Update::Error-Mode=any
        apt-get install -y --no-install-recommends /tmp/release.deb
        test "$(aproximity-runner version)" = "$1"
        apt-get install -y --allow-downgrades /tmp/previous.deb
        printf "identity-fixture\n" > /etc/aflow/runner.json
        chown aflow:aflow /etc/aflow/runner.json
        chmod 0600 /etc/aflow/runner.json
        apt-get install -y --no-install-recommends /tmp/release.deb
        test "$(aproximity-runner version)" = "$1"
        test "$(cat /etc/aflow/runner.json)" = identity-fixture
        test "$(stat -c "%a:%U" /etc/aflow)" = 700:aflow
        test "$(stat -c "%a:%U" /etc/aflow/runner.json)" = 600:aflow
        test "$(stat -c "%a" /usr/bin/aproximity-runner)" = 755
        test -f /lib/systemd/system/aproximity-runner.service
        apt-get remove -y aproximity-runner
        test "$(cat /etc/aflow/runner.json)" = identity-fixture
        apt-get purge -y aproximity-runner
        test ! -f /etc/aflow/runner.json
    ' smoke "$version")
    docker cp "dist/release/deb/aproximity-runner_${version}_amd64.deb" "$package_id:/tmp/release.deb"
    docker cp "$work/previous.deb" "$package_id:/tmp/previous.deb"
    docker start -a "$package_id"
    docker rm -v "$package_id" >/dev/null
    package_id=
fi

export AFLOW_SERVER_IMAGE="$images/server" AFLOW_SERVER_VERSION="$version"
export AFLOW_RUNNER_IMAGE="$images/runner:$version"
export AFLOW_PUBLISH_ADDR=127.0.0.1: AFLOW_POSTGRES_TLS_DIR=./postgres-tls
export AFLOW_RUNNER_ALLOW_HTTP=true
export POSTGRES_PASSWORD=$(openssl rand -hex 24)
export AFLOW_BOOTSTRAP_TOKEN=$(openssl rand -hex 24)
export AFLOW_DATABASE_URL="postgres://flow:$POSTGRES_PASSWORD@postgres:5432/flow?sslmode=require"

openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=postgres \
    -keyout "$work/server.key" -out "$work/server.crt" 2>/dev/null
docker image inspect postgres:18.7 >/dev/null 2>&1 || docker pull postgres:18.7
docker volume create --label "aflow.ci=$project" "$project-tls" >/dev/null
tls_id=$(docker create --mount "type=volume,src=$project-tls,dst=/tls" postgres:18.7 \
    sh -ec 'install -o postgres -g postgres -m 0600 /tmp/server.key /tls/server.key; install -m 0644 /tmp/server.crt /tls/server.crt')
docker cp "$work/server.key" "$tls_id:/tmp/server.key"
docker cp "$work/server.crt" "$tls_id:/tmp/server.crt"
docker start -a "$tls_id"
docker rm -v "$tls_id" >/dev/null
tls_id=

cat > "$work/server.yaml" <<YAML
services:
  postgres:
    volumes:
      - type: volume
        source: smoke-tls
        target: /etc/postgresql/tls
        read_only: true
volumes:
  smoke-tls:
    external: true
    name: $project-tls
YAML

if [ "$mode" = ui ]; then
    export AFLOW_SERVER_REFERENCE=ghcr.io/spektrium/aproximity-flow/server@sha256:7f77c19238bfabaab6bf99afb0b96b4d712f15f57121a1370c38e2c5c55890db
    docker image inspect "$AFLOW_SERVER_REFERENCE" >/dev/null 2>&1 || docker pull "$AFLOW_SERVER_REFERENCE"
    test "$(docker inspect -f '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$AFLOW_SERVER_REFERENCE")" = 509d92c5ac40309e9b902e2cd9f5307204471d31
fi
compose_started=true
compose up --no-build --pull never --wait --wait-timeout 120
base="http://$(compose port server 8080)"
request() { curl --noproxy '*' --silent --show-error --fail --max-time 20 "$@"; }
request "$base/readyz" >/dev/null
# Compare every file served by the runtime user with its bytes inside this image.
# This includes chunks that aren't requested until a lazy route is opened.
check_web() {
    request "$base/" -o "$work/index.html"
    grep -q 'href="/favicon.svg"' "$work/index.html"
    grep -q 'src="/theme-init.js"' "$work/index.html"
    for route in login pipelines projects/00000000-0000-0000-0000-000000000001; do
        request "$base/$route" -o "$work/deep"
        cmp "$work/index.html" "$work/deep"
    done
    compose exec -T server sh -ec 'test "$(id -u)" = 65532; cd /app/web; sha256sum *.* assets/*' > "$work/files"
    grep -q '  favicon.svg$' "$work/files"
    grep -q '  theme-init.js$' "$work/files"
    grep -q '  assets/.*\.css$' "$work/files"
    grep -q '  assets/.*\.js$' "$work/files"
    while read -r hash path; do
        request "$base/$path" -o "$work/body" -D "$work/head"
        test "$(sha256sum "$work/body" | cut -d' ' -f1)" = "$hash"
        case "$path" in
            *.svg) grep -qi '^content-type: image/svg+xml' "$work/head"; grep -q '^<svg' "$work/body" ;;
            *.js) grep -Eqi '^content-type: (text|application)/javascript' "$work/head" ;;
            *.css) grep -qi '^content-type: text/css' "$work/head" ;;
            index.html) grep -qi '^cache-control: no-cache' "$work/head" ;;
        esac
    done < "$work/files"
    request -I "$base/favicon.svg" > "$work/head"
    grep -qi '^content-type: image/svg+xml' "$work/head"
    grep -qi '^x-content-type-options: nosniff' "$work/head"
    for ext in js css svg; do
        test "$(curl -sS --max-time 10 -o "$work/missing" -w '%{http_code}' "$base/assets/missing.$ext")" = 404
        jq -e '.code=="not_found"' "$work/missing" >/dev/null
    done
    grep -Eo '/assets/[^"]+\.(js|css)' "$work/index.html" > "$work/refs"
    while read -r path; do request "$base$path" >/dev/null; done < "$work/refs"
}
check_web
if [ "$mode" = compose ]; then
    printf '%s\n' 'Production Compose, PostgreSQL TLS, readiness and frontend: PASS'
    exit 0
fi

csrf=$(request -c "$work/cookies" "$base/api/v1/auth/csrf" | jq -er .token)
printf 'X-CSRF-Token: %s\n' "$csrf" > "$work/headers"
api() {
    path=$1
    shift
    request -b "$work/cookies" -c "$work/cookies" -H "@$work/headers" \
        -H 'Content-Type: application/json' "$@" "$base/api/v1/$path"
}
SMOKE_PASSWORD=$(openssl rand -hex 24) jq -nc '{token:env.AFLOW_BOOTSTRAP_TOKEN,username:"smoke",email:"smoke@example.test",display_name:"Release Smoke",password:env.SMOKE_PASSWORD}' > "$work/bootstrap"
api auth/bootstrap --data-binary "@$work/bootstrap" >/dev/null
if [ "$mode" = installed ]; then
    api auth/logout --data '{}' >/dev/null
    jq '{username,password}' "$work/bootstrap" > "$work/login"
    api auth/login --data-binary "@$work/login" >/dev/null
    api auth/me | jq -e '.user.username=="smoke"' >/dev/null
fi
if [ "$mode" = ui ]; then
    # Only this randomly named disposable stack is allowed to receive SQL fixtures.
    for region in North South; do
        org=$(api organizations -d "{\"name\":\"$region\"}" | jq -er .id)
        for name in atlas shipping-"$region"; do
            id=$(api "organizations/$org/projects" -d "{\"name\":\"$name\"}" | jq -er .id)
            jq -n --arg source 'version: 1
stages: [build]
jobs:
  compile:
    stage: build
    image: alpine:3.22
    steps: [{run: echo build}]' '{source:$source}' > "$work/source"
            api "projects/$id/pipeline" --data-binary "@$work/source" >/dev/null
            for n in 1 2 3 4; do api "projects/$id/pipelines" -d '{}' >/dev/null; done
        done
    done
    compose exec -T postgres psql -X -U flow -v ON_ERROR_STOP=1 <<'SQL'
begin;
with seq as (select id,row_number() over(order by created_at,id) n from pipeline_runs)
update pipeline_runs r set status=case when n=16 then 'succeeded' else 'failed' end,
 created_at='2020-10-10T10:00:00Z'::timestamptz+n*interval '5 minutes',
 finished_at='2020-10-10T10:01:02Z'::timestamptz+n*interval '5 minutes' from seq where seq.id=r.id;
update job_runs j set status=r.status,finished_at=r.finished_at,queued_at=r.created_at from pipeline_runs r where j.pipeline_id=r.id;
commit;
SQL
    export AFLOW_UI_PROJECT="$project" AFLOW_UI_FILES="$PWD/$server_file:$work/server.yaml"
    export AFLOW_UI_CANDIDATE="$images/server:$version" AFLOW_UI_WORK="$work"
    export AFLOW_PUBLISH_ADDR="${base#http://}" AFLOW_E2E_BASE_URL="$base"
    (cd web && npx --no-install playwright test --project=dashboard-oci --workers=1)
    export AFLOW_SERVER_REFERENCE="$AFLOW_UI_CANDIDATE"
    check_web
    exit 0
fi
organization=$(api organizations --data '{"name":"Release Smoke"}' | jq -er .id)
pipeline_project=$(api "organizations/$organization/projects" --data '{"name":"Release Smoke"}' | jq -er .id)
enroll=$(api "organizations/$organization/runners" --data '{"name":"release-smoke","server_url":"http://server:8080"}')
runner_id=$(printf '%s' "$enroll" | jq -er .runner.id)

# Only the disposable smoke network uses HTTP. Deployment uses HTTPS and a trusted CA.
cat > "$work/runner.yaml" <<YAML
services:
  runner:
    networks: [smoke]
    environment:
      NO_PROXY: server,localhost,127.0.0.1
      no_proxy: server,localhost,127.0.0.1
networks:
  smoke:
    external: true
    name: ${project}_internal
YAML
runner_started=true
printf '%s' "$enroll" | jq -er .enrollment_token |
    runner run --no-deps --rm -T runner register --server http://server:8080 --allow-insecure-http \
        --token-stdin --config /etc/aflow/runner.json --data-dir /var/lib/aflow/state
runner up -d --no-build --pull never
until_state() {
    timeout=$1 path=$2 accepted=$3
    count=0
    while [ "$count" -lt "$timeout" ]; do
        status=$(api "$path" | jq -er .status)
        if [ "$status" = "$accepted" ]; then return 0; fi
        case "$status" in failed|canceled|unknown) break ;; esac
        count=$((count + 1))
        sleep 1
    done
    printf 'Expected %s at %s, got %s\n' "$accepted" "$path" "$status" >&2
    return 1
}
until_state 60 "runners/$runner_id" online

cat > "$work/pipeline.yaml" <<'YAML'
version: 2
on:
  manual: true
jobs:
  smoke:
    image: alpine:3.22
    timeout: 60
    steps:
      - run: printf 'release-smoke-ok\n' > smoke.txt
    artifacts:
      paths: [smoke.txt]
YAML
api "projects/$pipeline_project/pipeline" --data "$(jq -nc --rawfile source "$work/pipeline.yaml" '{source:$source}')" >/dev/null
run=$(api "projects/$pipeline_project/pipelines" --data '{}' | jq -er .id)
until_state 90 "pipelines/$run" succeeded
artifact=$(api "projects/$pipeline_project/artifacts" | jq -er '.items[] | select(.path == "smoke.txt") | .id')
[ "$(api "artifacts/$artifact")" = release-smoke-ok ]
printf '%s\n' 'Production Compose, images, enrollment, pipeline and artifact smoke: PASS'

if [ "$mode" = installed ]; then
    # Only the native acceptance VM runs an installed systemd service.
    compose restart server
    compose up --wait --wait-timeout 120 --no-build --pull never
    base="http://$(compose port server 8080)"
    request "$base/readyz" >/dev/null
    until_state 90 "runners/$runner_id" online
    run=$(api "projects/$pipeline_project/pipelines" --data '{}' | jq -er .id)
    until_state 90 "pipelines/$run" succeeded
    runner stop
    jq -nc --arg server "$base" '{name:"deb-smoke",server_url:$server}' > "$work/deb"
    api "organizations/$organization/runners" --data-binary "@$work/deb" > "$work/enrollment"
    deb_id=$(jq -er .runner.id "$work/enrollment")
    jq -er .enrollment_token "$work/enrollment" |
        runuser -u aflow -- /usr/bin/aproximity-runner register --server "$base" --allow-insecure-http \
            --token-stdin --config /etc/aflow/runner.json --data-dir /var/lib/aflow
    test "$(stat -c '%a:%U' /etc/aflow/runner.json)" = 600:aflow
    systemctl start aproximity-runner
    until_state 90 "runners/$deb_id" online
    systemctl restart aproximity-runner
    systemctl is-active --quiet aproximity-runner
    run=$(api "projects/$pipeline_project/pipelines" --data '{}' | jq -er .id)
    until_state 90 "pipelines/$run" succeeded
    systemctl stop aproximity-runner
    test "$(systemctl show -p ActiveState --value aproximity-runner)" = inactive
    echo 'Server restart, Docker reconnect and registered DEB service execution: PASS'
fi
