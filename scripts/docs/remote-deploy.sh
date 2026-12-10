#!/bin/sh
set -eu
: "${DOCS_DEPLOY_HOST:?}" "${DOCS_DEPLOY_USER:?}" "${DOCS_DEPLOY_KEY:?}" "${DOCS_KNOWN_HOSTS:?}"
test -f .docs-deploy-image
grep -Eq '^[a-zA-Z0-9./:_-]+@sha256:[a-f0-9]{64}$' .docs-deploy-image
umask 077
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
printf '%s\n' "$DOCS_DEPLOY_KEY" > "$scratch/key"
printf '%s\n' "$DOCS_KNOWN_HOSTS" > "$scratch/known"
ssh -T -o BatchMode=yes -o IdentitiesOnly=yes -o StrictHostKeyChecking=yes \
    -o UserKnownHostsFile="$scratch/known" -i "$scratch/key" -l "$DOCS_DEPLOY_USER" -- "$DOCS_DEPLOY_HOST" \
    < .docs-deploy-image
