# Contributing to Aproximity Flow

Search existing issues first. Use a bug report for reproducible behavior, a feature request for a use case and alternatives, or a documentation report for missing steps. Follow [SECURITY.md](SECURITY.md) for sensitive reports.

Start from main and follow the [build guide](docs/development/local-build.md). Run `make web-install`, `make check build`, `sh scripts/ci/validate-config.sh` and [strict docs checks](docs/portal/contributing.md). Use a disposable database for integration tests. Run affected Playwright projects against a real server. Never attach credentials, state, plans or unreviewed traces.

Keep changes focused. Link the issue, explain the behavior, include regression tests and update documentation and changelog. For UI changes include synthetic screenshots in both themes and check keyboard access and English/Russian labels. Request maintainer review and resolve required checks before merge.

- Document authorization, scope, trust boundaries, audit and failure paths for security-sensitive changes.
- Add a numbered migration with upgrade and recovery tests. Discuss destructive changes before implementation.
- For pipeline syntax update the versioned specification, compiler, examples and compatibility tests. Regenerate references with `python scripts/docs/reference.py`.
- For protocol or ABI changes document negotiation, older-worker behavior and the upgrade order in an ADR. Update OpenAPI and run `make web-api` when HTTP contracts change.

Only submit work you have rights to contribute. Preserve third-party notices. Contributions are licensed under [AGPL-3.0-only](LICENSE), the same license as the project. Do not add extra limits on commercial use.
