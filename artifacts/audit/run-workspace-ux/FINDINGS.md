> Historical snapshot at d1ed8e4. See the [follow-up report](FINAL.md) and [native captures](FINAL-MANIFEST.md).

# Implementation and open review

| Files | Change |
| --- | --- |
| web/src/pages/PipelineDetailView.vue | Single inspector, URL-aware selection, optional Side, Bottom by default, job picker on Logs, separate list on Jobs. Artifacts remains run-scoped. |
| web/src/features/runWorkspace.ts | Per-user versioned display settings. Legacy width migrates only for Side. One pointer-capture separator handles both axes, with keyboard controls, cancellation and end-of-drag persistence. Measured content under 900 CSS px stacks automatically. |
| web/src/components/PipelineGraph.vue | Readable default, explicit Fit, 17 px glyph in normal DAG nodes, bounded session history for 12 graphs, selected member centering, folded-row routing. |
| web/src/components/JobInspector.vue | Explicit Logs takes precedence over initial gate selection. Status polls leave the chosen tab alone. The attempt remains local to the selected job. |
| web/src/components/LogPanel.vue, LogViewer.vue | Display options from the workspace, line-key anchoring and resize measurement. Search and output stay in component memory. |
| web/src/composables/fullscreen.ts | Shared fullscreen owner and focus return, with Escape and unmount cleanup. |
| web/src/styles/main.css, web/src/i18n/messages.ts | Workspace grid, compact header, scoped status and terminal styling, RU/EN controls. |
| web/src/features/{runWorkspace,jobGroups.dag}.test.ts, web/src/components/{PipelineGraph,JobInspector,LogViewer}.test.ts | Selection, migration, storage, cleanup, group geometry, zoom, gate and large ANSI log tests. |
| web/e2e/{approval,logs}.spec.ts | Real API checks with layout changes, retained attempt/search and synthetic screenshots. |
| docs/design/{screens,ui-contract}.md, CHANGELOG.md, STATUS.md | Updated active UI guidance, unreleased correction and validation state. |

## Review boundaries

The UI keeps one active controller per selected job, including when a tab hides it. A long-running hidden job can continue using its existing connection. The bounded graph cache is session-only. Widths and display settings are per account. Explicit job selection is shareable, internal subtab and attempt remain local. No new attempt query or API was added.

The normal node is 196 × 72 on a wide desktop for short names. Narrow layouts can use 148 px cards with scrolling and folded rows. Fit is an overview. Large expanded groups have their own member scroll region. Connections beyond the visible member window use the last visible slot. Pixel-perfect routing of individual offscreen members during inner scrolling remains an open limitation.

No change to schema 36, runner protocol 2, ABI 1–3, scheduler, compiler, Infisical, catalog, access grants or authorization. Native arm64 and systemd release gates are outside this work. Owner visual review is required before merge.
