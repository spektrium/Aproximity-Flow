> Historical snapshot at d1ed8e4. See the [follow-up report](FINAL.md) and [native captures](FINAL-MANIFEST.md).

# Visual acceptance · NOT READY

Start with the same five-job run at 1440 × 900. Open [pre-redesign](screenshots/pre96/chain-1440.png), [0.4.5](screenshots/before/chain-1440.png) and [correction](screenshots/after/chain-1440.png) at original size. The final job returns to the same row as the first four. The old list no longer takes a third of the console. The terminal has room for the host, result and message. The long synthetic dependency line still requires horizontal scrolling or [wrap](screenshots/after/wrapped.png).

## Measured comparison

| Viewport | Graph before → after | Log before → after | Rows before → after |
| --- | --- | --- | --- |
| 1280 × 800 | 700 × 304 → 1004 × 176 | 278 × 217 → 1002 × 176 | 2 → 1 |
| 1366 × 768 | 783 × 296 → 1090 × 176 | 281 × 211 → 1088 × 170 | 2 → 1 |
| 1440 × 900 | 826 × 307 → 1148 × 176 | 296 × 327 → 1146 × 286 | 2 → 1 |
| 1920 × 1080 | 1181 × 201 → 1628 × 176 | 421 × 531 → 1626 × 466 | 1 → 1 |
| 2560 × 1440 | 1654 × 201 → 2268 × 176 | 588 × 933 → 2266 × 826 | 1 → 1 |

The tradeoff is fewer vertical lines in Overview. At 1366 × 768 about eight 20 px lines fit. At 1440 × 900 the [Logs tab](screenshots/after/logs.png) gives 474 px of terminal height. The [live baseline](screenshots/before/live-10001.png) shows 15 records in a narrow column. The [same live run](screenshots/after/live-10001.png) shows 13 records and puts search and display actions on one line. The running glyph now fills a 24 px circle. The short title and status fit without competing with duration.

## Evidence and gaps

| Case | Result |
| --- | --- |
| Desktop, RU dark at 1440 and 2560, EN light, 768, 390, CSS 720 × 450 | Geometry PASS across the ten views. Narrow screens stack and require scrolling to see [output](screenshots/after/console-390.png). Native browser 200% BLOCKED, CSS equivalent only. |
| Bottom, Side, resizing, collapsed, fullscreen, Jobs, Artifacts, Logs | Captured. Bottom drag changed graph height 176 → 240. Side drag changed terminal width 388 → 518. The baseline has only the side divider. Full keyboard focus and sidebar-resize combinations remain unverified. |
| One job, chains of 8/20/50/100/160, diamond, manual matrix and queued runner | Captured. All five Fits have zero internal overflow. [160 jobs](screenshots/after/fit-160.png) at 39% are for orientation. Return to actual size to read them. Expanded group scrolling and exhaustive edge intersections remain open. |
| Live stream, ANSI and follow | Paired 10,000 and 10,001 lines. One initial history request, one stream, 22 mounted records at sampling. No measured frame-time guarantee. |
| Approval and attempts | See [manifest](MANIFEST.md) for available role and attempt images. Expired PASS for absence of the approve action. Visual inconsistency at expiry in the [captured frame](screenshots/after/approval-expired.png) — the approval panel says Expired while the job and banner still report waiting. Convergence time was not measured. The reviewer at 1280 × 720 must scroll inside the inspector to reach decision controls on a pending request. Destructive plan comparison BLOCKED because the local OpenTofu exercise timed out. |
| Complete visual sign-off | BLOCKED. Native-size inspection sampled the primary comparison, live run, mobile, dark, side, matrix, Fit and reviewer views. Remaining pairs need inspection. No baseline was automatically accepted. |

[Every capture and its dimensions](MANIFEST.md) · [Checks](TEST-MATRIX.md) · [Known limitations](FINDINGS.md). Owner review of the actual before and after images is required before merge. This review does not clear release gates.
