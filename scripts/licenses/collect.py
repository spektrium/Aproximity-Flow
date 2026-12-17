#!/usr/bin/env python3
"""Inventory third-party licenses for the current checkout.

The output is an inventory of declared license texts. It is not a statement
that every component is compatible with AGPL-3.0-only.
"""
import json
import os
import re
import shutil
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / "THIRD_PARTY_LICENSES"
NOTICES = ROOT / "THIRD_PARTY_NOTICES.md"


def run(command, cwd):
    result = subprocess.run(command, cwd=cwd, check=True, text=True, capture_output=True)
    return result.stdout


def spdx_guess(text):
    sample = text[:4000]
    rules = [
        ("Apache-2.0", r"Apache License"),
        ("MIT", r"Permission is hereby granted, free of charge"),
        ("BSD-3-Clause", r"Redistribution and use in source and binary forms"),
        ("BSD-2-Clause", r"Redistribution and use in source and binary forms"),
        ("MPL-2.0", r"Mozilla Public License,? version 2"),
        ("0BSD", r"Permission to use, copy, modify, and/or distribute this software for any"),
        ("ISC", r"Permission to use, copy, modify, and(?:/or)? distribute"),
        ("Python-2.0", r"PYTHON SOFTWARE FOUNDATION LICENSE VERSION 2"),
        ("BlueOak-1.0.0", r"Blue Oak Model License"),
    ]
    # Prefer the more specific BSD clause count.
    if "BSD-3-Clause" in sample or re.search(r"Neither the name", sample):
        return "BSD-3-Clause"
    if re.search(r"Redistribution and use in source and binary forms", sample) and "Neither the name" not in sample:
        if re.search(r"2\. Redistributions in binary form", sample) and "3." not in sample[:2500]:
            return "BSD-2-Clause"
    for name, pattern in rules:
        if re.search(pattern, sample, re.I):
            return name
    return "NOASSERTION"


def copyright_lines(text):
    lines = []
    for line in text.splitlines():
        if re.search(r"copyright\s+(\(c\)|©|\d{4})", line, re.I) and len(line) < 240:
            lines.append(line.strip())
        if len(lines) == 3:
            break
    return lines


def write_license(destination, text):
    destination.parent.mkdir(parents=True, exist_ok=True)
    destination.write_text(text if text.endswith("\n") else text + "\n")


def module_roles():
    linked = set(run(["go", "list", "-deps", "-f", "{{if .Module}}{{.Module.Path}}{{end}}", "./..."], ROOT).split())
    tested = set(run(["go", "list", "-test", "-deps", "-f", "{{if .Module}}{{.Module.Path}}{{end}}", "./..."], ROOT).split())
    return linked, tested - linked


def go_modules():
    run(["go", "mod", "download", "all"], ROOT)
    linked, tests_only = module_roles()
    raw = run(["go", "list", "-m", "-json", "all"], ROOT)
    decoder = json.JSONDecoder()
    index = 0
    rows = []
    while index < len(raw):
        while index < len(raw) and raw[index].isspace():
            index += 1
        if index >= len(raw):
            break
        item, index = decoder.raw_decode(raw, index)
        if item.get("Main"):
            continue
        raw_dir = item.get("Dir") or ""
        directory = Path(raw_dir) if raw_dir else None
        if directory is not None and directory.resolve() == ROOT.resolve():
            directory = None
        license_path = None
        notice_path = None
        if directory is not None and directory.is_dir():
            for candidate in sorted(directory.iterdir()):
                name = candidate.name.lower()
                if candidate.is_file() and (name.startswith("license") or name.startswith("licence") or name.startswith("copying")):
                    license_path = candidate
                    break
            notice = directory / "NOTICE"
            if notice.is_file():
                notice_path = notice
        text = license_path.read_text(errors="replace") if license_path else ""
        ident = spdx_guess(text) if text else "NOASSERTION"
        slug = item["Path"].replace("/", "__")
        stored = None
        if text:
            stored = OUT / "go" / slug / (license_path.name if license_path else "LICENSE")
            write_license(stored, text)
            if notice_path:
                write_license(stored.parent / "NOTICE", notice_path.read_text(errors="replace"))
        path = item["Path"]
        if path in linked:
            role = "Imported by the application packages."
        elif path in tests_only:
            role = "Imported by tests in this module, not by the application packages."
        else:
            role = "Present in the module graph because a dependency declares it. No package from this module is imported here."
        rows.append({
            "name": path,
            "version": item.get("Version", ""),
            "license": ident,
            "copyrights": copyright_lines(text),
            "stored": str(stored.relative_to(ROOT)) if stored else "",
            "role": role,
        })
    return rows


