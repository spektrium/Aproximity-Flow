#!/bin/sh
set -eu
version=${1:?Pass a released version, for example 0.3.1}
printf '%s\n' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$'
ref="refs/tags/v$version"
git rev-parse --verify "$ref^{commit}" >/dev/null
git diff --exit-code "$ref" -- cmd internal migrations schemas go.mod go.sum
