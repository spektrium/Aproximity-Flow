# Historical release recovery

Do not publish, delete, or move `v0.3.3` or `v0.3.5` from this pull request. Binaries built from this branch are not the binaries of those tags.

## v0.3.5

| Fact | Value |
|---|---|
| Tag | lightweight `v0.3.5` |
| Commit | `3cde8f8b6c8cc19c1048b41b751a2027fd1e0432` |
| Release | published, 0 assets |
| Schema on that commit | 31 |
| Changelog on that commit | still starts at `## 0.3.2` |
| Workflow | [run 50146282322](https://github.com/spektrium/Aproximity-Flow/actions/runs/50146282322), `startup_failure`, 0 jobs |

The tagged workflow cannot be rerun into a successful release without a code change on that commit. The permission fix and the changelog heading live on this branch, which is a new commit. A rebuild from this branch would be a different source. Attaching it to `v0.3.5` would mislabel the artifact. The published release is also immutable to the new publisher: it refuses to add assets.

Recommendation: leave `v0.3.5` source-only. The next number is an owner decision via `scripts/github/prepare-changelog.sh`.

## v0.3.3

| Fact | Value |
|---|---|
| Tag | lightweight `v0.3.3` |
| Commit | `d4187ea1851e52f198fc70ecd05f7e678a4a681c` |
| Release | published, 0 assets |
| Schema on that commit | 30, last migration `00030_system_context.sql` |
| Changelog on that commit | starts at `## 0.3.2` |
| Workflow | [run 49572916311](https://github.com/spektrium/Aproximity-Flow/actions/runs/49572916311), `startup_failure`, 0 jobs |
| Files | the release workflow and `docs.yml` deploy permissions exist and show the same mismatch |

A correct historical build has to check out `d4187ea` unchanged, fix nothing in the product, and still would fail `version.sh` because the changelog does not say 0.3.3. Building current main and calling it 0.3.3 would also ship schema 31 as if it were schema 30.

There is no published `.deb` to use as an upgrade baseline. This session did not rebuild `d4187ea`.

Recommendation: leave `v0.3.3` source-only unless the owner explicitly approves a separate recovery that checks out that commit, records the changelog mismatch, and publishes under a new version or replaces the GitHub Release only after a written decision. This pull request does not do that. `v0.3.4` was never tagged. `v0.2.0`, `v0.3.0`, and `v0.3.1` also have zero assets and were not rebuilt.
