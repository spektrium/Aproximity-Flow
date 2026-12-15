"""Describe GitHub assets and OCI indexes without claiming a distribution signature."""
import hashlib
import json
import os
import re
from pathlib import Path

env = os.environ
version, revision = env["VERSION"], env["REVISION"]
base = f'{env["SOURCE"]}/blob/{revision}'
out = Path("dist/public")
images = {}
for part in ("server", "runner"):
    name = f'{env["REGISTRY"]}/{env["IMAGE_NAMESPACE"]}/{part}:{version}'
    data = Path(f"dist/ci/{part}.manifest").read_bytes()
    platforms = sorted(m["platform"]["architecture"] for m in json.loads(data)["manifests"])
    assert platforms == ["amd64", "arm64"]
    images[name] = "sha256:" + hashlib.sha256(data).hexdigest()

changes = Path("CHANGELOG.md").read_text().split("\n## ")[1].split("\n", 1)[1]
changes = re.sub(r'\]\((docs/[^)]+)\)', rf']({base}/\1)', changes)
schema = max(int(p.name.split("_")[0]) for p in Path("migrations").glob("[0-9]*.sql"))
(out / "release-notes.md").write_text(f"""Aproximity Flow {version} · {env['RELEASE_CHANNEL']} · self-hosted CI/CD under active development.

License: AGPL-3.0-only. The corresponding source of this release is `aproximity-flow-{version}-source.tar.gz` in these assets and {base}.
Checksums detect corruption. They do not authenticate the publisher. GHCR and GitHub Releases are updated separately and can diverge if publication stops halfway.

## Changes
{changes}
## Installation and compatibility

[Install from Compose]({base}/docs/installation/public.md) or install the matching
`aproximity-runner_{version}_<arch>.deb`. Check SHA256SUMS before installation.
[Back up]({base}/docs/administration/backup-restore.md) before [upgrading]({base}/docs/upgrades/server.md)
to schema {schema}. Review [limitations]({base}/KNOWN_LIMITATIONS.md) and
[the full changelog]({base}/CHANGELOG.md) for breaking changes and security fixes.

""" + "".join(f"- `{image}@{digest}`\n" for image, digest in images.items()))
manifest = dict(version=version, server=version, runner=version, commit=revision,
                created=env["CREATED"], channel=env["RELEASE_CHANNEL"], images=images,
                platforms=env["TARGET_PLATFORMS"].split(","), database_schema=schema,
                runner_protocol=2, module_abi=[1, 2, 3], artifacts={
                    p.name: hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(out.iterdir())
                    if p.name not in ("release-manifest.json", "SHA256SUMS")})
(out / "release-manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")
