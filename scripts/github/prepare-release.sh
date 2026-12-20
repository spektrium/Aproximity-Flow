#!/bin/sh
# Check that a version is ready to tag. This script does not tag, publish, or edit main.
set -eu
version=${1:?usage: prepare-release.sh X.Y.Z}
printf '%s\n' "$version" | grep -Eq '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$' || {
    echo "version must be SemVer X.Y.Z" >&2
    exit 1
}
if git rev-parse --verify --quiet "refs/tags/v$version" >/dev/null; then
    echo "v$version already exists. Create a new version instead of moving the tag." >&2
    exit 1
fi
heading=$(awk '/^## /{print $2;exit}' CHANGELOG.md)
if [ "$heading" != "$version" ]; then
    echo "CHANGELOG starts with ${heading:-missing}, expected $version." >&2
    echo "Insert the heading with: sh scripts/github/prepare-changelog.sh $version" >&2
    exit 1
fi
if awk -v version="$version" '
    $0 == "## " version { in_section=1; next }
    in_section && /^## / { exit }
    in_section && /Describe the release before tagging/ { found=1 }
    END { exit found ? 0 : 1 }
' CHANGELOG.md; then
    echo "CHANGELOG still contains the placeholder release notes for $version." >&2
    exit 1
fi
if ! git merge-base --is-ancestor HEAD origin/main 2>/dev/null; then
    echo "HEAD is not on origin/main. Merge the release pull request before tagging." >&2
    exit 1
fi
echo "Release $version is ready to tag on $(git rev-parse HEAD)."
echo "Create the tag only after the owner decides to publish. Do not publish an empty GitHub Release by hand."
