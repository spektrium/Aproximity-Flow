"""Mount the verified portal below the GitHub project path, without symlinks."""
import re
import shutil
import sys
from pathlib import Path

from links import validate

source, target = map(Path, sys.argv[1:])
target = target.resolve()
if target.name != "Aproximity-Flow":
    raise ValueError("expected project path")
shutil.copytree(source, target)
for file in target.rglob("*.html"):
    html = re.sub(r'((?:href|src|url)=["\']?)/(?!/)', r'\1/Aproximity-Flow/', file.read_text())
    if file == target / "index.html":
        html = html.replace("/Aproximity-Flow/stable/", "/Aproximity-Flow/preview/")
    file.write_text(html)
validate(target.parent)
