#!/bin/sh
set -eu
tag=${1:?expected vX.Y.Z[-rc.N|-beta.N]}
number='(0|[1-9][0-9]*)'
[ "${#tag}" -le 64 ]
[ "$(printf %s "$tag" | wc -l)" = 0 ]
printf '%s\n' "$tag" | grep -Eq "^v$number\.$number\.$number(-(rc|beta)\.$number)?$"
version=${tag#v}
test "$(awk '/^## /{print $2;exit}' CHANGELOG.md)" = "${version%%-*}"
case "$version" in
    *-beta.*) channel=beta ;;
    *-rc.*) channel=testing ;;
    *) channel=stable ;;
esac
if [ "${GITHUB_EVENT_NAME:-}" = push ]; then
    test "$GITHUB_REF" = "refs/tags/$tag"
    test "$(git rev-parse "$GITHUB_REF^{commit}")" = "$(git rev-parse HEAD)"
    if [ -n "${GITHUB_SHA:-}" ]; then
        test "$GITHUB_SHA" = "$(git rev-parse HEAD)"
    fi
    git merge-base --is-ancestor HEAD origin/main
fi
printf 'VERSION=%s\nRELEASE_CHANNEL=%s\n' "$version" "$channel"
