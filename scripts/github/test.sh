#!/usr/bin/env bash
set -euo pipefail
export GITHUB_EVENT_NAME=workflow_dispatch
v=$(awk '/^## /{print $2;exit}' CHANGELOG.md)
for bad in v v1.2 v01.2.3 "v$v-rc.01" "v$v-" "v$v+build" "v$v-alpha.1" "v$v-rc.1/other" "v$v"$'\n'; do
    if sh scripts/github/version.sh "$bad"; then exit 1; fi
done
sh scripts/github/version.sh "v$v" | grep -Fx RELEASE_CHANNEL=stable
sh scripts/github/version.sh "v$v-rc.1" | grep -Fx RELEASE_CHANNEL=testing
sh scripts/github/version.sh "v$v-beta.1" | grep -Fx RELEASE_CHANNEL=beta
for script in scripts/github/*.sh; do bash -n "$script"; done
command -v shellcheck >/dev/null
shellcheck -S warning scripts/github/*.sh
python3 scripts/github/workflow_graph.py
python3 scripts/github/vuln-policy.py security/vulnerability-exceptions.json dist/trivy.ignore
python3 - <<'PY'
import sys
sys.path.insert(0, "scripts/github")
import manifest
schema, protocol, abi = manifest.product_contract()
if schema != 34 or protocol != 2 or abi != [1, 2, 3]:
    raise SystemExit(f"unexpected product contract {schema} {protocol} {abi}")
PY
bash scripts/github/policy_test.sh
