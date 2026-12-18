"""Public GitHub release asset contract.

The signed JFrog manifest is a different file. This list is only the flat
GitHub Release inventory.
"""
import hashlib
import json
import sys
from pathlib import Path

SCHEMA = 2


def required_names(version):
    names = []
    for arch in ("amd64", "arm64"):
        names.extend([
            f"aproximity-runner_{version}_{arch}.deb",
            f"aproximity-runner_{version}_linux_{arch}.tar.gz",
            f"flow_{version}_linux_{arch}.tar.gz",
            f"sbom-server-linux-{arch}.spdx.json",
            f"sbom-runner-linux-{arch}.spdx.json",
            f"sbom-docs-linux-{arch}.spdx.json",
            f"sbom-aproximity-runner-deb-{arch}.spdx.json",
            f"sbom-aproximity-runner-linux-{arch}.spdx.json",
            f"sbom-flow-linux-{arch}.spdx.json",
        ])
    names.extend([
        "compose.yml",
        "compose.runner.yml",
        "env.example",
        f"aproximity-flow-{version}-source.tar.gz",
        f"docs-{version}.tar.gz",
        "LICENSE",
        "THIRD_PARTY_NOTICES.md",
        "third-party-licenses.tar.gz",
        "sbom.spdx.json",
        "release-notes.md",
        "VERIFY.md",
        "build-statement.json",
        "release-manifest.json",
        "SHA256SUMS",
    ])
    return names


def check(directory):
    root = Path(directory)
    files = sorted(path.name for path in root.iterdir() if path.is_file())
    version = _version(root)
    expected = required_names(version)
    missing = [name for name in expected if name not in files]
    extra = [name for name in files if name not in expected]
    empty = [name for name in expected if name not in missing and root.joinpath(name).stat().st_size == 0]
    if missing or extra or empty:
        raise SystemExit(
            "release inventory rejected: "
            f"missing={missing} unexpected={extra} empty={empty}"
        )


def _version(root):
    manifest = root / "release-manifest.json"
    if manifest.is_file():
        return json.loads(manifest.read_text())["version"]
    env = root.parent / "ci" / "release.env"
    for line in env.read_text().splitlines():
        if line.startswith("VERSION="):
            return line.split("=", 1)[1]
    raise SystemExit("release version is not in the manifest or release.env")


def write_fixture(directory, version, commit, digests):
    """Build a non-empty inventory for publication tests. Digests are index digests."""
    root = Path(directory)
    root.mkdir(parents=True, exist_ok=True)
    for child in root.iterdir():
        if child.is_file():
            child.unlink()
    images = {
        f"ghcr.io/spektrium/aproximity-flow/{part}:{version}": digest
        for part, digest in digests.items()
    }
    placeholder = {
        name: b"fixture\n"
        for name in required_names(version)
        if name not in ("release-manifest.json", "SHA256SUMS", "build-statement.json", "VERIFY.md")
    }
    statement = {
        "schema": "aproximity-flow-build-statement/v1",
        "signed": False,
        "slsa_level": None,
        "note": "Checksums detect corruption. This statement does not authenticate the publisher.",
        "version": version,
        "commit": commit,
    }
    verify = (
        "SHA256SUMS detects corrupted downloads. It is not a publisher signature.\n"
        "GitHub artifact attestations, when the publication job records them, bind a digest to the source commit.\n"
        "Verify an image by its digest from release-manifest.json. Do not install from the latest tag.\n"
    )
    placeholder["build-statement.json"] = (json.dumps(statement, indent=2) + "\n").encode()
    placeholder["VERIFY.md"] = verify.encode()
    for name, payload in placeholder.items():
        root.joinpath(name).write_bytes(payload)
    artifacts = {
        name: hashlib.sha256(root.joinpath(name).read_bytes()).hexdigest()
        for name in sorted(placeholder)
    }
    manifest = {
        "manifest_schema": SCHEMA,
        "version": version,
        "channel": "stable",
        "source": "https://github.com/spektrium/Aproximity-Flow",
        "repository": "spektrium/Aproximity-Flow",
        "commit": commit,
        "tag": f"v{version}",
        "created": "2023-11-14T22:13:20Z",
        "server": version,
        "runner": version,
        "cli": version,
        "platforms": ["linux/amd64", "linux/arm64"],
        "database_schema": 31,
        "runner_protocol": 2,
        "module_abi": [1, 2, 3],
        "license": "AGPL-3.0-only",
        "images": images,
        "provenance": {
            "statement": "build-statement.json",
            "instructions": "VERIFY.md",
            "checksums_authenticate_publisher": False,
            "slsa_level": None,
        },
        "artifacts": artifacts,
    }
    encoded = (json.dumps(manifest, indent=2) + "\n").encode()
    root.joinpath("release-manifest.json").write_bytes(encoded)
    lines = []
    for path in sorted(root.iterdir()):
        if path.name == "SHA256SUMS":
            continue
        lines.append(f"{hashlib.sha256(path.read_bytes()).hexdigest()}  {path.name}")
    root.joinpath("SHA256SUMS").write_text("\n".join(lines) + "\n")


def main(argv):
    if len(argv) == 3 and argv[1] == "check":
        check(argv[2])
        return
    if len(argv) >= 7 and argv[1] == "fixture":
        write_fixture(argv[2], argv[3], argv[4], {
            "server": argv[5], "runner": argv[6], "docs": argv[7],
        })
        return
    raise SystemExit("usage: inventory.py check DIR | fixture DIR VERSION COMMIT SERVER RUNNER DOCS")


if __name__ == "__main__":
    main(sys.argv)
