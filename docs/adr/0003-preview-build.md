# ADR 0003 — preview build isolation

Status: accepted

## Context
The UI contract requires every future screen in an isolated preview and a production build that shows only implemented behavior. Phase 00 shipped the system status screen. Phase 01 adds the design system and the screen catalog.

## Decision
- Production Vite input is `web/index.html`. Its router serves system status and an unavailable view.
- Preview Vite input is `web/preview.html`, built with `vite build --mode preview` into `web/dist-preview`. It is not copied into the server image.
- Preview data is in-memory fixture state. It does not call product APIs and does not enable feature flags.
- Shared shell components live in `web/src`. Preview pages, fixtures, and copy live under `web/src/preview` and are imported only from the preview entry.

## Consequences
A production bundle that contains the marker `aflow-preview-fixture` is a defect. Later phases replace preview screens with real ones one at a time; they do not mount the preview entry in the server.
