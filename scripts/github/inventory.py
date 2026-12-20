"""Public GitHub release asset contract.

The signed JFrog manifest is a different file. This list is only the flat
GitHub Release inventory.
"""
import hashlib
import json
import sys
import re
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

    manifest = json.loads((root / "release-manifest.json").read_text())
    refs = {f"ghcr.io/spektrium/aproximity-flow/{part}:{version}" for part in ("server", "runner", "docs")}
    if set(manifest["images"]) != refs or set(manifest["image_platforms"]) != refs:
        raise SystemExit("incomplete image inventory")
    for ref, index in manifest["images"].items():
        platforms = manifest["image_platforms"][ref]
        if set(platforms) != {"linux/amd64", "linux/arm64"} or not all(
            re.fullmatch(r"sha256:[0-9a-f]{64}", d) for d in (index, *platforms.values())
        ):
            raise SystemExit(f"invalid platform inventory for {ref}")
    names = set(expected) - {"SHA256SUMS"}
    if any(path.is_symlink() or not path.is_file() for path in root.iterdir()):
        raise SystemExit("release inventory must contain regular files only")
    checksums = {}
    for line in (root / "SHA256SUMS").read_text().splitlines():
        digest, sep, name = line.partition("  ")
        if not re.fullmatch(r"[0-9a-f]{64}", digest) or not sep or name not in names or name in checksums:
            raise SystemExit("invalid or duplicate checksum entry")
        checksums[name] = digest
    if checksums.keys() != names:
        raise SystemExit("incomplete checksum inventory")
    del checksums["release-manifest.json"]
    if manifest.get("artifacts") != checksums:
        raise SystemExit("manifest does not match checksum inventory")


def stable_versions(pages):
    """Classify published distributions using the REST releases inventory."""
    if not isinstance(pages, list) or not pages or not all(isinstance(page, list) for page in pages):
        raise SystemExit("invalid releases response")
    complete = set()
    for page in pages:
        for release in page:
            if type(release["draft"]) is not bool or type(release["prerelease"]) is not bool:
                raise SystemExit("invalid release flags")
            tag = release["tag_name"]
            if release["draft"] or release["prerelease"] or not re.fullmatch(r"v(?:0|[1-9]\d*)(?:\.(?:0|[1-9]\d*)){2}", tag):
                continue
            version = tag[1:]
            assets = release["assets"]
            if not isinstance(assets, list):
                raise SystemExit("invalid release assets")
            names = [asset["name"] for asset in assets]
            if not set(required_names(version)).issubset(names):
                continue  # source-only or incomplete historical release
            if len(names) != len(set(names)) or not re.fullmatch(r"[0-9a-f]{40}", release["target_commitish"]):
                raise SystemExit(f"ambiguous release metadata for {tag}")
            for asset in assets:
                if asset["state"] != "uploaded" or asset["size"] <= 0:
                    break
                if not re.fullmatch(r"sha256:[0-9a-f]{64}", asset["digest"]):
                    raise SystemExit(f"invalid asset digest for {tag}")
            else:
                complete.add(version)
    return sorted(complete, key=lambda v: tuple(map(int, v.split("."))))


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
        "database_schema": 33,
        "runner_protocol": 2,
        "module_abi": [1, 2, 3],
        "license": "AGPL-3.0-only",
        "images": images,
        "image_platforms": {
            ref: {f"linux/{arch}": "sha256:" + hashlib.sha256((ref + arch).encode()).hexdigest()
                  for arch in ("amd64", "arm64")}
            for ref in images
        },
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
    if argv[1:] == ["stable"]:
        for version in stable_versions(json.load(sys.stdin)):
            print(version)
        return
    if len(argv) == 8 and argv[1] == "fixture":
        write_fixture(argv[2], argv[3], argv[4], {
            "server": argv[5], "runner": argv[6], "docs": argv[7],
        })
        return
    raise SystemExit("usage: inventory.py check DIR | fixture DIR VERSION COMMIT SERVER RUNNER DOCS")


if __name__ == "__main__":
    main(sys.argv)
