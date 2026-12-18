# Baseline

Recorded before this change, after `git fetch origin main`.

| Item | Value |
|---|---|
| Repository | `spektrium/Aproximity-Flow` |
| `origin/main` | `3cde8f8b6c8cc19c1048b41b751a2027fd1e0432` |
| Working branch | `feature/production-release-pipeline` |
| Tags | `v0.2.0`, `v0.3.0`, `v0.3.1`, `v0.3.3`, `v0.3.5` |
| `v0.3.3` | `d4187ea1851e52f198fc70ecd05f7e678a4a681c`, lightweight, PR #73 |
| `v0.3.5` | `3cde8f8b6c8cc19c1048b41b751a2027fd1e0432`, lightweight, same commit as main, PR #83 |
| GitHub Releases | five published releases, each with zero assets |
| License | AGPL-3.0-only |
| Schema on main / `v0.3.5` | 31 (`migrations/00031_hierarchy.sql`) |
| Schema on `v0.3.3` | 30 (last migration `00030_system_context.sql`) |
| Runner protocol | `ProtocolVersion=1`, `CurrentProtocolVersion=2` |
| Module ABI max | 3 (`engine.ModuleABIMax`) |
| Host used for local checks | linux x86_64, Go 1.27.5, Python 3.12, dpkg-deb present |
| Not installed here | Docker, skopeo, syft, systemd (`/run/systemd/system` absent) |

The preliminary audit's schema 31 is the current main value. It is not the schema of `v0.3.3`. No product schema, runner protocol, Module ABI, pipeline syntax, or authorization model was changed. `ModuleABIMax` is the existing constant 3, now named so the release manifest reads it from `internal/engine/runners.go`.

This change does not create tags, releases, or production images, and it does not change repository settings.
