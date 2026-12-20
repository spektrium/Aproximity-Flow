"""Reject reusable-workflow permission mismatches before GitHub startup_failure."""
import sys
from pathlib import Path

import yaml

SCOPES = (
    "actions", "attestations", "checks", "contents", "deployments", "discussions",
    "id-token", "issues", "packages", "pages", "pull-requests", "repository-projects",
    "security-events", "statuses",
)
RANK = {"none": 0, "read": 1, "write": 2}
ROOT = Path(__file__).resolve().parents[2]
WORKFLOWS = ROOT / ".github" / "workflows"


def load(path):
    text = path.read_text()
    if "pull_request_target" in text:
        raise SystemExit(f"{path.name} uses pull_request_target")
    if "continue-on-error:" in text:
        raise SystemExit(f"{path.name} uses continue-on-error")
    document = yaml.safe_load(text)
    if not isinstance(document, dict) or not isinstance(document.get("permissions"), dict):
        raise SystemExit(f"{path.name} needs explicit top-level permissions")
    return document


def normalize(raw):
    if raw is None:
        return {}
    if not isinstance(raw, dict):
        raise SystemExit(f"unsupported permissions value: {raw!r}")
    result = {}
    for key, value in raw.items():
        if key not in SCOPES or value not in RANK:
            raise SystemExit(f"unsupported permission {key}: {value}")
        result[key] = value
    return result


def granted(workflow, job):
    raw = job.get("permissions", workflow.get("permissions"))
    return normalize(raw)


def maximum(path, seen):
    if path in seen:
        raise SystemExit(f"workflow cycle at {path.name}")
    document = load(path)
    ceiling = normalize(document.get("permissions"))
    for job in (document.get("jobs") or {}).values():
        if not isinstance(job, dict):
            continue
        ceiling = merge(ceiling, granted(document, job))
        uses = job.get("uses")
        if isinstance(uses, str) and uses.startswith("./.github/workflows/"):
            ceiling = merge(ceiling, maximum(ROOT / uses[2:], seen | {path}))
    return ceiling


def merge(left, right):
    out = dict(left)
    for key, value in right.items():
        if RANK[value] > RANK.get(out.get(key, "none"), 0):
            out[key] = value
    return out


def covers(have, need):
    missing = []
    for key, value in need.items():
        if RANK[value] > RANK.get(have.get(key, "none"), 0):
            missing.append(f"{key}: {value}")
    return missing


def pinned_actions(path):
    for line_number, line in enumerate(path.read_text().splitlines(), 1):
        if "uses:" not in line:
            continue
        uses = line.split("uses:", 1)[1].strip().split("#", 1)[0].strip()
        if uses.startswith("./") or uses.startswith("docker://"):
            continue
        ref = uses.rsplit("@", 1)[-1]
        if len(ref) != 40 or any(character not in "0123456789abcdef" for character in ref):
            raise SystemExit(f"{path.name}:{line_number} action is not pinned to a commit: {uses}")


def checkouts_disable_credentials(document, name):
    for job_name, job in (document.get("jobs") or {}).items():
        for step in job.get("steps") or []:
            uses = str(step.get("uses") or "")
            if uses.startswith("actions/checkout@"):
                if (step.get("with") or {}).get("persist-credentials") is not False:
                    raise SystemExit(f"{name} job {job_name} persists checkout credentials")


def main():
    documents = {path.name: load(path) for path in sorted(WORKFLOWS.glob("*.yml"))}
    for path in sorted(WORKFLOWS.glob("*.yml")):
        pinned_actions(path)
    for name, document in documents.items():
        checkouts_disable_credentials(document, name)
        for job_name, job in (document.get("jobs") or {}).items():
            uses = job.get("uses")
            if not isinstance(uses, str) or not uses.startswith("./.github/workflows/"):
                continue
            need = maximum(ROOT / uses[2:], set())
            missing = covers(granted(document, job), need)
            if missing:
                raise SystemExit(
                    f"{name} job {job_name} calls {uses} without permission for {', '.join(missing)}"
                )
    release = documents["release.yml"]
    publish = release["jobs"]["publish"]
    publish_permissions = normalize(publish.get("permissions"))
    for scope in ("contents", "packages", "id-token", "attestations"):
        if publish_permissions.get(scope) != "write":
            raise SystemExit(f"publish job is missing {scope}: write")
    if "github.repository == 'spektrium/Aproximity-Flow'" not in Path(WORKFLOWS / "release.yml").read_text():
        raise SystemExit("release workflow does not pin the upstream repository")
    concurrency = publish.get("concurrency") or {}
    if concurrency.get("cancel-in-progress") is not False:
        raise SystemExit("publish concurrency can cancel a queued release")
    group = str(concurrency.get("group"))
    if group != "release-alias-promotion" and "github.ref" not in group:
        raise SystemExit("publish jobs share one concurrency group and GitHub cancels the pending run")
    package = documents["package.yml"]
    retention = package["jobs"]["build"]["steps"][-1]["with"]["retention-days"]
    if retention < 30:
        raise SystemExit(f"verified release retention is {retention}, want at least 30")
    docs = Path(WORKFLOWS / "docs.yml").read_text()
    if "pages: write" in docs or "id-token: write" in docs:
        raise SystemExit("documentation verification still requests Pages deployment permissions")
    pages = documents["pages.yml"]
    trigger = pages.get("on", pages.get(True)) or {}
    if "push" not in trigger:
        raise SystemExit("pages workflow does not deploy on main")
    print("workflow graph checks passed")


if __name__ == "__main__":
    sys.exit(main())
