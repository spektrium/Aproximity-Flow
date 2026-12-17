# Root cause: release startup_failure

## Evidence

| Run | Workflow | Event | Head | Conclusion | Jobs |
|---|---|---|---|---|---|
| [50146282322](https://github.com/spektrium/Aproximity-Flow/actions/runs/50146282322) | release | tag push `v0.3.5` | `3cde8f8b6c8cc19c1048b41b751a2027fd1e0432` | `startup_failure` | `total_count` 0 |
| [49572916311](https://github.com/spektrium/Aproximity-Flow/actions/runs/49572916311) | release | tag push `v0.3.3` | `d4187ea1851e52f198fc70ecd05f7e678a4a681c` | `startup_failure` | `total_count` 0 |
| [50145948428](https://github.com/spektrium/Aproximity-Flow/actions/runs/50145948428) | ci | push main | same as `v0.3.5` | `success` | not the release failure |
| [50145948080](https://github.com/spektrium/Aproximity-Flow/actions/runs/50145948080) | documentation | push main | same as `v0.3.5` | `success` | not the release failure |

Job totals were read with `gh api repos/spektrium/Aproximity-Flow/actions/runs/<id>/jobs`. Both release runs completed with zero jobs, so no step log exists.

## Cause

At both tagged commits, `.github/workflows/release.yml` sets top-level `permissions: contents: read` and calls `.github/workflows/docs.yml`. That called workflow has a deploy job with `pages: write` and `id-token: write`. GitHub evaluates the called workflow's maximum permissions when the caller starts, including a job whose `if` would skip it. The caller does not grant `pages` or `id-token`, so the run dies with `startup_failure` before any job is created.

`weekly.yml` calls the same `docs.yml` and would fail the same way on its next schedule. The documentation workflow's own push to main succeeded because that workflow file granted itself the Pages permissions.

## Second defect, not reached

Both tagged trees start `CHANGELOG.md` at `## 0.3.2`. `scripts/github/version.sh` requires the tag's base version to match that heading. After the permission fix, a replay of `v0.3.3` or `v0.3.5` on the tagged tree would still fail version validation. This pull request updates the changelog on the branch. It does not move either tag, so the tagged trees stay unchanged.

## Other defects confirmed in the previous implementation

- Publication tagged `sha-$GITHUB_SHA`. A later version built from the same commit, including RC then stable, would conflict on that tag.
- OCI build set provenance and SBOM off.
- ARM smoke checked `version` under QEMU. That is not systemd or native arm64 acceptance.
- No previous public `.deb` exists, so an upgrade from a published package cannot be executed.
- Required-check text listed `go`, `web`, `browser`, `images`, and `documentation / verify`. It did not list `security` or a workflow-validation job.
- No tag-protection ruleset is applied by this change. Settings were not modified.
- `flow` had no `version` command.
- README and the Russian overview still described `v0.3.1` / preview `0.3.2`.
- Release artifacts were retained for five days.
- `gh release upload --clobber` could replace bytes. The new publisher refuses an existing asset and refuses to add files to an already published release.
- One concurrency group `ghcr-publication` could cancel a queued publication of a different version. GitHub cancels the previously pending run in a group even when `cancel-in-progress` is false.
- Anonymous `GET` of `https://ghcr.io/v2/spektrium/aproximity-flow/{server,runner,docs}/tags/list` returned HTTP 401 `authentication required` on 2026-12-17. Public installation is not confirmed.
