#!/usr/bin/env bash
set -euo pipefail
export GITHUB_EVENT_NAME=workflow_dispatch
v=$(awk '/^## /{print $2;exit}' CHANGELOG.md)
for bad in v v1.2 v01.2.3 "v$v-rc.01" "v$v-" "v$v+build" "v$v-rc.1/other" "v$v"$'\n'; do
    if sh scripts/github/version.sh "$bad"; then exit 1; fi
done
sh scripts/github/version.sh "v$v" | grep -Fx RELEASE_CHANNEL=stable
sh scripts/github/version.sh "v$v-rc.1" | grep -Fx RELEASE_CHANNEL=testing
sh scripts/github/version.sh "v$v-beta.1" | grep -Fx RELEASE_CHANNEL=beta
for script in scripts/github/*.sh; do bash -n "$script"; done
bash scripts/github/policy_test.sh
