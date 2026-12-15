# Names and visual identity

The software license and the product name are separate.

[AGPL-3.0-only](LICENSE) covers the program. It allows use, modification and distribution, including commercial use, under the license terms. It does not grant a trademark or a right to present a modified build as an official release. These naming rules do not add a restriction that the license does not already allow for the code itself.

## Name

The product name is Aproximity Flow. No trademark registration is claimed in this repository. Do not state that the name is a registered mark unless the owner publishes a registration.

Use the name to identify this project and to describe compatibility accurately. An unofficial build, fork or package may say that it is based on Aproximity Flow. It must also state that it is unofficial and name who published it.

## Official releases

An official release is a Git tag, GitHub Release or container image published from `spektrium/Aproximity-Flow` by its maintainers. The image names are:

```text
ghcr.io/spektrium/aproximity-flow/server
ghcr.io/spektrium/aproximity-flow/runner
```

Those names are the upstream distribution channel. A fork must not publish images under `ghcr.io/spektrium/aproximity-flow/`. The release tooling refuses to publish from a different repository.

## Unofficial builds

Give a fork or repackaged build its own image names and package names. Say which upstream revision it started from and what changed. Do not copy the social preview or the logo into a context that implies the build is official. Do not imply sponsorship or endorsement.

## Graphics in this repository

`docs/assets/branding/logo.svg` and `docs/assets/branding/social-preview.png` identify this project. A separate written assignment of copyright in those files was not found beyond their presence in the repository. Screenshots under `docs/assets/screenshots/` show this application's interface.

The files `docs/design/references/reference-01.png` through `reference-04.png` displayed another product's name and logo. They were removed from the current tree. Older commits still contain them until the owner authorizes a history rewrite.
