#!/bin/sh
# Start a registered runner. Never create a new identity when runner.json already exists.
set -eu

config=${AFLOW_RUNNER_CONFIG:-/etc/aflow/runner.json}
data=${AFLOW_RUNNER_DATA_DIR:-/var/lib/aflow/state}
# Named volumes can be created with a wider mode than the packaged directories.
if [ -d /etc/aflow ]; then
    chmod 0700 /etc/aflow || true
fi
if [ -d /var/lib/aflow ]; then
    chmod 0700 /var/lib/aflow || true
fi
if [ -d "$data" ]; then
    chmod 0700 "$data" || true
fi
token_file=${AFLOW_RUNNER_TOKEN_FILE:-}

if [ "$#" -gt 0 ]; then
    exec aproximity-runner "$@"
fi

if [ ! -f "$config" ]; then
    if [ -n "$token_file" ] && [ -f "$token_file" ]; then
        if [ -z "${AFLOW_RUNNER_SERVER:-}" ]; then
            echo "AFLOW_RUNNER_SERVER is required for first-start registration" >&2
            exit 2
        fi
        set -- enroll --server "$AFLOW_RUNNER_SERVER" --token-file "$token_file" --config "$config" --data-dir "$data"
        if [ -n "${AFLOW_RUNNER_CA_FILE:-}" ]; then
            set -- "$@" --ca-file "$AFLOW_RUNNER_CA_FILE"
        fi
        if [ "${AFLOW_RUNNER_ALLOW_HTTP:-}" = "true" ] || [ "${AFLOW_RUNNER_ALLOW_HTTP:-}" = "1" ]; then
            set -- "$@" --allow-insecure-http
        fi
        aproximity-runner "$@"
    else
        echo "runner is not registered; mount a persistent config volume or supply AFLOW_RUNNER_TOKEN_FILE" >&2
        exit 2
    fi
fi

exec aproximity-runner run --config "$config" --data-dir "$data"
