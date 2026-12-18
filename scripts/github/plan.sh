#!/usr/bin/env bash
# Report the publication this artifact would perform. This command has no remote writes.
set -euo pipefail
if [[ ${GITHUB_EVENT_NAME:-} == push && ${GITHUB_REF_TYPE:-} == tag ]]; then
    echo "Refusing to describe a tag push as a rehearsal" >&2
    exit 1
fi
python3 scripts/github/inventory.py check dist/public
(cd dist/public && sha256sum --quiet --strict -c SHA256SUMS)
version=$(jq -r .version dist/public/release-manifest.json)
channel=$(jq -r .channel dist/public/release-manifest.json)
commit=$(jq -r .commit dist/public/release-manifest.json)
report=${1:-dist/publication-plan.json}
assets=$(find dist/public -type f -printf '%f\n' | jq -R . | jq -s 'sort')
jq -n --arg version "$version" --arg channel "$channel" --arg commit "$commit" \
    --argjson images "$(jq '.images' dist/public/release-manifest.json)" \
    --argjson assets "$assets" \
    '{
      mode:"build-only",
      writes:false,
      version:$version,
      channel:$channel,
      commit:$commit,
      images:$images,
      assets:$assets,
      planned:[
        "create or continue a draft GitHub Release for the exact version tag",
        "upload missing assets without replacing bytes",
        "publish server, runner and docs OCI indexes by version tag",
        "record GitHub artifact attestations for those index digests",
        "publish the draft only after checksums, digests and anonymous pull succeed",
        "move major, minor and latest aliases only for a stable release that is still the newest in that series"
      ]
    }' > "$report"
echo "Rehearsal plan written to $report. No registry or release write was requested."
