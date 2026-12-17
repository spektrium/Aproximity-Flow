"""Fail closed unless every release dependency finished successfully."""
import json
import os
import sys

CHECKS = ("validate", "checks", "docs", "build")


def main():
    results = {name: os.environ.get(name.upper(), "") for name in CHECKS}
    blocked = {name: result for name, result in results.items() if result != "success"}
    payload = {"schema": 1, "results": results}
    destination = os.environ.get("QUALITY_GATE_OUT", "quality-gate.json")
    with open(destination, "w", encoding="utf-8") as handle:
        json.dump(payload, handle, indent=2)
        handle.write("\n")
    if blocked:
        print(f"quality gate blocked: {blocked}", file=sys.stderr)
        return 1
    print(f"quality gate passed: {destination}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
