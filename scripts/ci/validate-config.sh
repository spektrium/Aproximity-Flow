#!/bin/sh
set -eu

case "${1:-all}" in
    source)
        tmp=$(mktemp -d)
        trap 'rm -rf "$tmp"' EXIT
        go build -o "$tmp/flow" ./cmd/flow
        find examples -type f \( -name '*.yaml' -o -name '*.yml' \) -exec sh -ec 'flow=$1; shift; for file do "$flow" lint "$file"; done' validate "$tmp/flow" {} +
        find acceptance -type f \( -name 'pipeline*.yaml' -o -name 'pipeline*.yml' \) -exec sh -ec 'flow=$1; shift; for file do "$flow" lint "$file"; done' validate "$tmp/flow" {} +
        for script in scripts/*.sh scripts/ci/*.sh tests/ci/*.sh packaging/debian/postinst packaging/debian/prerm packaging/debian/postrm; do
            sh -n "$script"
        done
        ;;
    compose)
        export AFLOW_SERVER_IMAGE=registry.example/aproximity/server AFLOW_SERVER_VERSION=0.2.0
        export AFLOW_RUNNER_IMAGE=registry.example/aproximity/runner:0.2.0
        export AFLOW_POSTGRES_TLS_DIR=./postgres-tls POSTGRES_PASSWORD=ci-placeholder
        export AFLOW_DATABASE_URL='postgres://flow:ci-placeholder@postgres:5432/flow?sslmode=require'
        for file in deploy/*/compose*.yaml; do
            case "$file" in
                */compose.distribution.yaml|*/compose.ca.yaml) continue ;;
            esac
            docker compose -f "$file" config --quiet
        done
        docker compose -f deploy/server/compose.yaml -f deploy/server/compose.distribution.yaml config --quiet
        docker compose -f deploy/server/compose.external-db.yaml -f deploy/server/compose.distribution.yaml config --quiet
        for file in compose.yaml compose.trusted.yaml compose.nosocket.yaml; do
            docker compose -f "deploy/runner/$file" -f deploy/runner/compose.ca.yaml config --quiet
        done
        ;;
    all)
        sh "$0" source
        sh "$0" compose
        ;;
    *) echo "usage: $0 [source|compose|all]" >&2; exit 2 ;;
esac
