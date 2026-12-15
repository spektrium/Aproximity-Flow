#!/usr/bin/env bash
# Release policy checks on temporary repositories and fake registry commands.
# A negative case must show that no release or image write was attempted.
set -euo pipefail
unset GITHUB_REF GITHUB_EVENT_NAME GITHUB_SHA GITHUB_REF_TYPE GITHUB_REPOSITORY || true
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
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
        env GITHUB_EVENT_NAME=push GITHUB_REF="refs/tags/$tag" "$@" \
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
# Annotated and lightweight tags both peel to the tagged commit.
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
if [[ $1 == login ]]; then exit 0; fi
if [[ $1 == inspect && $2 == --raw ]]; then
    target=$3
    part=server
    [[ $target == *runner* ]] && part=runner
    if [[ $target == oci-archive:* || $AFLOW_REMOTE == same || -f $AFLOW_STATE/$part ]]; then
        printf 'local-index-%s\n' "$part"
        exit 0
    fi
    if [[ $AFLOW_REMOTE == absent ]]; then
        echo "manifest unknown" >&2
        exit 1
    fi
    printf 'remote-other-%s\n' "$part"
    exit 0
fi
if [[ $1 == copy ]]; then
    printf 'WRITE skopeo %s\n' "$*" >> "$AFLOW_FAKE_LOG"
    [[ $* == *runner* && $AFLOW_COPY_RUNNER == fail ]] && exit 1
    part=server
    [[ $* == *runner* ]] && part=runner
    mkdir -p "$AFLOW_STATE"
    touch "$AFLOW_STATE/$part"
    exit 0
fi
echo "unexpected skopeo $*" >&2
exit 1
EOF
    cat > "$bin/gh" <<'EOF'
#!/bin/bash
printf '%s\n' "$*" >> "$AFLOW_FAKE_LOG"
if [[ $1 == api && $* == *"/commits/"* ]]; then
    printf '%s\n' "$GITHUB_SHA"
    exit 0
fi
if [[ $1 == api && $* == *"/tags"* ]]; then
    printf '%s\n' "$AFLOW_TAGS"
    exit 0
fi
if [[ $1 == api && $* == *"/releases"* ]]; then
    # publish.sh treats each API page as an array and concatenates the pages.
    jq -n --argjson page "${AFLOW_RELEASES:-[]}" '[$page]'
    exit 0
fi
if [[ $1 == release && $2 == view ]]; then
    printf '%s\n' "$AFLOW_RELEASE_VIEW"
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
    cp -a "$AFLOW_PUBLIC/." "$dest/"
    exit 0
fi
if [[ $1 == release ]]; then
    printf 'WRITE gh %s\n' "$*" >> "$AFLOW_FAKE_LOG"
    [[ $AFLOW_EDIT_FAIL == 1 && $* == *--draft=false* ]] && exit 1
    exit 0
fi
echo "unexpected gh $*" >&2
exit 1
EOF
    chmod +x "$bin/gh" "$bin/skopeo"
}

stage_public() {
    local dir=$1 server_digest=$2 runner_digest=$3
    mkdir -p "$dir/dist/public" "$dir/dist/ci" "$dir/scripts/github"
    cp "$root/scripts/github/version.sh" "$root/scripts/github/publish.sh" "$dir/scripts/github/"
    printf 'local\n' > "$dir/dist/ci/server.oci.tar"
    printf 'local\n' > "$dir/dist/ci/runner.oci.tar"
    jq -n --arg sha "$4" --arg version "$version" --arg server "$server_digest" --arg runner "$runner_digest" \
        '{commit:$sha,version:$version,channel:"stable",server:$version,runner:$version,images:{(("ghcr.io/spektrium/aproximity-flow/server:")+$version):$server,(("ghcr.io/spektrium/aproximity-flow/runner:")+$version):$runner}}' \
        > "$dir/dist/public/release-manifest.json"
    (
        cd "$dir/dist/public"
        sha256sum release-manifest.json > SHA256SUMS
    )
}

digest_of() {
    printf 'local-index-%s\n' "$1" | sha256sum | awk '{print "sha256:" $1}'
}

publish_env() {
    local dir=$1
    local sha
    sha=$(git -C "$dir" rev-parse HEAD)
    git -C "$dir" tag -f "v$version" >/dev/null
    git -C "$dir" update-ref refs/remotes/origin/main HEAD
    export PATH="$2:$PATH"
    export AFLOW_FAKE_LOG=$3 AFLOW_STATE=$4 AFLOW_PUBLIC=$dir/dist/public
    export GITHUB_EVENT_NAME=push GITHUB_REF_TYPE=tag GITHUB_REF="refs/tags/v$version"
    export GITHUB_REPOSITORY=spektrium/Aproximity-Flow GITHUB_SHA=$sha GITHUB_ACTOR=tester GH_TOKEN=fake
    export VERSION=$version RELEASE_CHANNEL=stable GITHUB_STEP_SUMMARY=$dir/summary
    export AFLOW_TAGS="v$version" AFLOW_REMOTE=conflict AFLOW_RELEASES='[]'
    export AFLOW_RELEASE_VIEW='{}' AFLOW_COPY_RUNNER=ok AFLOW_EDIT_FAIL=0
}

