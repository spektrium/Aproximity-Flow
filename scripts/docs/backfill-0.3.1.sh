#!/bin/sh
set -eu
root=$(git rev-parse --show-toplevel)
destination="$root/documentation/archives/0.3.1"
test ! -e "$destination"
snapshot=8cdeb403ff41c0320319b83b6fd2fac221c4173d
work=$(mktemp -d)
trap 'git -C "$root" worktree remove "$work/snapshot" 2>/dev/null || true; rm -rf "$work"' EXIT
git -C "$root" worktree add --detach "$work/snapshot" "$snapshot"
(
    cd "$work/snapshot"
    # Omit the historical internal audit from both navigation and search.
    sed -i "/audit\/documentation-portal-15.md/d" mkdocs.yml
    DOCS_RELEASE=0.3.1 DOCS_SOURCE_REF="$snapshot" DOCS_WORK_DIR="$work/docs" sh scripts/docs/check.sh
)
mv "$work/docs/public/0.3.1" "$destination"
