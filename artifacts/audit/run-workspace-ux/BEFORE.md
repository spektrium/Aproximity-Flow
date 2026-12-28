> Historical snapshot at d1ed8e4. See the [follow-up report](FINAL.md) and [native captures](FINAL-MANIFEST.md).

# Run detail before the correction

The clean checkout started at 17591dbb7e879d34213ca4f403de0fba663648f9 (PR #95). After `git fetch origin main --tags`, both origin/main and v0.4.5 resolved to 4f755c05badfeb853d7ee73deaa108ac57ae3d22 (PR #97). The GitHub releases API reported a published stable release on 2026-12-28 at 18:45:12 UTC. The release and version manifests remain unchanged. The proposed next patch number is 0.4.6 pending owner agreement.

## Same run at 1440 × 900

- [PR #95](screenshots/pre96/chain-1440.png) used a full graph followed by a list and inspector. The list occupied about a third of the lower area.
- [v0.4.5](screenshots/before/chain-1440.png) put the inspector beside the graph. The missing width preference passed through Number(null), yielding the minimum width. The graph measured 826 × 307 in a 1148 px workspace. It folded the last job at 96%. The log was 296 px wide. Logs still kept the graph.
- [Correction](screenshots/after/chain-1440.png) keeps the five nodes at 100%. The graph measures 1148 × 176 and the log 1146 × 286. The full width of the log is available for long output and the selected job remains visible.

## Inventory and approach

Compared the two trees with git diff for web/src/router, api, pages/PipelineDetailView.vue and styles/main.css. Preserve route names, project context, navigation and API clients. Keep permissions, retry, play, cancellation, rerun keys, approval decisions and context polling with their existing owners. Keep real needs, stage grouping, minimap, search, matrix disclosure and bulk actions. Reuse the virtualized log panel, existing ANSI parser, masking, clipboard and download paths.

1. Consolidate selection and use one inspector across tabs. Change only workspace geometry for layout switches.
2. Bound split sizes by measured dimensions. Allow the browser to scroll on constrained screens.
3. Match node and edge coordinates. Keep actual size until explicit zoom or Fit.
4. Exercise against local PostgreSQL, the production UI build and synthetic run fixtures. Record gaps independently of automated test outcomes.
