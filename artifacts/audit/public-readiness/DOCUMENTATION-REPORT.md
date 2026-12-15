# Documentation review

## Current result

`documentation/stable` is `0.3.1`. `documentation/released-docs` lists `0.3.1` at `8cdeb403ff41c0320319b83b6fd2fac221c4173d`. `scripts/docs/backfill-released.sh` built that archive with the snapshot's own docs check. `scripts/docs/check.sh` on this tree then built the preview, assembled stable as `0.3.1`, checked links in 95 HTML pages, and passed the portal credential scan. Search indexes did not contain `docs/internal`, `internal/agents` or the exposure report. `scripts/docs/pages.py` points the project home at `/Aproximity-Flow/preview/`.

A new stable version is recorded with `scripts/docs/record-stable.sh` after the tag exists. The workflow compares the stable symlink with `documentation/stable`. It does not hard-code `0.3.1`. RC directories are rejected by the `X.Y.Z` check. The Pages deploy job still refuses to publish when main has moved past `github.sha`, and it does not cancel an in-progress deploy. A short race remains between that SHA check and the deploy step.

The license page and the release-recovery page are in the public nav. Internal agent material stays out of that nav. Markdown lint on the new license and recovery pages, README, TRADEMARKS and CONTRIBUTING reported 0 errors. Chromium against the Pages-shaped build passed navigation, Russian search, YAML copy, a 390px layout and the dark theme. The home page is labeled as the documentation preview. Live Pages at the public URL is unchanged until main deploys.

## Previous record



English README, Russian overview, public installation instructions, cookbook and [product tour](../../../docs/portal/tour.md) use the existing portal and compiler. The logo comes from web/public/favicon.svg. Playwright captured 13 screens at 1920×1080 with a fresh database and the production frontend. A real package job, regional matrix, manual step and pending approval share the same run. Review before redistribution.

The portal retains Russian navigation, search, syntax highlighting, copy buttons and themes. The README uses GitHub Mermaid and the portal uses a text diagram without an external renderer. The site has no new analytics. The main preview and reviewed 0.3.1 archive have separate navigation. The Pages adapter materializes stable, rewrites root URLs and validates the project prefix. The standalone Docker portal keeps root hosting.

Strict build checked 46 current pages and 19 complete examples, 93 HTML files in the assembled portal and 136 after copying stable for Pages. A local Chromium pass at the project path verified search, mobile layout, YAML copy, themes and the absence of third-party requests. Public deployment at https://spektrium.github.io/Aproximity-Flow/ is pending. Review live search, mobile layout, badges, downloads, archive promotion and external links after enabling Pages.
