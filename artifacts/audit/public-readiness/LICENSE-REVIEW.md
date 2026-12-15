# License review

## Current result

The owner selected **AGPL-3.0-only**. `AGPL-3.0-or-later` is not used.

`LICENSE` is the unmodified GNU text from <https://www.gnu.org/licenses/agpl-3.0.txt>. SHA256 `0d96a4ff68ad6d4b6f1f30f713b18d5184912ba8dd389f86aa7710db079abcb0`. `scripts/licenses/check.sh` checks that hash and the SPDX identifier in the project metadata. The Free Software Foundation copyright inside the license file is the copyright of the license document, not a claim that the Foundation holds the program.

No copyright holder was invented. `packaging/debian/copyright` says the contributors have not assigned copyright to one holder and that Git author names are not that assignment. The maintainer field remains `Aproximity Flow <noreply@aproximity.dev>`. Confirm that mailbox before the first public Debian package.

Corresponding source for a release is `aproximity-flow-<version>-source.tar.gz`, produced by `git archive` of the tagged commit, plus the build scripts in that archive. Images and the Debian package carry `LICENSE` and `THIRD_PARTY_NOTICES.md`. A modified server that people use over a network must offer the source of that modified version. The binary records the upstream source URL. `AFLOW_SOURCE_URL` overrides it. The sign-in page and System status show the link. Empty means the build-time URL. The setting accepts only https URLs without userinfo, query or fragment.

Third-party licenses are not replaced by the AGPL. The inventory is [THIRD_PARTY_NOTICES.md](../../../THIRD_PARTY_NOTICES.md) and `THIRD_PARTY_LICENSES/`. It is not a statement that every component is compatible.

### What the inventory shows

- Go modules imported by the application packages, imported only by tests, or present only because a dependency's module file names them. `github.com/go-sql-driver/mysql` is MPL-2.0 and is not imported by this repository. It is in the module graph through another module's requirements.
- Frontend packages installed from the production tree of `web/package.json`. `vue-router` depends on `vite`, which depends on `lightningcss` (MPL-2.0). Those packages are used while building the frontend. They are not copied into the runtime image as packages. This review does not decide whether generated CSS is an MPL-covered work.
- Optional platform packages that were not installed on the review machine are named and not given a guessed license file.
- Base images remain Debian and Alpine packages under their own licenses. No font files are vendored. Icons come from `@lucide/vue` (ISC).

### Still an owner decision

- Rights to license the program's own contributions under AGPL-3.0-only, including employer or contractor claims. Git history is not an assignment.
- `noreply@aproximity.dev` as the Debian maintainer contact.
- Rights in `docs/assets/branding/logo.svg`, `docs/assets/branding/social-preview.png` and the screenshots under `docs/assets/screenshots/`.
- Historical copies of `docs/design/references/reference-01.png` through `reference-04.png`. Those files showed another product's name and logo. They are deleted from the current tree and remain in older commits.

No compatibility opinion is given for the MPL packages or for any component whose license file was not read.

## Previous record

The earlier review said not to apply AGPL until the owner chose only versus or-later, and it recorded UNLICENSED metadata. That choice is now only, and the metadata in this tree says AGPL-3.0-only. The rights questions above replace the old "license not selected" blocker. They do not replace a rights clearance.
