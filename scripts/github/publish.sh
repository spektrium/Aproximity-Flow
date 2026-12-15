#!/usr/bin/env bash
# Resume with the original workflow artifact. Refuse to replace any differing bytes.
# GHCR and GitHub Releases are not one transaction. A failure after the first
# write can leave a draft release, some assets, or one image. Retry this job
# with the original artifact; do not rebuild a different commit under the same tag.
set -euo pipefail
tag=v$VERSION
repo=${GITHUB_REPOSITORY:-}
prefix=ghcr.io/spektrium/aproximity-flow
tmp=$(mktemp -d)
wrote=0
cleanup() { rm -rf "$tmp"; }
on_err() {
    local message
    if [[ $wrote == 1 ]]; then
        message="Partial publication possible. Inspect the draft, assets and both GHCR indexes. Retry the publish job with the original artifact."
    else
        message="Publication stopped before a release or image write."
    fi
    if [[ ${AFLOW_PUBLISH_ANNOTATE:-} == 1 ]]; then
        echo "::error::$message"
    else
        echo "$message" >&2
    fi
}
trap cleanup EXIT
trap on_err ERR
if [[ $repo != spektrium/Aproximity-Flow ]]; then
    echo "Refusing to publish outside spektrium/Aproximity-Flow" >&2
    exit 1
fi
if [[ ${GITHUB_EVENT_NAME:-} != push || ${GITHUB_REF_TYPE:-} != tag ]]; then
    echo "Refusing to publish from event ${GITHUB_EVENT_NAME:-unset} ref type ${GITHUB_REF_TYPE:-unset}" >&2
    exit 1
fi
sh scripts/github/version.sh "$tag"
(cd dist/public && sha256sum --strict -c SHA256SUMS)
jq -e --arg sha "$GITHUB_SHA" --arg v "$VERSION" --arg c "$RELEASE_CHANNEL" \
    '.commit==$sha and .version==$v and .channel==$c and .server==$v and .runner==$v' dist/public/release-manifest.json
assert_tag() {
    test "$(gh api "repos/$repo/commits/$tag" --jq .sha)" = "$GITHUB_SHA"
}
assert_tag
echo "$GH_TOKEN" | skopeo login --authfile "$tmp/auth" --username "$GITHUB_ACTOR" --password-stdin ghcr.io
export REGISTRY_AUTH_FILE="$tmp/auth"

read_digest() {
    if skopeo inspect --raw "docker://$1" > "$tmp/raw" 2>"$tmp/error"; then
        printf 'sha256:%s\n' "$(sha256sum "$tmp/raw" | cut -d' ' -f1)"
    elif grep -Ei 'manifest unknown|name unknown|manifest_unknown|name_unknown' "$tmp/error" >/dev/null; then
        echo absent
    else
        cat "$tmp/error" >&2
        return 1
    fi
}
declare -A digest
for part in server runner; do
    image=$prefix/$part
    skopeo inspect --raw "oci-archive:dist/ci/$part.oci.tar" > "$tmp/index"
    digest[$part]="sha256:$(sha256sum "$tmp/index" | cut -d' ' -f1)"
    test "${digest[$part]}" = "$(jq -er --arg key "$image:$VERSION" '.images[$key]' dist/public/release-manifest.json)"
    for ref in "$VERSION" "sha-$GITHUB_SHA"; do
        current=$(read_digest "$image:$ref")
        [[ $current == absent || $current == "${digest[$part]}" ]] || { echo "Conflict at $image:$ref"; exit 1; }
    done
done
# Include drafts in discovery. Match by tag and reject a reused title.
title="Aproximity Flow $tag"
assert_tag
gh api --paginate "repos/$repo/releases?per_page=100" --slurp | jq 'add // []' > "$tmp/releases"
jq -e --arg t "$tag" --arg n "$title" 'all(.[]; .name!=$n or .tag_name==$t)' "$tmp/releases"
pre=false
if [[ $RELEASE_CHANNEL != stable ]]; then pre=true; fi
if ! jq -e --arg t "$tag" 'any(.[]; .tag_name==$t)' "$tmp/releases" >/dev/null; then
    assert_tag
    wrote=1
    gh release create "$tag" --verify-tag --draft --target "$GITHUB_SHA" --title "$title" \
        --notes-file dist/public/release-notes.md --prerelease="$pre" --latest=false
fi
gh release view "$tag" --json isDraft,isPrerelease,targetCommitish,name,assets > "$tmp/release"
jq -e --arg sha "$GITHUB_SHA" --arg n "$title" --argjson pre "$pre" \
    '.targetCommitish==$sha and .name==$n and .isPrerelease==$pre' "$tmp/release"
draft=$(jq -r .isDraft "$tmp/release")
mkdir "$tmp/check"
for path in dist/public/*; do
    file=${path##*/}
    if ! jq -e --arg f "$file" 'any(.assets[]; .name==$f)' "$tmp/release" >/dev/null; then
        test "$draft" = true
        assert_tag
        wrote=1
        gh release upload "$tag" "$path"
    fi
done
verify_assets() {
    gh release download "$tag" --dir "$1"
    diff -qr dist/public "$1"
}
verify_assets "$tmp/check"
copy_index() {
    local ref=$1 existing
    existing=$(read_digest "$image:$ref")
    if [[ $existing != "${digest[$part]}" ]]; then
        [[ $existing == absent || $ref == latest ]]
        assert_tag
        wrote=1
        skopeo copy --all --preserve-digests "oci-archive:dist/ci/$part.oci.tar" "docker://$image:$ref"
        existing=$(read_digest "$image:$ref")
        test "$existing" = "${digest[$part]}"
    fi
    echo "$image:$ref verified" >> "$GITHUB_STEP_SUMMARY"
}
for part in server runner; do
    image=$prefix/$part
    copy_index "$VERSION"
    copy_index "sha-$GITHUB_SHA"
done
if [[ $draft == true ]]; then
    assert_tag
    wrote=1
    gh release edit "$tag" --draft=false --latest=false
fi
verify_assets "$tmp/published"
if [[ $pre == false ]]; then
    # Compare against every stable tag, including tags created while this job waited.
    # A newer tag that is not yet published still blocks promotion of this older release.
    assert_tag
    gh api --paginate "repos/$repo/tags?per_page=100" --jq '.[].name' > "$tmp/tags"
    newest=$(grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' "$tmp/tags" | sort -V | tail -1)
    if [[ $newest == "$tag" ]]; then
        for part in server runner; do image=$prefix/$part; copy_index latest; done
        wrote=1
        gh release edit "$tag" --latest
    fi
fi
