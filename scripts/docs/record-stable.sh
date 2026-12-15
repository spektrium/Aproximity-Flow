#!/bin/sh
# Point the documentation portal at a stable release that already has a Git tag.
# This does not publish GitHub Pages by itself. The next main documentation
# build includes the archive and the stable pointer. RC and beta tags are rejected.
set -eu
version=${1:?Pass X.Y.Z}
commit=${2:?Pass the full commit SHA}
root=$(git rev-parse --show-toplevel)
printf '%s\n' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$'
printf '%s\n' "$commit" | grep -Eq '^[0-9a-f]{40}$'
tagged=$(git -C "$root" rev-parse --verify "refs/tags/v$version^{commit}")
test "$tagged" = "$commit"
manifest="$root/documentation/released-docs"
if grep -Eq "^${version} " "$manifest"; then
    existing=$(awk -v version="$version" '$1 == version { print $2; exit }' "$manifest")
    test "$existing" = "$commit"
else
    printf '%s %s\n' "$version" "$commit" >> "$manifest"
fi
printf '%s\n' "$version" > "$root/documentation/stable"
printf '%s\n' "Recorded stable documentation $version at $commit."
printf '%s\n' "Merge this change to main. Pages deploys only when that commit is still the main HEAD."
printf '%s\n' "An older Pages run whose commit is no longer main does not deploy."
