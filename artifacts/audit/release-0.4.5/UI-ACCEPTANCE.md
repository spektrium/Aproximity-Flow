# UI acceptance

Screenshots are under `artifacts/audit/release-0.4.5/screenshots/`. Data is local synthetic acceptance data. No tokens are shown.

| File | State | Viewport | Role | Theme | Language |
|---|---|---|---|---|---|
| `attention-light-en-1440.png` | Needs attention, All / Needs my action | 1440 | admin | light | EN |
| `attention-dark-ru-1440.png` | Same queue | 1440 | admin | dark | RU |
| `distribution-light-en-1440.png` | Public catalog, empty custom URL | 1440 | admin | light | EN |
| `runners-light-en-1440.png` | Runner list | 1440 | admin | light | EN |
| `runner-install-dev-light-en-1440.png` | Dev build, no invented release | 1440 | admin | light | EN |
| `runner-install-040-light-en-1440.png` | Explicit compatible 0.4.0 DEB | 1440 | admin | light | EN |
| `runner-install-compose-light-en-1440.png` | Compose method | 1440 | admin | light | EN |
| `runner-install-binary-light-en-1440.png` | Binary archive method | 1440 | admin | light | EN |
| `run-gate-light-en-1440.png` | Approval inspector | 1440 | admin/author | light | EN |
| `run-gate-light-en-1280.png` | Approval inspector, tabs wrap | 1280 | admin/author | light | EN |
| `run-gate-light-en-768.png` | Stacked graph and inspector | 768 | admin/author | light | EN |
| `run-gate-light-en-390.png` | Mobile graph and inspector | 390 | admin/author | light | EN |
| `run-gate-dark-ru-1280.png` | Approval inspector | 1280 | admin/author | dark | RU |
| `run-compose-small-graph-1440.png` | One-job graph | 1440 | admin | light | EN |
| `run-compose-logs-1440.png` | Inspector logs `compose-ok` | 1440 | admin | light | EN |
| `run-g160-default-1440.png` | Collapsed 160-job group, readable scale | 1440 | admin | light | EN |
| `run-g160-expanded-1440.png` | Expanded group, default scale | 1440 | admin | light | EN |
| `run-g160-fit-1440.png` | Fit remains an overview, labels still readable at 88% | 1440 | admin | light | EN |

## Visual fixes

- Inspector title, status, and reason no longer overlap on the checked widths.
- Artifacts remains reachable: visible at 1440, wrapped onto the next tab row at 1280.
- Attention rows use a consistent column layout and left-aligned All / Needs my action filters.
- Small graphs keep a compact canvas. Large expanded groups keep pan/scroll and a minimap.
- Toolbar wrapping at 1280, 768, and 390 stays usable.

## Known limits

- Fit is an overview. Default scale remains the reading mode.
- Destructive plan screenshot was not captured in this pass.
- Desktop 1920 and 2560 were covered by the existing Playwright layout test, not by new audit screenshots.
