"""Describe GitHub assets and OCI indexes without claiming a distribution signature."""
import hashlib
import json
import os
import re
from pathlib import Path

from inventory import SCHEMA, required_names

ROOT = Path(__file__).resolve().parents[2]


def contract_int(path, name):
    match = re.search(rf"^\t{name}\s+=\s+(\d+)", path.read_text(), re.M)
    if not match:
        raise SystemExit(f"{path} does not define {name}")
    return int(match.group(1))


def product_contract():
    engine = ROOT / "internal" / "engine" / "runners.go"
    schema = max(int(path.name.split("_")[0]) for path in (ROOT / "migrations").glob("[0-9]*.sql"))
    protocol = contract_int(engine, "CurrentProtocolVersion")
    abi_max = contract_int(engine, "ModuleABIMax")
    return schema, protocol, list(range(1, abi_max + 1))


def image_index(part):
    data = Path(f"dist/ci/{part}.manifest").read_bytes()
    document = json.loads(data)
    platforms = {}
    attestations = 0
    for manifest in document["manifests"]:
        annotations = manifest.get("annotations") or {}
        if annotations.get("vnd.docker.reference.type") == "attestation-manifest":
            attestations += 1
            continue
        platform = manifest["platform"]
        platforms[f'{platform["os"]}/{platform["architecture"]}'] = manifest["digest"]
    if sorted(platforms) != ["linux/amd64", "linux/arm64"]:
        raise SystemExit(f"{part} index platforms are {sorted(platforms)}")
    if os.environ.get("AFLOW_OCI_ATTEST") == "1" and attestations < 2:
        raise SystemExit(f"{part} index is missing attestation manifests")
    return "sha256:" + hashlib.sha256(data).hexdigest(), platforms


def main():
    env = os.environ
    version, revision = env["VERSION"], env["REVISION"]
    source = env["SOURCE"]
    base = f"{source}/blob/{revision}"
    out = Path("dist/public")
    schema, protocol, abi = product_contract()
    images, platforms = {}, {}
    for part in ("server", "runner", "docs"):
        name = f'{env["REGISTRY"]}/{env["IMAGE_NAMESPACE"]}/{part}:{version}'
        digest, image_platforms = image_index(part)
        images[name] = digest
        platforms[name] = image_platforms
    changes = (ROOT / "CHANGELOG.md").read_text().split("\n## ")[1].split("\n", 1)[1]
    changes = re.sub(r"\]\((docs/[^)]+)\)", rf"]({base}/\1)", changes)
    (out / "release-notes.md").write_text(
        f"Aproximity Flow {version} · {env['RELEASE_CHANNEL']} · self-hosted CI/CD under active development.\n\n"
        f"License: AGPL-3.0-only. The corresponding source of this release is `aproximity-flow-{version}-source.tar.gz` "
        f"in these assets and {base}.\n"
        "SHA256SUMS detects corruption. It does not authenticate the publisher and it is not a signature. "
        "GHCR and GitHub Releases are updated separately and can diverge if publication stops halfway.\n\n"
        f"## Changes\n{changes}"
        "## Installation and compatibility\n\n"
        f"[Install from Compose]({base}/docs/installation/public.md) or install the matching "
        f"`aproximity-runner_{version}_<arch>.deb`. Check SHA256SUMS, then compare image digests. "
        f"Do not install production from the `latest` tag. "
        f"[Back up]({base}/docs/administration/backup-restore.md) before [upgrading]({base}/docs/upgrades/server.md) "
        f"to schema {schema}. Review [limitations]({base}/KNOWN_LIMITATIONS.md) and "
        f"[the full changelog]({base}/CHANGELOG.md).\n\n"
        + "".join(f"- `{image}@{digest}`\n" for image, digest in images.items())
    )
    (out / "VERIFY.md").write_text(
        "\n".join([
            "# Verify this release",
            "",
            "These checks answer different questions.",
            "",
            "- `sha256sum --strict -c SHA256SUMS` detects a corrupted or truncated download. It does not authenticate the publisher.",
            "- `gh attestation verify <file> --repo spektrium/Aproximity-Flow` checks a GitHub artifact attestation when the publication job recorded one. A missing attestation is not a checksum failure.",
            "- Compare each OCI index digest in `release-manifest.json` with `skopeo inspect --raw docker://<image>@<digest>`. Pull by digest or by the exact version tag. Do not use `latest` as the installation reference.",
            "- Image and package SBOMs are the `sbom-*.spdx.json` assets. `sbom.spdx.json` is the Go and npm software bill of materials. An SBOM is not a vulnerability waiver.",
            "- The signed JFrog `manifest.json` is a separate channel. This file does not verify it, and this release does not claim a SLSA level.",
            "",
        ])
    )
    statement = {
        "schema": "aproximity-flow-build-statement/v1",
        "signed": False,
        "slsa_level": None,
        "note": "This statement binds the recorded version, commit and index digests. It is not a signature.",
        "version": version,
        "channel": env["RELEASE_CHANNEL"],
        "commit": revision,
        "source": source,
        "created": env["CREATED"],
        "images": images,
        "image_platforms": platforms,
    }
    (out / "build-statement.json").write_text(json.dumps(statement, indent=2) + "\n")
    covered = [
        path for path in sorted(out.iterdir())
        if path.name not in ("release-manifest.json", "SHA256SUMS")
    ]
    expected = set(required_names(version)) - {"release-manifest.json", "SHA256SUMS"}
    present = {path.name for path in covered}
    if present != expected:
        raise SystemExit(f"asset set mismatch: missing={sorted(expected - present)} unexpected={sorted(present - expected)}")
    manifest = {
        "manifest_schema": SCHEMA,
        "version": version,
        "channel": env["RELEASE_CHANNEL"],
        "source": source,
        "repository": "spektrium/Aproximity-Flow",
        "commit": revision,
        "tag": f"v{version}",
        "created": env["CREATED"],
        "server": version,
        "runner": version,
        "cli": version,
        "platforms": env["TARGET_PLATFORMS"].split(","),
        "database_schema": schema,
        "runner_protocol": protocol,
        "module_abi": abi,
        "license": env["LICENSE"],
        "images": images,
        "image_platforms": platforms,
        "sbom": {
            "software": "sbom.spdx.json",
            "components": sorted(name for name in present if name.startswith("sbom-")),
        },
        "provenance": {
            "statement": "build-statement.json",
            "instructions": "VERIFY.md",
            "checksums_authenticate_publisher": False,
            "slsa_level": None,
        },
        "artifacts": {path.name: hashlib.sha256(path.read_bytes()).hexdigest() for path in covered},
    }
    (out / "release-manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")


if __name__ == "__main__":
    main()
