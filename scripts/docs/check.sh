#!/bin/sh
set -eu
work=${DOCS_WORK_DIR:-$(mktemp -d)}
mkdir -p "$work"
source_ref=${DOCS_SOURCE_REF:-$(git rev-parse HEAD)}
release=${DOCS_RELEASE:-}
if [ -n "$release" ]; then
    sh scripts/docs/check-release.sh "$release"
fi
python scripts/docs/prepare.py --work "$work" --source-ref "$source_ref" --release "$release"
mkdocs build --strict -f "$work/mkdocs.yml"
go run ./cmd/flow lint "$work"/examples/*.yaml
python scripts/docs/assemble.py --site "$work/site" --output "$work/public" --release "$release"
python scripts/docs/links.py "$work/public"
python scripts/docs/review-scan.py "$work/public"
echo "Verified site: $work/public"
