"""Reject high-signal credential and contact details in generated HTML."""
import argparse
import ipaddress
import re
from html.parser import HTMLParser
from pathlib import Path


class VisibleText(HTMLParser):
    def __init__(self):
        super().__init__()
        self.chunks = []

    def handle_data(self, text):
        self.chunks.append(text)


SECRET = re.compile(
    r"-----BEGIN (?:OPENSSH |RSA |EC |DSA )?PRIVATE KEY-----|"
    r"\b(?:ghp_|github_pat_|gho_|xox[baprs]-)[A-Za-z0-9_-]{20,}|\bAKIA[A-Z0-9]{16}\b"
)
EMAIL = re.compile(r"[\w.+-]+@([\w-]+(?:\.[\w-]+)+)")
EMBEDDED_PASSWORD = re.compile(r"https?://[^/\s:'\"]+:[^/\s'\"]+@", re.I)


def scan(root):
    findings = []
    for path in sorted(root.rglob("*")):
        if path.suffix not in (".html", ".json"):
            continue
        raw = path.read_text()
        if path.suffix == ".html":
            page = VisibleText()
            page.feed(raw)
            text = "\n".join(page.chunks)
        else:
            text = raw
        result = set()
        if SECRET.search(text):
            result.add("credential marker")
        if EMBEDDED_PASSWORD.search(text):
            result.add("HTTP URL with credentials")
        for host in EMAIL.findall(text):
            host = host.lower()
            if host not in ("example.com", "example.org", "example.net") and not host.endswith(
                (".example", ".test", ".invalid", ".localhost", ".example.com", ".example.org", ".example.net")
            ) and not re.fullmatch(r"\d+(?:\.\d+)+", host):
                result.add("email outside example domains")
        for value in re.findall(r"(?<![\d.])(?:\d{1,3}\.){3}\d{1,3}(?![\d.])", text):
            try:
                ip = ipaddress.IPv4Address(value)
            except ValueError:
                continue
            if any(ip in net for net in PRIVATE):
                result.add("private IPv4 address")
        if result:
            findings.append(f"{path.relative_to(root)}: {', '.join(sorted(result))}")
    if findings:
        raise SystemExit("\n".join(findings))
    print("Portal credential, contact and private IPv4 checks passed")


PRIVATE = tuple(ipaddress.IPv4Network(prefix) for prefix in ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"))
if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("site", type=Path)
    scan(cli.parse_args().site)
