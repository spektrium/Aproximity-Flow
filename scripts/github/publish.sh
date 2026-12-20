#!/usr/bin/env bash
# Publish one verified workflow artifact. GHCR and GitHub Releases are not one
# transaction. Retry this job with the original artifact. Do not rebuild another
# commit under the same tag, and do not replace an existing digest.
set -euo pipefail
step=${1:-all}
tag=v$VERSION
repo=${GITHUB_REPOSITORY:-}
prefix=ghcr.io/spektrium/aproximity-flow
parts=(server runner docs)
tmp=$(mktemp -d)
wrote=0
cleanup() { rm -rf "$tmp"; }
on_err() {
    local message
    if [[ $wrote == 1 ]]; then
        message="Partial publication possible. Inspect the draft, assets and GHCR indexes for $tag. Retry this job with the original artifact."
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

note() {
    printf '%s\n' "$1"
    if [[ -n ${GITHUB_STEP_SUMMARY:-} ]]; then printf '%s\n' "$1" >> "$GITHUB_STEP_SUMMARY"; fi
}

refuse() {
    echo "$1" >&2
    exit 1
}

if [[ $repo != spektrium/Aproximity-Flow ]]; then
    refuse "Refusing to publish outside spektrium/Aproximity-Flow"
fi
if [[ ${GITHUB_EVENT_NAME:-} != push || ${GITHUB_REF_TYPE:-} != tag ]]; then
    refuse "Refusing to publish from event ${GITHUB_EVENT_NAME:-unset} ref type ${GITHUB_REF_TYPE:-unset}"
fi
sh scripts/github/version.sh "$tag"
python3 scripts/github/inventory.py check dist/public
(cd dist/public && sha256sum --quiet --strict -c SHA256SUMS)
jq -e --arg sha "$GITHUB_SHA" --arg v "$VERSION" --arg c "$RELEASE_CHANNEL" \
    '.manifest_schema==2 and .commit==$sha and .version==$v and .channel==$c and .server==$v and .runner==$v and .cli==$v and .provenance.checksums_authenticate_publisher==false and .provenance.slsa_level==null' \
    dist/public/release-manifest.json >/dev/null
jq -e '.results.validate=="success" and .results.checks=="success" and .results.docs=="success" and .results.build=="success"' \
    dist/quality-gate.json >/dev/null

assert_tag() {
    test "$(gh api "repos/$repo/commits/$tag" --jq .sha)" = "$GITHUB_SHA"
}

read_error() {
    if grep -Ei 'manifest unknown|name unknown|manifest_unknown|name_unknown' "$tmp/error" >/dev/null; then
        echo absent
        return 0
    fi
    cat "$tmp/error" >&2
    return 1
}

read_digest() {
    local attempt=1
    while true; do
        if skopeo inspect --raw "docker://$1" > "$tmp/raw" 2>"$tmp/error"; then
            printf 'sha256:%s\n' "$(sha256sum "$tmp/raw" | awk '{print $1}')"
            return 0
        fi
        if [[ $attempt -ge 3 ]] || ! grep -Ei 'timeout|timed out|rate limit|temporarily unavailable|connection reset|502|503' "$tmp/error" >/dev/null; then
            read_error
            return
        fi
        sleep "$attempt"
        attempt=$((attempt + 1))
    done
}

anon_auth() {
    if [[ ! -f $tmp/anon-auth.json ]]; then
        printf '{}\n' > "$tmp/anon-auth.json"
    fi
    printf '%s\n' "$tmp/anon-auth.json"
}

anon_digest() {
    local saved=${REGISTRY_AUTH_FILE:-} status=0
    export REGISTRY_AUTH_FILE
    REGISTRY_AUTH_FILE=$(anon_auth)
    if skopeo inspect --raw "docker://$1" > "$tmp/raw" 2>"$tmp/error"; then
        printf 'sha256:%s\n' "$(sha256sum "$tmp/raw" | awk '{print $1}')"
    else
        cat "$tmp/error" >&2
        status=1
    fi
    if [[ -n $saved ]]; then export REGISTRY_AUTH_FILE=$saved; else unset REGISTRY_AUTH_FILE; fi
    return "$status"
}

anon_layers() {
    local image=$1 digest saved=${REGISTRY_AUTH_FILE:-} layer
    if ! jq -e '.manifests | arrays' "$tmp/raw" >/dev/null 2>&1; then
        refuse "Anonymous pull requires an OCI index for $image"
    fi
    export REGISTRY_AUTH_FILE
    REGISTRY_AUTH_FILE=$(anon_auth)
    while read -r digest; do
        [[ -n $digest ]] || continue
        rm -rf "$tmp/pull"
        if ! skopeo copy --preserve-digests "docker://$image@$digest" "dir:$tmp/pull" >"$tmp/copy" 2>"$tmp/error"; then
            cat "$tmp/error" >&2
            if [[ -n $saved ]]; then export REGISTRY_AUTH_FILE=$saved; else unset REGISTRY_AUTH_FILE; fi
            refuse "Anonymous platform pull failed for $image@$digest"
        fi
        if [[ ! -f $tmp/pull/manifest.json ]]; then
            if [[ -n $saved ]]; then export REGISTRY_AUTH_FILE=$saved; else unset REGISTRY_AUTH_FILE; fi
            refuse "Anonymous platform pull wrote no manifest for $image@$digest"
        fi
        while read -r layer; do
            [[ -n $layer ]] || continue
            if [[ ! -f $tmp/pull/$layer && ! -f $tmp/pull/${layer#sha256:} ]]; then
                if [[ -n $saved ]]; then export REGISTRY_AUTH_FILE=$saved; else unset REGISTRY_AUTH_FILE; fi
                refuse "Anonymous layer pull failed for $image@$digest $layer"
            fi
        done < <(jq -r '.layers[]?.digest // empty' "$tmp/pull/manifest.json")
    done < <(jq -r '.manifests[].digest' "$tmp/raw")
    if [[ -n $saved ]]; then export REGISTRY_AUTH_FILE=$saved; else unset REGISTRY_AUTH_FILE; fi
}

declare -A digest
for part in "${parts[@]}"; do
    image=$prefix/$part
    skopeo inspect --raw "oci-archive:dist/ci/$part.oci.tar" > "$tmp/index"
    digest[$part]="sha256:$(sha256sum "$tmp/index" | awk '{print $1}')"
    test "${digest[$part]}" = "$(jq -er --arg key "$image:$VERSION" '.images[$key]' dist/public/release-manifest.json)"
done

assert_tag
echo "$GH_TOKEN" | skopeo login --authfile "$tmp/auth" --username "$GITHUB_ACTOR" --password-stdin ghcr.io
export REGISTRY_AUTH_FILE="$tmp/auth"

for part in "${parts[@]}"; do
    current=$(read_digest "$prefix/$part:$VERSION")
    [[ $current == absent || $current == "${digest[$part]}" ]] || refuse "Conflict at $prefix/$part:$VERSION"
done

title="Aproximity Flow $tag"
assert_tag
gh api --paginate "repos/$repo/releases?per_page=100" --slurp | jq 'add // []' > "$tmp/releases"
jq -e --arg t "$tag" --arg n "$title" 'all(.[]; .name!=$n or .tag_name==$t)' "$tmp/releases" >/dev/null
pre=false
if [[ $RELEASE_CHANNEL != stable ]]; then pre=true; fi
if ! jq -e --arg t "$tag" 'any(.[]; .tag_name==$t)' "$tmp/releases" >/dev/null; then
    assert_tag
    wrote=1
    gh release create "$tag" --verify-tag --draft --target "$GITHUB_SHA" --title "$title" \
        --notes-file dist/public/release-notes.md --prerelease="$pre" --latest=false
fi
load_release() {
    gh release view "$tag" --json isDraft,isPrerelease,targetCommitish,name,assets,isLatest > "$tmp/release"
}
load_release
jq -e --arg sha "$GITHUB_SHA" --arg n "$title" --argjson pre "$pre" \
    '.targetCommitish==$sha and .name==$n and .isPrerelease==$pre' "$tmp/release" >/dev/null
draft=$(jq -r .isDraft "$tmp/release")
if [[ $draft != true ]]; then
    missing=0
    for path in dist/public/*; do
        file=${path##*/}
        if ! jq -e --arg f "$file" 'any(.assets[]; .name==$f)' "$tmp/release" >/dev/null; then
            missing=1
        fi
    done
    if [[ $missing == 1 ]]; then
        refuse "Published release $tag is immutable. Refusing to add or replace assets."
    fi
fi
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
    rm -rf "$1"
    mkdir -p "$1"
    gh release download "$tag" --dir "$1"
    diff -qr dist/public "$1"
}
verify_assets "$tmp/check"

copy_version() {
    local part=$1 existing
    image=$prefix/$part
    existing=$(read_digest "$image:$VERSION")
    if [[ $existing == absent ]]; then
        assert_tag
        wrote=1
        skopeo copy --all --preserve-digests "oci-archive:dist/ci/$part.oci.tar" "docker://$image:$VERSION"
        existing=$(read_digest "$image:$VERSION")
    fi
    test "$existing" = "${digest[$part]}"
    note "$image:$VERSION verified"
}
for part in "${parts[@]}"; do
    copy_version "$part"
done
mkdir -p dist
jq -n --arg tag "$tag" --arg version "$VERSION" --arg sha "$GITHUB_SHA" \
    --arg server "${digest[server]}" --arg runner "${digest[runner]}" --arg docs "${digest[docs]}" \
    '{phase:"staged",tag:$tag,version:$version,commit:$sha,digests:{server:$server,runner:$runner,docs:$docs}}' \
    > dist/publication-state.json
if [[ -n ${GITHUB_OUTPUT:-} ]]; then
    printf 'server_digest=%s\nrunner_digest=%s\ndocs_digest=%s\n' \
        "${digest[server]}" "${digest[runner]}" "${digest[docs]}" >> "$GITHUB_OUTPUT"
fi
python3 - "$VERSION" <<'PY'
import json, sys
version = sys.argv[1]
manifest = json.load(open("dist/public/release-manifest.json"))
subjects = []
for part in ("server", "runner", "docs"):
    ref = f"ghcr.io/spektrium/aproximity-flow/{part}:{version}"
    image = ref.rsplit(":", 1)[0]
    subjects.append({"image": image, "digest": manifest["images"][ref], "sbom": f"dist/public/sbom-{part}-linux-amd64.spdx.json"})
    for platform, digest in sorted(manifest.get("image_platforms", {}).get(ref, {}).items()):
        arch = platform.split("/")[1]
        subjects.append({"image": image, "digest": digest, "sbom": f"dist/public/sbom-{part}-linux-{arch}.spdx.json"})
open("dist/attest-subjects.json", "w").write(json.dumps(subjects))
PY
if [[ -n ${GITHUB_OUTPUT:-} ]]; then
    printf 'subjects=%s\n' "$(cat dist/attest-subjects.json)" >> "$GITHUB_OUTPUT"
fi

stable_versions() {
    gh api --paginate "repos/$repo/releases?per_page=100" --slurp |
        jq -r 'add // [] | .[] | select(.draft==false and (.prerelease==false or .prerelease==null) and ((.assets // []) | length) > 0) | .tag_name' |
        grep -E '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$' | sed 's/^v//' | sort -V || true
}
version_gt() {
    [[ $(printf '%s\n%s\n' "$1" "$2" | sort -V | tail -1) == "$1" && $1 != "$2" ]]
}
owns() {
    local newest=$1
    [[ $newest == "$VERSION" ]]
}

promote_alias() {
    local part=$1 ref=$2 existing known newer
    image=$prefix/$part
    existing=$(read_digest "$image:$ref")
    if [[ $existing == "${digest[$part]}" ]]; then
        note "$image:$ref already matches"
        return 0
    fi
    if [[ $existing != absent ]]; then
        known=0
        newer=0
        while read -r candidate; do
            [[ -n $candidate ]] || continue
            if [[ $(read_digest "$prefix/$part:$candidate") == "$existing" ]]; then
                known=1
                if version_gt "$candidate" "$VERSION"; then newer=1; fi
            fi
        done < <(stable_versions)
        if [[ $newer == 1 ]]; then
            note "$image:$ref stays on a newer release"
            return 0
        fi
        if [[ $known != 1 ]]; then
            refuse "Conflict at $image:$ref"
        fi
    fi
    assert_tag
    wrote=1
    skopeo copy --all --preserve-digests "oci-archive:dist/ci/$part.oci.tar" "docker://$image:$ref"
    test "$(read_digest "$image:$ref")" = "${digest[$part]}"
    note "$image:$ref updated"
}

finish() {
    local major minor newest_all newest_major newest_minor latest_flag=false
    test "$(jq -r .phase dist/publication-state.json)" = staged
    test "$(jq -r .commit dist/publication-state.json)" = "$GITHUB_SHA"
    for part in "${parts[@]}"; do
        test "$(jq -r --arg part "$part" '.digests[$part]' dist/publication-state.json)" = "${digest[$part]}"
        test "$(read_digest "$prefix/$part:$VERSION")" = "${digest[$part]}"
    done
    if [[ ${AFLOW_REQUIRE_ATTESTATIONS:-} == 1 ]]; then
        for part in "${parts[@]}"; do
            gh attestation verify "oci://$prefix/$part:$VERSION" --repo "$repo" >/dev/null
        done
    fi
    load_release
    draft=$(jq -r .isDraft "$tmp/release")
    verify_assets "$tmp/published"
    for part in "${parts[@]}"; do
        got=$(anon_digest "$prefix/$part:$VERSION") || refuse "Anonymous pull failed for $prefix/$part:$VERSION"
        test "$got" = "${digest[$part]}"
        anon_layers "$prefix/$part:$VERSION"
    done
    if [[ $RELEASE_CHANNEL == stable ]]; then
        newest_all=$({ stable_versions; printf '%s\n' "$VERSION"; } | awk 'NF' | sort -V | tail -1)
        if [[ $newest_all == "$VERSION" ]]; then latest_flag=true; fi
    fi
    if [[ $draft == true || $(jq -r .isLatest "$tmp/release") != "$latest_flag" ]]; then
        assert_tag
        wrote=1
        gh release edit "$tag" --draft=false --latest="$latest_flag"
    fi
    if [[ $RELEASE_CHANNEL == stable ]]; then
        major=${VERSION%%.*}
        minor=${VERSION%.*}
        newest_all=$(stable_versions | tail -1)
        newest_major=$(stable_versions | awk -F. -v major="$major" '$1==major { print }' | tail -1)
        newest_minor=$(stable_versions | awk -F. -v major="${minor%%.*}" -v minor="${minor#*.}" '$1==major && $2==minor { print }' | tail -1)
        if owns "$newest_all"; then
            for part in "${parts[@]}"; do promote_alias "$part" latest; done
        fi
        if owns "$newest_major"; then
            for part in "${parts[@]}"; do promote_alias "$part" "$major"; done
        fi
        if owns "$newest_minor"; then
            for part in "${parts[@]}"; do promote_alias "$part" "$minor"; done
        fi
    fi
    jq -n --arg tag "$tag" --arg version "$VERSION" --arg sha "$GITHUB_SHA" --argjson wrote "$wrote" \
        '{phase:"published",tag:$tag,version:$version,commit:$sha,wrote:$wrote,aliases_after_complete_set:true}' \
        > dist/publication-report.json
    note "Publication report written for $tag"
}

case "$step" in
    stage) ;;
    complete) finish ;;
    all) finish ;;
    *) refuse "Unknown publish step $step" ;;
esac
