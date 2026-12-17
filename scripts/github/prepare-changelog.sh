#!/bin/sh
# Insert the next changelog heading. The owner chooses the version; this script does not tag or publish.
set -eu
version=${1:?usage: prepare-changelog.sh X.Y.Z}
printf '%s\n' "$version" | grep -Eq '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'
if git rev-parse --verify --quiet "refs/tags/v$version" >/dev/null; then
    echo "v$version already exists. Refusing to rewrite a tagged release." >&2
    exit 1
fi
current=$(awk '/^## /{print $2; exit}' CHANGELOG.md)
if [ "$current" = "$version" ]; then
    echo "CHANGELOG already starts with $version"
    exit 0
fi
tmp=$(mktemp)
awk -v version="$version" '
    BEGIN { inserted = 0 }
    /^# Changelog/ && !inserted {
        print
        print ""
        print "## " version
        print ""
        print "- Describe the release before tagging v" version "."
        print ""
        inserted = 1
        next
    }
    { print }
' CHANGELOG.md > "$tmp"
mv "$tmp" CHANGELOG.md
echo "Inserted changelog heading $version. Review the notes, commit them, then tag v$version."
