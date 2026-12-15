"""Stage the reviewable portal and collect complete pipeline examples."""
import argparse
import re
from pathlib import Path
from urllib.parse import quote, unquote, urlsplit

import yaml

import reference

ROOT = Path(__file__).resolve().parents[2]
DOCS = ROOT / "docs"
REPO_URL = "https://github.com/spektrium/Aproximity-Flow"
RECIPE = re.compile(r"^\{\{ recipe: (examples/[a-zA-Z0-9_./-]+\.ya?ml) \}\}$", re.M)
LINK = re.compile(r"(!?\[[^\]\n]+\]\()([^()\s]+)(?=[\s)])")
FENCE = re.compile(r"^(?P<indent> *)```ya?ml[^\n]*\n(?P<body>.*?)^(?P=indent)``` *$", re.M | re.S)


class PipelineLoader(yaml.SafeLoader):
    pass


# Flow follows YAML 1.2 for keys such as on and off.
PipelineLoader.yaml_implicit_resolvers = {
    key: [(tag, pattern) for tag, pattern in rules if tag != "tag:yaml.org,2002:bool"]
    for key, rules in yaml.SafeLoader.yaml_implicit_resolvers.items()
}
PipelineLoader.add_implicit_resolver("tag:yaml.org,2002:bool", re.compile(r"^(true|false)$", re.I), list("tTfF"))


def nav_pages(entries):
    for entry in entries:
        for value in entry.values():
            if isinstance(value, str):
                yield value
            else:
                yield from nav_pages(value)


def rewrite_links(markdown, source, published, revision):
    def rewrite(match):
        prefix, link = match.groups()
        parsed = urlsplit(link)
        if parsed.scheme or not parsed.path or parsed.path.startswith("/"):
            return match.group()
        target = (source.parent / unquote(parsed.path)).resolve()
        if target in published:
            return match.group()
        if not target.is_relative_to(ROOT) or not target.exists():
            return match.group()  # Strict MkDocs reports an unresolved relative destination.
        if prefix.startswith("!"):
            raise ValueError(f"{source.relative_to(ROOT)} embeds an asset outside the publication list: {link}")
        kind = "tree" if target.is_dir() else "blob"
        anchor = "#" + parsed.fragment if parsed.fragment else ""
        return f"{prefix}{REPO_URL}/{kind}/{quote(revision, safe='')}/{quote(str(target.relative_to(ROOT)))}{anchor}"

    result = []
    fence = None
    for line in markdown.splitlines(keepends=True):
        marker = re.match(r"^\s*(`{3,}|~{3,})", line)
        if marker:
            symbol = marker.group(1)
            if fence is None:
                fence = symbol
            elif symbol[0] == fence[0] and len(symbol) >= len(fence):
                fence = None
            result.append(line)
        else:
            result.append(LINK.sub(rewrite, line) if fence is None else line)
    return "".join(result)


def extract_examples(markdown, page, examples):
    for serial, match in enumerate(FENCE.finditer(markdown), start=1):
        content = match["body"]
        if match["indent"]:
            from textwrap import dedent
            content = dedent(content)
        if not re.search(r"^jobs\s*:", content, re.M):
            continue
        try:
            item = yaml.load(content, Loader=PipelineLoader)
        except yaml.YAMLError as exc:
            raise ValueError(f"{page}: invalid YAML example {serial}") from exc
        if not isinstance(item, dict) or not isinstance(item.get("jobs"), dict):
            continue
        # A labelled fragment can illustrate fields without a complete runnable document.
        if match.group(0).splitlines()[0].endswith(" fragment"):
            continue
        name = f"{page.removesuffix('.md').replace('/', '__')}-{serial}.yaml"
        (examples / name).write_text(content)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--work", type=Path, required=True)
    parser.add_argument("--source-ref", default="main")
    parser.add_argument("--release", default="")
    args = parser.parse_args()
    if not re.fullmatch(r"[a-zA-Z0-9._/-]+", args.source_ref):
        parser.error("invalid source revision")
    if args.release and not re.fullmatch(r"\d+\.\d+\.\d+", args.release):
        parser.error("release must be a released X.Y.Z")
    staging = args.work.resolve()
    staging.mkdir(parents=True, exist_ok=True)
    if any(staging.iterdir()):
        parser.error("choose an empty staging directory")
    config = yaml.safe_load((ROOT / "mkdocs.yml").read_text())
    pages = list(nav_pages(config["nav"]))
    if len(set(pages)) != len(pages):
        raise SystemExit("navigation contains duplicate pages")
    generated = {
        "reference/pipeline-keys.md": reference.pipeline(ROOT),
        "reference/environment.md": reference.environment(ROOT),
        "reference/api-operations.md": reference.api(ROOT),
    }
    assets = list(config.get("extra_css", []))
    assets.append("assets/branding/logo.svg")
    assets.extend("assets/screenshots/" + name for name in re.findall(
        r"\.\./assets/screenshots/([a-z0-9-]+\.png)", (DOCS / "portal/tour.md").read_text()))
    if any(page.startswith(("internal/", "audit/")) for page in pages):
        raise ValueError("internal pages are excluded from the portal")
    published = {(DOCS / page).resolve() for page in [*pages, *assets]}
    if not all(path.is_relative_to(DOCS) for path in published):
        raise SystemExit("all publication paths must stay inside docs/")
    content_dir = staging / "content"
    examples = staging / "examples"
    examples.mkdir()
    for page in pages:
        source = DOCS / page
        markdown = source.read_text()
        if page in generated and markdown != generated[page]:
            raise ValueError(f"{page}: run python scripts/docs/reference.py")

        def inject(match):
            example = (ROOT / match[1]).resolve()
            if not example.is_relative_to(ROOT / "examples") or not example.is_file():
                raise ValueError(f"invalid recipe: {match[1]}")
            return "```yaml\n" + example.read_text().rstrip() + "\n```"

        markdown = RECIPE.sub(inject, markdown)
        if not re.search(r"^# \S", markdown, re.M) or not markdown.endswith("\n"):
            raise ValueError(f"{page}: needs an H1 and a final newline")
        markdown = rewrite_links(markdown, source, published, args.source_ref)
        extract_examples(markdown, page, examples)
        destination = content_dir / page
        destination.parent.mkdir(parents=True, exist_ok=True)
        destination.write_text(markdown)
    for asset in assets:
        destination = content_dir / asset
        destination.parent.mkdir(parents=True, exist_ok=True)
        destination.write_bytes((DOCS / asset).read_bytes())
    config["docs_dir"] = str(content_dir)
    config["site_dir"] = str(staging / "site")
    config["theme"]["custom_dir"] = str(ROOT / config["theme"]["custom_dir"])
    config["extra"]["docs_version"] = f"Документация {args.release}" if args.release else "Предпросмотр документации"
    (staging / "mkdocs.yml").write_text(yaml.safe_dump(config, allow_unicode=True, sort_keys=False))
    print(f"Prepared {len(pages)} pages and {len(list(examples.glob('*.yaml')))} full YAML examples")


if __name__ == "__main__":
    main()
