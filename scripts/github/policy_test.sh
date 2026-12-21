#!/usr/bin/env bash
# Release policy checks on temporary repositories and a stateful fake registry.
# A negative case must show that no release or image write was attempted.
set -euo pipefail
unset GITHUB_REF GITHUB_EVENT_NAME GITHUB_SHA GITHUB_REF_TYPE GITHUB_REPOSITORY || true
root=$(CDPATH='' cd -- "$(dirname "$0")/../.." && pwd)
version=$(awk '/^## /{print $2;exit}' "$root/CHANGELOG.md")
fail() { printf '%s\n' "$1" >&2; exit 1; }

assert_fail() {
    local name=$1
    shift
    if "$@"; then
        fail "$name unexpectedly succeeded"
    fi
}

new_repo() {
    local dir
    dir=$(mktemp -d)
    git -C "$dir" init -q -b main
    git -C "$dir" config user.email policy@example.com
    git -C "$dir" config user.name Policy
    printf '## %s\n\n- note\n' "$version" > "$dir/CHANGELOG.md"
    git -C "$dir" add CHANGELOG.md
    git -C "$dir" commit -q -m init
    git -C "$dir" update-ref refs/remotes/origin/main HEAD
    printf '%s\n' "$dir"
}

run_version() {
    local dir=$1 tag=$2
    shift 2
    (
        cd "$dir"
        sha=$(git rev-parse HEAD)
        env GITHUB_EVENT_NAME=push GITHUB_REF="refs/tags/$tag" GITHUB_SHA="$sha" "$@" \
            sh "$root/scripts/github/version.sh" "$tag"
    )
}

dir=$(new_repo)
git -C "$dir" tag "v$version"
git -C "$dir" tag -a "v$version-rc.1" -m rc
git -C "$dir" tag -a "v$version-beta.1" -m beta
run_version "$dir" "v$version" | grep -Fx 'RELEASE_CHANNEL=stable' >/dev/null
run_version "$dir" "v$version-rc.1" | grep -Fx 'RELEASE_CHANNEL=testing' >/dev/null
run_version "$dir" "v$version-beta.1" | grep -Fx 'RELEASE_CHANNEL=beta' >/dev/null
test "$(git -C "$dir" rev-parse "v$version^{commit}")" = "$(git -C "$dir" rev-parse "v$version-rc.1^{commit}")"

side=$(new_repo)
git -C "$side" checkout -q -b side
echo side > "$side/side.txt"
git -C "$side" add side.txt
git -C "$side" commit -q -m side
git -C "$side" tag "v$version"
assert_fail "tag outside main" run_version "$side" "v$version"

moved=$(new_repo)
git -C "$moved" tag "v$version"
echo more >> "$moved/CHANGELOG.md"
git -C "$moved" add CHANGELOG.md
git -C "$moved" commit -q -m move
assert_fail "moved tag" run_version "$moved" "v$version"

deleted=$(new_repo)
git -C "$deleted" tag "v$version"
git -C "$deleted" tag -d "v$version" >/dev/null
assert_fail "deleted tag" run_version "$deleted" "v$version"

mismatch=$(new_repo)
git -C "$mismatch" tag v0.0.1
assert_fail "changelog mismatch" run_version "$mismatch" v0.0.1
assert_fail "invalid semver" sh "$root/scripts/github/version.sh" v01.2.3
assert_fail "alpha is not a supported channel" sh "$root/scripts/github/version.sh" "v$version-alpha.1"

. "$root/scripts/deb-version.sh"
test "$(deb_version 0.4.0-beta.1)" = "0.4.0~beta.1"
test "$(deb_version 0.4.0-rc.1)" = "0.4.0~rc.1"
test "$(deb_version 0.4.0)" = "0.4.0"
if command -v dpkg >/dev/null; then
    dpkg --compare-versions "$(deb_version 0.4.0-beta.1)" lt "$(deb_version 0.4.0-rc.1)"
    dpkg --compare-versions "$(deb_version 0.4.0-rc.1)" lt "$(deb_version 0.4.0)"
fi