def package_license(directory):
    meta = directory / "package.json"
    if not meta.is_file():
        return "NOASSERTION", "", []
    data = json.loads(meta.read_text())
    declared = data.get("license") or data.get("licenses") or "NOASSERTION"
    if isinstance(declared, list):
        declared = " OR ".join(str(item.get("type", item)) for item in declared)
    elif isinstance(declared, dict):
        declared = str(declared.get("type", "NOASSERTION"))
    license_file = None
    for candidate in sorted(directory.iterdir()):
        if candidate.is_file() and candidate.name.lower().startswith(("license", "licence")):
            license_file = candidate
            break
    text = license_file.read_text(errors="replace") if license_file else ""
    return str(declared), text, copyright_lines(text)


def npm_production():
    output = run(["npm", "ls", "--omit=dev", "--all", "--json"], ROOT / "web")
    tree = json.loads(output)
    found = {}
    omitted = []

    def walk(node):
        for name, child in (node.get("dependencies") or {}).items():
            version = child.get("version", "")
            found.setdefault(name, version)
            walk(child)

    walk(tree)
    rows = []
    modules = ROOT / "web" / "node_modules"
    for name, version in sorted(found.items()):
        directory = modules / name
        if not (directory / "package.json").is_file():
            matches = list(modules.glob("**/node_modules/" + name + "/package.json"))
            directory = matches[0].parent if matches else directory
        if not (directory / "package.json").is_file():
            omitted.append(name)
            continue
        declared, text, copyrights = package_license(directory)
        slug = name.replace("/", "__")
        stored = ""
        if text:
            path = OUT / "npm" / slug / "LICENSE"
            write_license(path, text)
            stored = str(path.relative_to(ROOT))
        rows.append({
            "name": name,
            "version": version,
            "license": declared,
            "copyrights": copyrights,
            "stored": stored,
        })
    return rows, omitted


def section(title, rows):
    lines = [f"## {title}", ""]
    for row in rows:
        lines.append(f"### {row['name']} {row['version']}")
        lines.append("")
        lines.append(f"- Declared license: `{row['license']}`")
        if row.get("role"):
            lines.append(f"- Use: {row['role']}")
        if row["copyrights"]:
            lines.append("- Copyright lines found in the license file:")
            for line in row["copyrights"]:
                lines.append(f"  - {line}")
        else:
            lines.append("- No copyright line was extracted from a license file.")
        if row["stored"]:
            lines.append(f"- License text: [{row['stored']}]({row['stored']})")
        else:
            lines.append("- License text was not found in the local module or package directory.")
        lines.append("")
    return "\n".join(lines)


