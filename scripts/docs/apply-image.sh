#!/bin/sh
# Install as a forced command for a dedicated docs operator.
set -eu
project=${1:?Use a fixed Compose project directory}
repository=${2:?Use a fixed allowed registry repository}
cd "$project"
test -z "${SSH_ORIGINAL_COMMAND:-}"
IFS= read -r candidate
if IFS= read -r extra; then
    echo "Expected exactly one image reference" >&2
    exit 1
fi
case "$candidate" in
    "$repository"@sha256:*) digest=${candidate#"$repository"@sha256:} ;;
    *) echo "Unexpected docs registry repository" >&2; exit 1 ;;
esac
printf '%s\n' "$digest" | grep -Eq '^[a-f0-9]{64}$'
exec 9>.deploy-lock
flock -x 9
if [ -f .active-image ]; then
    IFS= read -r previous < .active-image
else
    previous=
fi
run_compose() {
    image=$1
    shift
    DOCS_IMAGE="$image" docker compose --env-file .env -f compose.yaml "$@"
}
run_compose "$candidate" pull docs
if run_compose "$candidate" up -d --wait --wait-timeout 60 docs; then
    pending=$(mktemp .active-image.XXXXXX)
    printf '%s\n' "$candidate" > "$pending"
    mv "$pending" .active-image
else
    if [ -n "$previous" ]; then
        run_compose "$previous" up -d --wait --wait-timeout 60 docs
    fi
    echo "Docs update failed" >&2
    exit 1
fi
