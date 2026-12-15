#!/bin/sh
# Build documentation/archives/X.Y.Z for every stable release listed in
# documentation/released-docs. Existing archives are left unchanged.
set -eu
root=$(git rev-parse --show-toplevel)
manifest="$root/documentation/released-docs"
test -f "$manifest"
mkdir -p "$root/documentation/archives"
while read -r version commit extra; do
    case "$version" in
        ''|\#*) continue ;;
    esac
    if [ -n "${extra:-}" ]; then
        echo "released-docs lines are: VERSION COMMIT" >&2
        exit 1
    fi
    printf '%s\n' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$'
    printf '%s\n' "$commit" | grep -Eq '^[0-9a-f]{40}$'
    destination="$root/documentation/archives/$version"
    if [ -d "$destination" ]; then
        continue
    fi
    work=$(mktemp -d)
    git -C "$root" worktree add --detach "$work/snapshot" "$commit"
    set +e
    (
        cd "$work/snapshot"
        if [ -f mkdocs.yml ] && grep -q 'audit/documentation-portal-15.md' mkdocs.yml; then
            sed -i '/audit\/documentation-portal-15.md/d' mkdocs.yml
        fi
        DOCS_RELEASE="$version" DOCS_SOURCE_REF="$commit" DOCS_WORK_DIR="$work/docs" sh scripts/docs/check.sh
    )
    status=$?
    set -e
    if [ "$status" -ne 0 ]; then
        git -C "$root" worktree remove --force "$work/snapshot" 2>/dev/null || true
        rm -rf "$work"
        exit "$status"
    fi
    mv "$work/docs/public/$version" "$destination"
    git -C "$root" worktree remove --force "$work/snapshot"
    rm -rf "$work"
done < "$manifest"
