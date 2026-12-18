# Reproducibility

Host: linux x86_64. Go 1.27.5. `dpkg-deb` from the system. No Docker.

The git HEAD at build time was `3cde8f8b6c8cc19c1048b41b751a2027fd1e0432`. The tree contained this branch's uncommitted Go changes, including `flow version`. `SOURCE_DATE_EPOCH` was that commit's `%ct` (`1797537968`, `CREATED=2026-12-17T20:06:08Z`). Version `0.3.5-rc.1` is the rehearsal candidate, not a tag and not a published release.

## Debian packages

Command, run twice with a clean `dist/release/binaries` and `dist/release/deb` between them:

```sh
make deb VERSION=0.3.5-rc.1 CHANNEL=testing REVISION=3cde8f8b6c8cc19c1048b41b751a2027fd1e0432 CREATED=2026-12-17T20:06:08Z
```

`cmp` of the two amd64 debs and the two arm64 debs was identical.

| File | sha256 |
|---|---|
| `aproximity-runner_0.3.5-rc.1_amd64.deb` | `a8638d2ff6e8934870fb4044b85b809547655c1d7eca605890426831325ed445` |
| `aproximity-runner_0.3.5-rc.1_arm64.deb` | `058ed93b271638d99fa6d78fced521bd91dc1885821fa14499534e766bbbb481` |

Result: PASS for these two package builds on this machine. This is not a rebuild from the historical tag trees, and it is not an OCI rebuild.

`file` on the second build's binaries: amd64 ELF x86-64 and arm64 ELF aarch64, both statically linked and stripped. The arm64 binary was not executed.

## CLI archive

Two `tar` invocations of the linux/amd64 `flow` binary plus `LICENSE` and `THIRD_PARTY_NOTICES.md`, using `--mtime=@$SOURCE_DATE_EPOCH --owner=0 --group=0 --numeric-owner --sort=name`, compared equal. sha256 `d6b7bffabdfd3e8730ba60d8ac71edbbf2c2510a97de19ed1879b9708a83eebf`. Result: PASS for that archive pair.

The extracted binary printed `0.3.5-rc.1` for `version` and `--version`. `version --json` included version, revision `3cde8f8b6c8cc19c1048b41b751a2027fd1e0432`, channel `testing`, created `2026-12-17T20:06:08Z`, and the source URL.

## Not reproducible here

Buildx provenance includes invocation metadata. A second image build can change the index digest even when the platform image digests match. That comparison was NOT RUN. Recovery must reuse the original verified artifact and stop when the digest differs. The publisher does not overwrite a version tag to hide that difference.