bomb=$(mktemp -d)
log=$(mktemp)
cat > "$bomb/gh" <<'EOF'
#!/bin/sh
printf '%s\n' "$*" >> "$AFLOW_FAKE_LOG"
exit 99
EOF
cp "$bomb/gh" "$bomb/skopeo"
chmod +x "$bomb/gh" "$bomb/skopeo"
refuse() {
    local event=$1 ref_type=$2 repository=$3
    : > "$log"
    if (
        cd "$root"
        env PATH="$bomb:$PATH" AFLOW_FAKE_LOG="$log" \
            GITHUB_EVENT_NAME="$event" GITHUB_REF_TYPE="$ref_type" \
            GITHUB_REPOSITORY="$repository" VERSION="$version" RELEASE_CHANNEL=stable \
            GITHUB_SHA=abc GH_TOKEN=fake \
            bash scripts/github/publish.sh
    ); then
        fail "publish accepted $event $repository"
    fi
    if [ -s "$log" ]; then
        fail "publish attempted a command before refusing: $(cat "$log")"
    fi
}
refuse workflow_dispatch tag spektrium/Aproximity-Flow
refuse pull_request tag spektrium/Aproximity-Flow
refuse push branch spektrium/Aproximity-Flow
refuse push tag other/Aproximity-Flow