def main():
    gosum = ROOT / "go.sum"
    gomod = ROOT / "go.mod"
    before_sum = gosum.read_bytes() if gosum.exists() else None
    before_mod = gomod.read_bytes()
    if OUT.exists():
        shutil.rmtree(OUT)
    try:
        go_rows = go_modules()
        npm_rows, omitted = npm_production()
    finally:
        if before_sum is not None:
            gosum.write_bytes(before_sum)
        gomod.write_bytes(before_mod)
    ambiguous = [row for row in [*go_rows, *npm_rows] if row["license"] in {"NOASSERTION", "MPL-2.0"} or "MPL" in row["license"]]
    body = f"""# Third-party notices

This inventory describes components used to build Aproximity Flow at the revision that contains this file. Aproximity Flow itself is licensed under `AGPL-3.0-only`. See [LICENSE](LICENSE). Third-party components keep their own licenses. Nothing in this file relicenses them under the AGPL.

This is not a legal opinion that every component is compatible with AGPL-3.0-only. The SBOM records package names and versions. It does not replace these notices or the license texts.

## Confirmed in this checkout

License identifiers below are taken from the upstream license file or the package metadata found on this machine. They were not independently certified.

{section("Go modules", go_rows)}
{section("Frontend runtime packages", npm_rows)}
## Build tools that are not shipped in the runtime images

The web development and documentation toolchains (TypeScript, ESLint, Vite, Tailwind, Playwright, MkDocs and their dependencies) are used to build artifacts. They are not copied into the server or runner images as packages. Generated CSS and JavaScript that embed runtime libraries are covered by the frontend runtime section. Tailwind and lightningcss are build-time tools. lightningcss is MPL-2.0. The generated CSS is what the image contains. This notice does not treat that generated CSS as an MPL-covered file, and it does not claim a legal conclusion about the compiler. The documentation theme is pinned in `documentation/requirements.txt` and is not part of the application image.

Optional platform packages that npm did not install on this machine are not copied here. They are selected at install time and keep the license of the package that depends on them. Omitted from this checkout: {", ".join(omitted) if omitted else "none"}.

## Container and operating-system packages

Final images are based on `debian:bookworm-slim` (server) and `alpine:3.25` (runner). The server image installs Debian `ca-certificates`. The runner image installs Alpine `ca-certificates` and `docker-cli`. The build stages use `golang:1.27.5-bookworm` and `node:24-bookworm` and are not the runtime filesystem. PostgreSQL is a separate Compose service (`postgres:18.7`), not a layer of the Flow images. Those distribution licenses stay with the upstream images and packages. This repository does not relicense them.

## Fonts, icons and graphics

No font files are vendored. The web interface uses the operating-system font stack. The documentation site sets `font: false`. Icons in the interface come from `@lucide/vue`. `docs/assets/branding/logo.svg` and `docs/assets/branding/social-preview.png` are graphics stored in this repository. A separate copyright assignment for those files was not found. Product screenshots under `docs/assets/screenshots/` were produced from this application's interface. See [TRADEMARKS.md](TRADEMARKS.md).

The files `docs/design/references/reference-01.png` through `reference-04.png` showed the Woodpecker name and logo. They were removed from the current tree. Copies remain in Git history until the owner authorizes a history rewrite.

## Ambiguous or separately licensed items

"""
    if ambiguous:
        for row in ambiguous:
            role = f" {row['role']}" if row.get("role") else ""
            body += f"- `{row['name']}` {row['version']}: `{row['license']}`.{role}\n"
    else:
        body += "- No MPL or unidentified license was found in the Go module graph or the frontend runtime tree collected here.\n"
    body += """
MPL-2.0, when present in the broader npm lockfile, is a file-level license. Development packages that are not part of the runtime tree are not relicensed and are not all copied into this notice. A package marked `NOASSERTION` needs the upstream license text before it is treated as confirmed.

## Owner confirmation still required

- Copyright in Aproximity Flow contributions has not been assigned to a single holder in this repository. Git author names are not that assignment.
- The Debian maintainer field uses `noreply@aproximity.dev`. Confirm that this mailbox is appropriate before the first public package.
- Rights in the logo, social preview and historical screenshots are not documented beyond their presence in this repository.
"""
    NOTICES.write_text(body)
    print(f"Wrote {NOTICES} and {len(list(OUT.rglob('*')))} license files")


if __name__ == "__main__":
    os.chdir(ROOT)
    main()