no_writes() {
    if grep -q '^WRITE ' "$1"; then
        fail "write recorded: $(grep '^WRITE ' "$1")"
    fi
}

bin=$(mktemp -d)
state=$(mktemp -d)
plog=$(mktemp)
install_fakes "$bin"
server_digest=$(digest_of server)
runner_digest=$(digest_of runner)
conflict=$(new_repo)
stage_public "$conflict" "$server_digest" "$runner_digest" "$(git -C "$conflict" rev-parse HEAD)"
publish_env "$conflict" "$bin" "$plog" "$state"
: > "$plog"
assert_fail "different digest" bash -c "cd '$conflict' && bash scripts/github/publish.sh"
no_writes "$plog"

release_view() {
    local sha=$1 draft=$2
    local assets name
    assets=$(jq -n '[{name:"release-manifest.json"},{name:"SHA256SUMS"}]')
    name="Aproximity Flow v$VERSION"
    AFLOW_RELEASE_VIEW=$(jq -n --arg sha "$sha" --arg name "$name" --argjson draft "$draft" --argjson assets "$assets" \
        '{isDraft:$draft,isPrerelease:false,targetCommitish:$sha,name:$name,assets:$assets}')
    AFLOW_RELEASES=$(jq -n --arg tag "v$VERSION" --arg name "$name" '[{tag_name:$tag,name:$name}]')
    export AFLOW_RELEASE_VIEW AFLOW_RELEASES
}

same=$(new_repo)
stage_public "$same" "$server_digest" "$runner_digest" "$(git -C "$same" rev-parse HEAD)"
publish_env "$same" "$bin" "$plog" "$state"
release_view "$GITHUB_SHA" false
export AFLOW_REMOTE=same AFLOW_TAGS="v$version"
: > "$plog"
(cd "$same" && bash scripts/github/publish.sh)
if grep -E 'WRITE (skopeo|gh release (create|upload))' "$plog"; then
    fail "republish replaced bytes"
fi
grep -q 'WRITE gh release edit' "$plog"

older=$(new_repo)
stage_public "$older" "$server_digest" "$runner_digest" "$(git -C "$older" rev-parse HEAD)"
publish_env "$older" "$bin" "$plog" "$state"
release_view "$GITHUB_SHA" false
export AFLOW_REMOTE=same AFLOW_TAGS=$'v'"$version"$'\nv9.9.9'
: > "$plog"
(cd "$older" && bash scripts/github/publish.sh)
if grep -q ':latest' "$plog"; then
    fail "older stable promoted latest"
fi

partial=$(new_repo)
stage_public "$partial" "$server_digest" "$runner_digest" "$(git -C "$partial" rev-parse HEAD)"
publish_env "$partial" "$bin" "$plog" "$state"
release_view "$GITHUB_SHA" true
export AFLOW_REMOTE=absent AFLOW_COPY_RUNNER=fail AFLOW_RELEASES='[]'
: > "$plog"
assert_fail "runner copy after server" bash -c "cd '$partial' && bash scripts/github/publish.sh"
grep -q 'WRITE skopeo copy' "$plog"
if grep -q 'runner:.*WRITE' "$plog"; then
    :
fi
# The failed runner copy is recorded, and latest promotion must not have started.
if grep -q ':latest' "$plog"; then
    fail "partial image copy promoted latest"
fi

draft=$(new_repo)
stage_public "$draft" "$server_digest" "$runner_digest" "$(git -C "$draft" rev-parse HEAD)"
publish_env "$draft" "$bin" "$plog" "$state"
release_view "$GITHUB_SHA" true
export AFLOW_REMOTE=same AFLOW_EDIT_FAIL=1 AFLOW_TAGS="v$version"
: > "$plog"
assert_fail "draft edit" bash -c "cd '$draft' && bash scripts/github/publish.sh"
grep -q 'WRITE gh release edit .*--draft=false' "$plog"
if grep -q ':latest' "$plog"; then
    fail "failed undraft still promoted latest"
fi

python3 - "$root" <<'PY'
import pathlib, sys
root = pathlib.Path(sys.argv[1])
release = (root / ".github/workflows/release.yml").read_text()
if "github.repository == 'spektrium/Aproximity-Flow'" not in release:
    raise SystemExit("release workflow does not pin the upstream repository")
if "github.event_name == 'push' && github.ref_type == 'tag'" not in release:
    raise SystemExit("release workflow can publish outside a tag push")
for path in (root / ".github/workflows").glob("*.yml"):
    if "pull_request_target" in path.read_text():
        raise SystemExit(f"{path.name} uses pull_request_target")
PY

printf '%s\n' "Release policy checks passed"
