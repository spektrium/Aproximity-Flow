"""Validate targets and HTML anchors inside the assembled versioned site."""
import argparse
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import unquote, urlsplit


class Page(HTMLParser):
    def __init__(self, path):
        super().__init__()
        self.urls = []
        self.anchors = set()
        self.feed(path.read_text())

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if "id" in attrs:
            self.anchors.add(attrs["id"])
        if tag == "a" and "name" in attrs:
            self.anchors.add(attrs["name"])
        for attr in ("href", "src"):
            if attrs.get(attr):
                self.urls.append(attrs[attr])


def validate(root):
    pages = {file: Page(file) for file in sorted(root.rglob("*.html"))}
    failures = []
    for file, page in pages.items():
        for url in page.urls:
            parsed = urlsplit(url)
            if parsed.scheme or parsed.netloc:
                continue
            path = unquote(parsed.path)
            target = ((root / path.lstrip("/")) if path.startswith("/") else
                      (file.parent / path) if path else file).resolve()
            if target.is_dir():
                target /= "index.html"
            if not target.is_relative_to(root) or not target.is_file():
                failures.append(f"{file.relative_to(root)}: {url} — missing target")
            elif parsed.fragment and target in pages and unquote(parsed.fragment) not in pages[target].anchors:
                failures.append(f"{file.relative_to(root)}: {url} — missing HTML anchor")
    if failures:
        raise SystemExit("\n".join(failures))
    print(f"Checked links and anchors in {len(pages)} HTML pages")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("site", type=Path)
    validate(parser.parse_args().site.resolve())