install_fakes() {
    local bin=$1
    cat > "$bin/skopeo" <<'EOF'
#!/bin/bash
printf '%s\n' "$*" >> "$AFLOW_FAKE_LOG"
if [[ $1 == login ]]; then cat >/dev/null; exit 0; fi
if [[ $1 == inspect && $2 == --raw ]]; then
    target=$3
    if [[ $target == oci-archive:* ]]; then
        cat "${target#oci-archive:}"
        exit 0
    fi
    ref=${target#docker://}
    anon=0
    if [[ -z ${REGISTRY_AUTH_FILE:-} ]]; then anon=1
    elif [[ -f ${REGISTRY_AUTH_FILE} ]] && grep -qx '{}' "$REGISTRY_AUTH_FILE"; then anon=1
    fi
    if [[ $anon == 1 && ${AFLOW_ANON:-allow} == deny ]]; then
        echo "unauthorized" >&2
        exit 1
    fi
    if [[ $anon == 1 && ${AFLOW_BLOB:-ok} == missing && $ref == *@sha256:* ]]; then
        echo "blob unknown" >&2
        exit 1
    fi
    if [[ ${AFLOW_GHCR:-ok} == down ]]; then
        echo "connection refused" >&2
        exit 1
    fi
    key=$(printf '%s' "$ref" | tr '/:' '__')
    if [[ -f $AFLOW_STATE/oci/$key ]]; then
        cat "$AFLOW_STATE/oci/$key"
        exit 0
    fi
    echo "manifest unknown" >&2
    exit 1
fi
if [[ $1 == copy ]]; then
    args=("$@")
    src=${args[${#args[@]}-2]}
    dst=${args[${#args[@]}-1]}
    if [[ $dst == dir:* ]]; then
        # Match real Skopeo's digest-only platform pull contract.
        if [[ ! $src =~ ^docker://ghcr\.io/spektrium/aproximity-flow/(server|runner|docs)@sha256:[0-9a-f]{64}$ ]]; then
            echo "invalid platform pull reference: $src" >&2
            exit 1
        fi
        printf 'READ skopeo %s\n' "$*" >> "$AFLOW_FAKE_LOG"
        anon=0
        if [[ -z ${REGISTRY_AUTH_FILE:-} ]]; then anon=1
        elif [[ -f ${REGISTRY_AUTH_FILE} ]] && grep -qx '{}' "$REGISTRY_AUTH_FILE"; then anon=1
        fi
        if [[ $anon == 1 && ${AFLOW_ANON:-allow} == deny ]]; then
            echo "unauthorized" >&2
            exit 1
        fi
        if [[ ${AFLOW_BLOB:-ok} == missing ]]; then
            echo "blob unknown" >&2
            exit 1
        fi
        dest=${dst#dir:}
        mkdir -p "$dest"
        printf '{"config":{"digest":"sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"},"layers":[{"digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}]}\n' > "$dest/manifest.json"
        if [[ ${AFLOW_BLOB:-ok} != config ]]; then
            printf 'config\n' > "$dest/eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
        fi
        printf 'layer\n' > "$dest/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        exit 0
    fi
    printf 'WRITE skopeo %s\n' "$*" >> "$AFLOW_FAKE_LOG"
    ref=${dst#docker://}
    part=server
    [[ $ref == *"/runner:"* || $ref == *"/runner/"* ]] && part=runner
    [[ $ref == *"/docs:"* ]] && part=docs
    [[ $part == runner && ${AFLOW_COPY_RUNNER:-ok} == fail ]] && exit 1
    [[ $part == docs && ${AFLOW_COPY_DOCS:-ok} == fail ]] && exit 1
    key=$(printf '%s' "$ref" | tr '/:' '__')
    mkdir -p "$AFLOW_STATE/oci"
    cp "${src#oci-archive:}" "$AFLOW_STATE/oci/$key"
    exit 0
fi
echo "unexpected skopeo $*" >&2
exit 1
EOF
    cat > "$bin/gh" <<'EOF'
#!/bin/bash
printf '%s\n' "$*" >> "$AFLOW_FAKE_LOG"
mkdir -p "$AFLOW_STATE"
if [[ ${AFLOW_GH_MODE:-ok} == rate ]]; then
    echo "API rate limit exceeded" >&2
    exit 1
fi
if [[ ${AFLOW_GH_MODE:-ok} == timeout ]]; then
    echo "request timed out" >&2
    exit 1
fi
if [[ $1 == api && $* == *"/commits/"* ]]; then
    printf '%s\n' "${AFLOW_TAG_SHA:-$GITHUB_SHA}"
    exit 0
fi
if [[ $1 == api && $* == *"/tags"* ]]; then
    printf '%s\n' "$AFLOW_TAGS"
    exit 0
fi
if [[ $1 == api && $* == *"/releases"* ]]; then
    if [[ -f $AFLOW_STATE/queried ]]; then
        if [[ ${AFLOW_METADATA:-ok} == fail ]]; then exit 1; fi
        if [[ ${AFLOW_METADATA:-ok} == malformed ]]; then echo '{'; exit 0; fi
    fi
    touch "$AFLOW_STATE/queried"
    jq '[.releases | map({draft:false,prerelease:false,assets:[]} + .)]' "$AFLOW_STATE/gh.json"
    exit 0
fi
if [[ $1 == release && $2 == view ]]; then
    jq -c '.view' "$AFLOW_STATE/gh.json"
    exit 0
fi
if [[ $1 == release && $2 == download ]]; then
    dest=.
    previous=
    for arg in "$@"; do
        if [[ $previous == --dir ]]; then dest=$arg; fi
        previous=$arg
    done
    mkdir -p "$dest"
    cp -a "$AFLOW_STATE/assets/." "$dest/"
    if [[ ${AFLOW_EXTRA_ASSET:-} == 1 ]]; then printf 'extra\n' > "$dest/extra.txt"; fi
    exit 0
fi
if [[ $1 == release && $2 == create ]]; then
    printf 'WRITE gh %s\n' "$*" >> "$AFLOW_FAKE_LOG"
    pre=false
    [[ $* == *"--prerelease=true"* ]] && pre=true
    if [[ -f $AFLOW_STATE/gh.json ]]; then
        jq --arg sha "$GITHUB_SHA" --arg name "Aproximity Flow v$VERSION" --argjson pre "$pre" --arg tag "v$VERSION" \
            '.releases += [{tag_name:$tag,name:$name,draft:true,prerelease:$pre}] | .view={isDraft:true,isPrerelease:$pre,targetCommitish:$sha,name:$name,isLatest:false,assets:[]}' \
            "$AFLOW_STATE/gh.json" > "$AFLOW_STATE/gh.next"
        mv "$AFLOW_STATE/gh.next" "$AFLOW_STATE/gh.json"
    else
        jq -n --arg sha "$GITHUB_SHA" --arg name "Aproximity Flow v$VERSION" --argjson pre "$pre" --arg tag "v$VERSION" \
            '{releases:[{tag_name:$tag,name:$name,draft:true,prerelease:$pre}],view:{isDraft:true,isPrerelease:$pre,targetCommitish:$sha,name:$name,isLatest:false,assets:[]}}' \
            > "$AFLOW_STATE/gh.json"
    fi
    mkdir -p "$AFLOW_STATE/assets"
    exit 0
fi
if [[ $1 == release && $2 == upload ]]; then
    printf 'WRITE gh %s\n' "$*" >> "$AFLOW_FAKE_LOG"
    file=${!#}
    base=${file##*/}
    if [[ -e $AFLOW_STATE/assets/$base ]]; then
        echo "asset exists and clobber is refused" >&2
        exit 1
    fi
    cp "$file" "$AFLOW_STATE/assets/$base"
    jq --arg name "$base" '.view.assets += [{name:$name}]' "$AFLOW_STATE/gh.json" > "$AFLOW_STATE/gh.next"
    mv "$AFLOW_STATE/gh.next" "$AFLOW_STATE/gh.json"
    exit 0
fi
if [[ $1 == release && $2 == edit ]]; then
    printf 'WRITE gh %s\n' "$*" >> "$AFLOW_FAKE_LOG"
    [[ ${AFLOW_EDIT_FAIL:-0} == 1 && $* == *"--draft=false"* ]] && exit 1
    latest=false
    [[ $* == *"--latest=true"* ]] && latest=true
    jq --argjson latest "$latest" '.view.isDraft=false | .view.isLatest=$latest | .view as $v |
        .releases |= map(if .name==$v.name then .draft=false | .target_commitish=$v.targetCommitish |
        .assets=($v.assets | map(. + {state:"uploaded",size:12,digest:("sha256:"+("a"*64))})) else . end)' "$AFLOW_STATE/gh.json" > "$AFLOW_STATE/gh.next"
    mv "$AFLOW_STATE/gh.next" "$AFLOW_STATE/gh.json"
    exit 0
fi
if [[ $1 == attestation && $2 == verify ]]; then
    [[ ${AFLOW_ATTESTATIONS:-present} == present ]]
    exit
fi
echo "unexpected gh $*" >&2
exit 1
EOF
    chmod +x "$bin/gh" "$bin/skopeo"
}

no_writes() {
    if grep -q '^WRITE ' "$1"; then
        fail "write recorded: $(grep '^WRITE ' "$1")"
    fi
}

prepare() {
    local work=$1 channel=$2 server_body=$3 runner_body=$4 docs_body=$5 ver=${6:-$version}
    mkdir -p "$work/dist/ci" "$work/dist/public" "$work/scripts/github"
    cp "$root/scripts/github/version.sh" "$root/scripts/github/publish.sh" \
        "$root/scripts/github/plan.sh" "$root/scripts/github/inventory.py" "$work/scripts/github/"
    printf '{"manifests":[{"digest":"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","platform":{"os":"linux","architecture":"amd64"}}],"note":"%s"}\n' "$server_body" > "$work/dist/ci/server.oci.tar"
    printf '{"manifests":[{"digest":"sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc","platform":{"os":"linux","architecture":"amd64"}}],"note":"%s"}\n' "$runner_body" > "$work/dist/ci/runner.oci.tar"
    printf '{"manifests":[{"digest":"sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd","platform":{"os":"linux","architecture":"amd64"}}],"note":"%s"}\n' "$docs_body" > "$work/dist/ci/docs.oci.tar"
    local sha server runner docs
    sha=$(git -C "$work" rev-parse HEAD)
    server=$(sha256sum "$work/dist/ci/server.oci.tar" | awk '{print "sha256:" $1}')
    runner=$(sha256sum "$work/dist/ci/runner.oci.tar" | awk '{print "sha256:" $1}')
    docs=$(sha256sum "$work/dist/ci/docs.oci.tar" | awk '{print "sha256:" $1}')
    python3 "$root/scripts/github/inventory.py" fixture "$work/dist/public" "$ver" "$sha" "$server" "$runner" "$docs"
    if [[ $channel != stable ]]; then
        jq --arg channel "$channel" '.channel=$channel' "$work/dist/public/release-manifest.json" > "$work/dist/public/manifest.next"
        mv "$work/dist/public/manifest.next" "$work/dist/public/release-manifest.json"
        (cd "$work/dist/public" && rm -f SHA256SUMS && sha256sum -- * > SHA256SUMS)
    fi
    jq -n '{schema:1,results:{validate:"success",checks:"success",docs:"success",build:"success"}}' > "$work/dist/quality-gate.json"
    git -C "$work" tag -f "v$ver" >/dev/null
    git -C "$work" update-ref refs/remotes/origin/main HEAD
    jq -n '{releases:[],view:{isDraft:false,isPrerelease:false,targetCommitish:"",name:"",isLatest:false,assets:[]}}' > "$work/gh.json"
    mkdir -p "$work/oci" "$work/assets"
}

publish_env() {
    local work=$1
    export PATH="$2:$PATH"
    export AFLOW_FAKE_LOG=$3 AFLOW_STATE=$1 AFLOW_PUBLIC=$1/dist/public
    export GITHUB_EVENT_NAME=push GITHUB_REF_TYPE=tag GITHUB_REF="refs/tags/v$version"
    export GITHUB_REPOSITORY=spektrium/Aproximity-Flow
    GITHUB_SHA=$(git -C "$work" rev-parse HEAD)
    export GITHUB_SHA
    export GITHUB_ACTOR=tester GH_TOKEN=fake
    export VERSION=$version RELEASE_CHANNEL=${4:-stable}
    export GITHUB_STEP_SUMMARY=$work/summary
    export AFLOW_TAGS="v$version" AFLOW_GH_MODE=ok AFLOW_ANON=allow AFLOW_GHCR=ok
    export AFLOW_COPY_RUNNER=ok AFLOW_COPY_DOCS=ok AFLOW_EDIT_FAIL=0 AFLOW_TAG_SHA=$GITHUB_SHA
    export AFLOW_REQUIRE_ATTESTATIONS=${5:-0} AFLOW_ATTESTATIONS=present AFLOW_EXTRA_ASSET=0
}

bin=$(mktemp -d)
plog=$(mktemp)
install_fakes "$bin"

conflict=$(new_repo)
prepare "$conflict" stable server-a runner-a docs-a
printf 'other-server\n' > "$conflict/oci/$(printf '%s' "ghcr.io/spektrium/aproximity-flow/server:$version" | tr '/:' '__')"
publish_env "$conflict" "$bin" "$plog"
: > "$plog"
assert_fail "different digest" bash -c "cd '$conflict' && bash scripts/github/publish.sh"
no_writes "$plog"

same=$(new_repo)
prepare "$same" stable server-b runner-b docs-b
publish_env "$same" "$bin" "$plog"
export AFLOW_TAGS=$'v'"$version"$'\nv0.3.99\nv9.9.9'
: > "$plog"
(cd "$same" && bash scripts/github/publish.sh)
(cd "$same" && bash scripts/github/publish.sh)
writes=$(grep -c '^WRITE skopeo copy' "$plog" || true)
test "$writes" = 12
test "$(grep -c '^WRITE gh release create' "$plog")" = 1

older=$(new_repo)
prepare "$older" stable server-c runner-c docs-c
publish_env "$older" "$bin" "$plog"
python3 - "$root" > "$older/gh.json" <<'PYTEST'
import sys, json
sys.path.insert(0, sys.argv[1] + "/scripts/github")
from inventory import required_names
assets = [dict(name=name, size=42, state="uploaded", digest="sha256:"+"a"*64) for name in required_names("9.9.9")]
print(json.dumps({"releases":[dict(tag_name="v9.9.9", name="Aproximity Flow v9.9.9", target_commitish="b"*40, assets=assets)]}))
PYTEST
: > "$plog"
(cd "$older" && bash scripts/github/publish.sh)
if grep -E 'docker://[^ ]+:latest( |$)' "$plog"; then
    fail "older stable promoted latest"
fi

partial=$(new_repo)
prepare "$partial" stable server-d runner-d docs-d
publish_env "$partial" "$bin" "$plog"
export AFLOW_COPY_RUNNER=fail AFLOW_TAGS="v$version"
: > "$plog"
assert_fail "runner copy after server" bash -c "cd '$partial' && bash scripts/github/publish.sh"
grep -q 'WRITE skopeo copy' "$plog"
if grep -E 'docker://[^ ]+:latest( |$)' "$plog"; then
    fail "partial image copy promoted latest"
fi
export AFLOW_COPY_RUNNER=ok
(cd "$partial" && bash scripts/github/publish.sh)

docs_fail=$(new_repo)
prepare "$docs_fail" stable server-e runner-e docs-e
publish_env "$docs_fail" "$bin" "$plog"
export AFLOW_COPY_DOCS=fail
: > "$plog"
assert_fail "docs image missing" bash -c "cd '$docs_fail' && bash scripts/github/publish.sh"
if grep -E ':latest( |$)' "$plog"; then
    fail "missing docs image promoted latest"
fi

draft=$(new_repo)
prepare "$draft" stable server-f runner-f docs-f
publish_env "$draft" "$bin" "$plog"
export AFLOW_EDIT_FAIL=1 AFLOW_COPY_DOCS=ok
: > "$plog"
assert_fail "draft edit" bash -c "cd '$draft' && bash scripts/github/publish.sh"
if grep -E 'docker://[^ ]+:latest( |$)' "$plog"; then
    fail "failed undraft still promoted latest"
fi

candidate=$(new_repo)
prepare "$candidate" beta server-g runner-g docs-g "$version-beta.1"
publish_env "$candidate" "$bin" "$plog" beta
export VERSION="$version-beta.1" GITHUB_REF="refs/tags/v$version-beta.1" RELEASE_CHANNEL=beta
export AFLOW_EDIT_FAIL=0
: > "$plog"
(cd "$candidate" && bash scripts/github/publish.sh)
if grep -E 'docker://[^ ]+:latest( |$)' "$plog"; then
    fail "prerelease moved latest"
fi

anon=$(new_repo)
prepare "$anon" stable server-h runner-h docs-h
publish_env "$anon" "$bin" "$plog"
export AFLOW_ANON=deny
: > "$plog"
assert_fail "anonymous pull" bash -c "cd '$anon' && bash scripts/github/publish.sh"
if grep -E 'docker://[^ ]+:latest( |$)' "$plog"; then
    fail "private package still moved latest"
fi

missing_gate=$(new_repo)
prepare "$missing_gate" stable server-i runner-i docs-i
rm "$missing_gate/dist/quality-gate.json"
publish_env "$missing_gate" "$bin" "$plog"
export AFLOW_ANON=allow
: > "$plog"
assert_fail "missing quality gate" bash -c "cd '$missing_gate' && bash scripts/github/publish.sh"
no_writes "$plog"

bad_tag=$(new_repo)
prepare "$bad_tag" stable server-j runner-j docs-j
publish_env "$bad_tag" "$bin" "$plog"
export AFLOW_TAG_SHA=0000000000000000000000000000000000000000
: > "$plog"
assert_fail "moved remote tag" bash -c "cd '$bad_tag' && bash scripts/github/publish.sh"
no_writes "$plog"

rate=$(new_repo)
prepare "$rate" stable server-k runner-k docs-k
publish_env "$rate" "$bin" "$plog"
export AFLOW_GH_MODE=rate AFLOW_TAG_SHA=$GITHUB_SHA
: > "$plog"
assert_fail "rate limit" bash -c "cd '$rate' && bash scripts/github/publish.sh"
no_writes "$plog"

down=$(new_repo)
prepare "$down" stable server-l runner-l docs-l
publish_env "$down" "$bin" "$plog"
export AFLOW_GH_MODE=ok AFLOW_GHCR=down
: > "$plog"
assert_fail "registry unavailable" bash -c "cd '$down' && bash scripts/github/publish.sh"
no_writes "$plog"

extra=$(new_repo)
prepare "$extra" stable server-m runner-m docs-m
publish_env "$extra" "$bin" "$plog"
export AFLOW_GHCR=ok AFLOW_EXTRA_ASSET=1
: > "$plog"
assert_fail "unexpected asset" bash -c "cd '$extra' && bash scripts/github/publish.sh"

tamper=$(new_repo)
prepare "$tamper" stable server-n runner-n docs-n
printf 'tamper\n' >> "$tamper/dist/public/LICENSE"
publish_env "$tamper" "$bin" "$plog"
export AFLOW_EXTRA_ASSET=0 AFLOW_REQUIRE_ATTESTATIONS=0
: > "$plog"
assert_fail "checksum mismatch" bash -c "cd '$tamper' && bash scripts/github/publish.sh"
no_writes "$plog"

immutable=$(new_repo)
prepare "$immutable" stable server-o runner-o docs-o
sha=$(git -C "$immutable" rev-parse HEAD)
jq -n --arg sha "$sha" --arg tag "v$version" --arg name "Aproximity Flow v$version" \
    '{releases:[{tag_name:$tag,name:$name}],view:{isDraft:false,isPrerelease:false,targetCommitish:$sha,name:$name,isLatest:true,assets:[]}}' \
    > "$immutable/gh.json"
publish_env "$immutable" "$bin" "$plog"
: > "$plog"
assert_fail "immutable release missing assets" bash -c "cd '$immutable' && bash scripts/github/publish.sh"
no_writes "$plog"

missing_attest=$(new_repo)
prepare "$missing_attest" stable server-p runner-p docs-p
publish_env "$missing_attest" "$bin" "$plog" stable 1
export AFLOW_ATTESTATIONS=missing
: > "$plog"
assert_fail "missing attestations" bash -c "cd '$missing_attest' && bash scripts/github/publish.sh"
if grep -E 'docker://[^ ]+:latest( |$)' "$plog"; then
    fail "missing attestations still promoted latest"
fi

rcver="${version}-rc.1"
shared=$(new_repo)
prepare "$shared" testing rc-server rc-runner rc-docs "$rcver"
publish_env "$shared" "$bin" "$plog" testing
export VERSION="$rcver" GITHUB_REF="refs/tags/v$rcver" RELEASE_CHANNEL=testing AFLOW_TAGS="v$rcver" AFLOW_REQUIRE_ATTESTATIONS=0
: > "$plog"
(cd "$shared" && bash scripts/github/publish.sh)
printf '{"manifests":[{"digest":"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}],"note":"stable-server"}\n' > "$shared/dist/ci/server.oci.tar"
printf '{"manifests":[{"digest":"sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"}],"note":"stable-runner"}\n' > "$shared/dist/ci/runner.oci.tar"
printf '{"manifests":[{"digest":"sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"}],"note":"stable-docs"}\n' > "$shared/dist/ci/docs.oci.tar"
sha=$(git -C "$shared" rev-parse HEAD)
server=$(sha256sum "$shared/dist/ci/server.oci.tar" | awk '{print "sha256:" $1}')
runner=$(sha256sum "$shared/dist/ci/runner.oci.tar" | awk '{print "sha256:" $1}')
docs=$(sha256sum "$shared/dist/ci/docs.oci.tar" | awk '{print "sha256:" $1}')
python3 "$root/scripts/github/inventory.py" fixture "$shared/dist/public" "$version" "$sha" "$server" "$runner" "$docs"
git -C "$shared" tag -f "v$version" >/dev/null
jq -n '{releases:[],view:{isDraft:false,isPrerelease:false,targetCommitish:"",name:"",isLatest:false,assets:[]}}' > "$shared/gh.json"
rm -rf "$shared/assets"
mkdir -p "$shared/assets"
export VERSION="$version" GITHUB_REF="refs/tags/v$version" RELEASE_CHANNEL=stable
export AFLOW_TAGS=$'v'"$rcver"$'\nv'"$version"
: > "$plog"
(cd "$shared" && bash scripts/github/publish.sh)
if grep -q 'sha-' "$plog"; then
    fail "same commit used an ambiguous sha tag"
fi
rc_key=$(printf '%s' "ghcr.io/spektrium/aproximity-flow/server:$rcver" | tr '/:' '__')
stable_key=$(printf '%s' "ghcr.io/spektrium/aproximity-flow/server:$version" | tr '/:' '__')
if cmp -s "$shared/oci/$rc_key" "$shared/oci/$stable_key"; then
    fail "rc and stable from one commit stored the same index"
fi

plan_repo=$(new_repo)
prepare "$plan_repo" stable server-q runner-q docs-q
bomb=$(mktemp -d)
printf '#!/bin/sh\nprintf "%%s\\n" "$*" >> "%s"\nexit 99\n' "$plog" > "$bomb/gh"
cp "$bomb/gh" "$bomb/skopeo"
chmod +x "$bomb/gh" "$bomb/skopeo"
: > "$plog"
(
    cd "$plan_repo"
    env PATH="$bomb:$PATH" GITHUB_EVENT_NAME=workflow_dispatch GITHUB_REF_TYPE=branch \
        bash scripts/github/plan.sh dist/publication-plan.json
)
jq -e '.writes==false and .mode=="build-only"' "$plan_repo/dist/publication-plan.json" >/dev/null
if [ -s "$plog" ]; then
    fail "rehearsal called gh or skopeo: $(cat "$plog")"
fi
if (
    cd "$plan_repo"
    env GITHUB_EVENT_NAME=push GITHUB_REF_TYPE=tag bash scripts/github/plan.sh dist/publication-plan.json
); then
    fail "rehearsal accepted a tag push"
fi

newer=$(new_repo)
prepare "$newer" stable server-r runner-r docs-r
publish_env "$newer" "$bin" "$plog"
jq -n '{releases:[{tag_name:"v0.0.1",name:"Aproximity Flow v0.0.1",draft:false,prerelease:false,assets:[{name:"release-manifest.json"}]}],view:{isDraft:false,isPrerelease:false,targetCommitish:"",name:"",isLatest:true,assets:[{name:"release-manifest.json"}]}}' \
    > "$newer/gh.json"
: > "$plog"
(cd "$newer" && bash scripts/github/publish.sh)
grep -q -- '--latest=true' "$plog" || fail "new stable after a previous release was not marked latest"

source_only=$(new_repo)
prepare "$source_only" stable server-s runner-s docs-s
publish_env "$source_only" "$bin" "$plog"
jq -n '{releases:[{tag_name:"v9.9.9",name:"Aproximity Flow v9.9.9",draft:false,prerelease:false,assets:[]}],view:{isDraft:false,isPrerelease:false,targetCommitish:"",name:"",isLatest:true,assets:[]}}' \
    > "$source_only/gh.json"
: > "$plog"
(cd "$source_only" && bash scripts/github/publish.sh)
grep -q -- '--latest=true' "$plog" || fail "source-only release blocked latest"
grep -E 'docker://[^ ]+:latest( |$)' "$plog" >/dev/null || fail "source-only release blocked latest alias"

for problem in malformed fail config partial; do
    trial=$(new_repo)
    prepare "$trial" stable server-t runner-t docs-t
    publish_env "$trial" "$bin" "$plog"
    : > "$plog"
    if [[ $problem == partial ]]; then
        jq '.releases += [{tag_name:"v9.9.9",assets:[{name:"release-manifest.json"}]}]' "$trial/gh.json" > "$trial/next"
        mv "$trial/next" "$trial/gh.json"
        (cd "$trial" && bash scripts/github/publish.sh)
        grep -q -- '--latest=true' "$plog" || fail "single asset blocked latest"
    else
        export AFLOW_METADATA=$problem AFLOW_BLOB=$problem
        assert_fail "$problem during completion" bash -c "cd '$trial' && bash scripts/github/publish.sh"
        jq -e '.view.isDraft' "$trial/gh.json" >/dev/null || fail "failure undrafted release"
        if grep -Eq 'WRITE .*(:latest|--draft=false)' "$plog"; then fail "premature promotion"; fi
        unset AFLOW_METADATA AFLOW_BLOB
    fi
done

blob=$(new_repo)
prepare "$blob" stable server-t runner-t docs-t
publish_env "$blob" "$bin" "$plog"
export AFLOW_BLOB=missing
: > "$plog"
assert_fail "unavailable blob" bash -c "cd '$blob' && bash scripts/github/publish.sh"
if grep -E 'docker://[^ ]+:latest( |$)' "$plog"; then
    fail "missing blob still promoted latest"
fi
export AFLOW_BLOB=ok

retry=$(new_repo)
prepare "$retry" stable server-u runner-u docs-u
publish_env "$retry" "$bin" "$plog"
: > "$plog"
(cd "$retry" && bash scripts/github/publish.sh)
(cd "$retry" && bash scripts/github/publish.sh)
test "$(grep -c '^WRITE gh release create' "$plog")" = 1

interrupt=$(new_repo)
prepare "$interrupt" stable server-v runner-v docs-v
publish_env "$interrupt" "$bin" "$plog"
export AFLOW_COPY_DOCS=fail
: > "$plog"
assert_fail "interrupted publication" bash -c "cd '$interrupt' && bash scripts/github/publish.sh"
export AFLOW_COPY_DOCS=ok
(cd "$interrupt" && bash scripts/github/publish.sh)
grep -q -- '--latest=true' "$plog" || fail "recovered publication did not finish latest"

printf '%s\n' "Release policy checks passed"
