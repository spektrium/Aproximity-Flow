"""Turn reviewed vulnerability exceptions into a Trivy ignore file."""
import datetime
import json
import sys
from pathlib import Path

source = Path(sys.argv[1] if len(sys.argv) > 1 else "security/vulnerability-exceptions.json")
destination = Path(sys.argv[2] if len(sys.argv) > 2 else "dist/trivy.ignore")
document = json.loads(source.read_text())
today = datetime.date.today()
lines = []
for item in document.get("exceptions", []):
    for field in ("id", "reason", "expires", "accepted_by"):
        if not str(item.get(field, "")).strip():
            raise SystemExit(f"vulnerability exception is missing {field}")
    expires = datetime.date.fromisoformat(item["expires"])
    if expires < today:
        raise SystemExit(f'{item["id"]} exception expired on {item["expires"]}')
    lines.append(f'{item["id"]} exp:{item["expires"]}')
destination.parent.mkdir(parents=True, exist_ok=True)
destination.write_text("\n".join(lines) + ("\n" if lines else ""))
print(f"vulnerability exceptions accepted: {len(lines)}")
