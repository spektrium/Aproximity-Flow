"""Bundle one checked snapshot and any explicitly supplied released archives."""
import argparse
import re
import shutil
from pathlib import Path

RELEASE = re.compile(r"\d+\.\d+\.\d+")
INDEX = """<!doctype html>
<html lang="ru"><head><meta charset="utf-8"><meta name="viewport"
content="width=device-width, initial-scale=1"><title>Версии · Aproximity Flow</title>
<link rel="stylesheet" href="/version-list.css"></head>
<body><main><h1>Версии документации</h1>{body}</main></body></html>
"""


def assemble(site, output, release, archives):
    if release and not RELEASE.fullmatch(release):
        raise ValueError("use X.Y.Z for a release")
    output.mkdir(parents=True, exist_ok=True)
    if any(output.iterdir()):
        raise ValueError("choose an empty site directory")
    versions = []
    if archives.is_dir():
        for item in sorted(archives.iterdir()):
            if item.name.startswith("."):
                continue
            if (not RELEASE.fullmatch(item.name) or item.is_symlink() or not (item / "index.html").is_file()
                    or any(p.is_symlink() for p in item.rglob("*"))):
                raise ValueError(f"invalid reviewed archive: {item}")
            if item.name == release:
                raise ValueError(f"current release also supplied as archive: {release}")
            shutil.copytree(item, output / item.name)
            versions.append(item.name)
    shutil.copytree(site, output / (release or "preview"))
    shutil.copyfile(site / "404.html", output / "404.html")
    if release:
        versions.append(release)
    versions.sort(key=lambda version: tuple(map(int, version.split("."))), reverse=True)
    pointer = archives.parent / "stable"
    if not pointer.is_file():
        raise ValueError("documentation/stable must name the published stable documentation")
    stable = pointer.read_text().strip()
    if not RELEASE.fullmatch(stable) or stable not in versions:
        raise ValueError(f"published stable {stable!r} is not in this site")
    if stable:
        (output / "stable").symlink_to(stable, target_is_directory=True)
    selected = "stable" if stable else "preview"
    (output / "index.html").write_text(
        f'<!doctype html><html lang="ru"><meta charset="utf-8"><meta http-equiv="refresh" content="0; url=/{selected}/">'
        f'<title>Aproximity Flow</title><a href="/{selected}/">Открыть документацию</a></html>\n'
    )
    versions_dir = output / "versions"
    versions_dir.mkdir()
    entries = [f'<li><a href="/{v}/">Версия {v}</a></li>' for v in versions]
    if stable:
        entries.insert(0, f'<li><a href="/stable/">Стабильная версия · {stable}</a></li>')
    if not release:
        entries.append('<li><a href="/preview/">Предпросмотр</a></li>')
    (versions_dir / "index.html").write_text(INDEX.format(body="<ul>" + "\n".join(entries) + "</ul>"))
    (output / "version-list.css").write_text(
        "body{font-family:system-ui,sans-serif;line-height:1.55;background:#f8f6fc;color:#241934}"
        "main{max-width:42rem;margin:10vh auto;padding:1.5rem}"
        "li{margin:.65rem 0}a{color:#5633b0;text-underline-offset:.18em}"
        "a:focus-visible{outline:2px solid currentColor;outline-offset:3px}\n"
    )
    print(f"Bundled portal. Default: {selected}. Releases: {', '.join(versions) or 'none'}")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--site", type=Path, required=True)
    cli.add_argument("--output", type=Path, required=True)
    cli.add_argument("--archives", type=Path, default=Path("documentation/archives"))
    cli.add_argument("--release", default="")
    args = cli.parse_args()
    assemble(args.site, args.output, args.release, args.archives)
