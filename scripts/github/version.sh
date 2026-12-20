#!/bin/sh
# Validate a release tag against CHANGELOG and the checked-out commit.
# Failures print the expected and actual values. This script does not tag or publish.
set -eu

fail() {
    reason=$1
    shift
    printf 'release validation failed: %s\n' "$reason" >&2
    for line in "$@"; do
        printf '%s\n' "$line" >&2
    done
    printf '%s\n' "Prepare the release locally with: sh scripts/github/prepare-release.sh X.Y.Z" >&2
    printf '%s\n' "Then open a pull request, merge to main, and create a new tag on that commit." >&2
    if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
        {
            printf '## Release validation failed\n\n'
            printf '%s\n\n' "$reason"
            for line in "$@"; do
                printf -- '- %s\n' "$line"
            done
        } >> "$GITHUB_STEP_SUMMARY"
    fi
    exit 1
}

tag=${1:-}
if [ -z "$tag" ]; then
    fail "missing tag" "usage: version.sh vX.Y.Z[-rc.N|-beta.N]"
fi
number='(0|[1-9][0-9]*)'
if [ "${#tag}" -gt 64 ]; then
    fail "tag is longer than 64 characters" "tag=$tag"
fi
if [ "$(printf %s "$tag" | wc -l)" != 0 ]; then
    fail "tag contains a newline" "tag=$tag"
fi
if ! printf '%s\n' "$tag" | grep -Eq "^v$number\.$number\.$number(-(rc|beta)\.$number)?$"; then
    fail "tag is not a supported SemVer release" "tag=$tag" "expected=vX.Y.Z, vX.Y.Z-rc.N, or vX.Y.Z-beta.N"
fi
version=${tag#v}
changelog=$(awk '/^## /{print $2;exit}' CHANGELOG.md)
expected=${version%%-*}
if [ "$changelog" != "$expected" ]; then
    fail "CHANGELOG heading does not match the tag" \
        "expected=$expected" \
        "actual=${changelog:-missing}" \
        "tag=$tag" \
        "commit=$(git rev-parse HEAD 2>/dev/null || printf unknown)"
fi
case "$version" in
    *-beta.*) channel=beta ;;
    *-rc.*) channel=testing ;;
    *) channel=stable ;;
esac
commit=$(git rev-parse HEAD)
if [ "${GITHUB_EVENT_NAME:-}" = push ]; then
    if [ "${GITHUB_REF:-}" != "refs/tags/$tag" ]; then
        fail "push ref is not the release tag" "expected=refs/tags/$tag" "actual=${GITHUB_REF:-unset}"
    fi
    tag_commit=$(git rev-parse "$GITHUB_REF^{commit}")
    if [ "$tag_commit" != "$commit" ]; then
        fail "checked-out commit is not the tag commit" "tag_commit=$tag_commit" "head=$commit"
    fi
    if [ -n "${GITHUB_SHA:-}" ] && [ "$GITHUB_SHA" != "$commit" ]; then
        fail "GITHUB_SHA does not match HEAD" "expected=$GITHUB_SHA" "actual=$commit"
    fi
    if ! git merge-base --is-ancestor HEAD origin/main; then
        fail "tag commit is not on origin/main" "commit=$commit"
    fi
fi
if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
    {
        printf '## Release validation\n\n'
        printf -- '- tag: %s\n' "$tag"
        printf -- '- version: %s\n' "$version"
        printf -- '- changelog: %s\n' "$changelog"
        printf -- '- channel: %s\n' "$channel"
        printf -- '- commit: %s\n' "$commit"
    } >> "$GITHUB_STEP_SUMMARY"
fi
printf 'VERSION=%s\nRELEASE_CHANNEL=%s\n' "$version" "$channel"
