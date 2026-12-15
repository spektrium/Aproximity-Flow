#!/bin/sh
# Check license metadata that this repository controls. It does not certify
# third-party compatibility.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
cd "$root"
expected=0d96a4ff68ad6d4b6f1f30f713b18d5184912ba8dd389f86aa7710db079abcb0
actual=$(sha256sum LICENSE | awk '{print $1}')
test "$actual" = "$expected"
grep -q 'GNU AFFERO GENERAL PUBLIC LICENSE' LICENSE
if grep -q 'AGPL-3.0-or-later' LICENSE README.md docs/README.ru.md packaging/debian/copyright scripts/ci/release.env; then
    echo "AGPL-3.0-or-later is not the selected license" >&2
    exit 1
fi
grep -q 'AGPL-3.0-only' scripts/ci/release.env
grep -q 'AGPL-3.0-only' packaging/debian/copyright
grep -q 'AGPL-3.0-only' web/package.json
grep -q 'AGPL-3.0-only' deploy/server/Dockerfile
grep -q 'AGPL-3.0-only' deploy/runner/Dockerfile
if grep -n UNLICENSED \
    Makefile scripts/ci/release.env scripts/publish-images.sh \
    packaging/debian/copyright deploy/server/Dockerfile deploy/runner/Dockerfile \
    deployments/docker/Dockerfile README.md docs/README.ru.md CONTRIBUTING.md web/package.json; then
    echo "UNLICENSED remains in project metadata" >&2
    exit 1
fi
test -f THIRD_PARTY_NOTICES.md
GOFLAGS="${GOFLAGS:-} -mod=readonly"
export GOFLAGS
python3 - <<'PY'
import re
from pathlib import Path
notices = Path("THIRD_PARTY_NOTICES.md").read_text()
go = Path("go.mod").read_text()
block = go.split("require (", 1)[1].split(")", 1)[0]
modules = re.findall(r"^\s*([A-Za-z0-9_./-]+) v", block, re.M)
import json, subprocess
raw = subprocess.check_output(["go", "list", "-m", "-json", "all"], text=True)
decoder = json.JSONDecoder()
index = 0
while index < len(raw):
    while index < len(raw) and raw[index].isspace():
        index += 1
    if index >= len(raw):
        break
    item, index = decoder.raw_decode(raw, index)
    if not item.get("Main"):
        modules.append(item["Path"])
missing = sorted({name for name in modules if name not in notices})
if missing:
    raise SystemExit("THIRD_PARTY_NOTICES.md is missing Go modules: " + ", ".join(missing))
web = Path("web/package.json").read_text()
deps = web.split('"dependencies"', 1)[1].split("}", 1)[0]
names = re.findall(r'"([^"]+)":', deps)
missing = [name for name in names if name not in notices]
if missing:
    raise SystemExit("THIRD_PARTY_NOTICES.md is missing npm packages: " + ", ".join(missing))
PY
echo "License metadata matches AGPL-3.0-only"
