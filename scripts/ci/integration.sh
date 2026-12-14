#!/bin/sh
set -eu

docker info >/dev/null
suffix=$(od -An -N8 -tx1 /dev/urandom | tr -d ' \n')
database=aflow-ci-db-"$suffix"
password=$(openssl rand -hex 24)
created=
client=$(mktemp -d)

cleanup() {
    if [ -n "$created" ]; then docker rm -fv "$created" >/dev/null 2>&1 || true; fi
    rm -rf "$client"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

test_host=${AFLOW_TEST_DOCKER_HOST:-}
if [ -z "$test_host" ]; then
    test_host=$(docker network inspect bridge -f '{{(index .IPAM.Config 0).Gateway}}')
fi
# Docker uses its client proxy config for launched job containers. Keep Git and
# HTTP fixtures reachable directly while allowing package downloads via proxy.
export DOCKER_CONFIG=$client
export NO_PROXY="${NO_PROXY:-${no_proxy:-}},localhost,127.0.0.1,$test_host"
export no_proxy=$NO_PROXY
jq -n '{
    proxies: {default: {
        httpProxy: (env.HTTP_PROXY // env.http_proxy // ""),
        httpsProxy: (env.HTTPS_PROXY // env.https_proxy // ""),
        noProxy: env.NO_PROXY
    }}
}' > "$DOCKER_CONFIG/config.json"

created=$(docker run -d --name "$database" --label "aflow.ci=$suffix" \
    -e POSTGRES_USER=flow -e POSTGRES_DB=flow -e POSTGRES_PASSWORD="$password" \
    -p 127.0.0.1::5432 postgres:18.7)
endpoint=$(docker port "$created" 5432/tcp)
attempt=0
until docker exec "$created" pg_isready -h 127.0.0.1 -U flow -d flow >/dev/null; do
    attempt=$((attempt + 1))
    [ "$attempt" -lt 60 ] || { docker logs "$created"; exit 1; }
    sleep 1
done
export AFLOW_TEST_DATABASE_URL="postgres://flow:$password@$endpoint/flow?sslmode=disable"
go test -count=1 -timeout 40m -tags=integration ./tests/integration

if [ "${AFLOW_CI_ACTION:-}" = integration ]; then
    export VERSION=0.0.0-integration
    images="aflow-ci-integration-$suffix"
    cleanup_images() {
        for component in server runner; do docker image rm "$images/$component:$VERSION" >/dev/null 2>&1 || true; done
        cleanup
    }
    trap cleanup_images EXIT
    make images IMAGE_NAMESPACE="$images"
    sh scripts/ci/smoke-test.sh compose "$images"
fi
