> Historical snapshot at d1ed8e4. See the [follow-up report](FINAL.md) and [native captures](FINAL-MANIFEST.md).

# Screenshot manifest

Chromium 156.0.8078.79 on Linux, headless, DPR 1, browser zoom 100%. Dimensions are the PNG size in CSS pixels for viewport captures. The 720 × 450 case approximates 200% zoom on a 1440 × 900 display by changing the CSS viewport. It does not test native browser zoom. EN light except for names ending in -ru (RU dark). Synthetic administrator and project owner unless a role is named. The rejected decision uses the reviewer session.

| Directory | Web source | Default overview |
| --- | --- | --- |
| pre96 | 17591dbb7e879d34213ca4f403de0fba663648f9 | Graph, then list and inspector |
| before | 4f755c05badfeb853d7ee73deaa108ac57ae3d22 | Side |
| after | bbe0af0540695f173f965d478d4ee064d12d5811 | Bottom |

All three use the 4f755c0 server and local PostgreSQL 18.7. [Run IDs](runs.json) identify the chain by job count, the diamond and the four-member manual matrix. Chain, console, tabs, resize, fullscreen, collapsed, side and wrapped files use chain 5. jobs-N and fit-N use chain N. Console means the page was scrolled to the terminal. The two live-N pairs share [one running job](stress.json). All logs use synthetic output. The approval and attempt pairs use [these IDs](paired.json) and the default zoom. Expired and rejected views use the reviewer session. The shell, Ansible and matrix execution images are supplemental Playwright captures from the implementation working tree during validation, before the final minor style and reset adjustments. Their test names identify the fixtures. Exact intermediate hashes, UUIDs and graph zoom were not recorded for those files.

Graph zoom is the toolbar readout. Hidden graphs may retain a readout in memory. Sizes are rendered CSS bounds rounded to a tenth. X is document overflow in px. A dash denotes hidden or unmeasured. See geometry.json in each directory for coordinates, font sizes, internal pan extent and virtual row counts. [Reproduction](TEST-MATRIX.md).


## pre96

| Capture | Viewport | Zoom | Graph | Terminal | Node | Glyph | X |
| --- | --- | --- | --- | --- | --- | --- | --- |
| [chain-1366](screenshots/pre96/chain-1366.png) | 1366×768 | – | 1090×153.8 | 741.1×230.4 | 174.6×38.6 | 10.1×10.1 | 0 |
| [chain-1440-ru](screenshots/pre96/chain-1440-ru.png) | 1440×900 | – | 1148×158.5 | 781.2×270 | 184.2×40.7 | 10.6×10.6 | 0 |
| [chain-1440](screenshots/pre96/chain-1440.png) | 1440×900 | – | 1148×158.5 | 781.2×270 | 184.2×40.7 | 10.6×10.6 | 0 |
| [chain-2560-ru](screenshots/pre96/chain-2560-ru.png) | 2560×1440 | – | 2268×170 | 1554×432 | 278×46 | 12×12 | 0 |
| [chain-2560](screenshots/pre96/chain-2560.png) | 2560×1440 | – | 2268×170 | 1554×432 | 278×46 | 12×12 | 0 |

## before

| Capture | Viewport | Zoom | Graph | Terminal | Node | Glyph | X |
| --- | --- | --- | --- | --- | --- | --- | --- |
| [approval-author](screenshots/before/approval-author.png) | 1440×900 | – | – | – | – | – | – |
| [approval-expired](screenshots/before/approval-expired.png) | 1280×720 | – | – | – | – | – | – |
| [approval-observer](screenshots/before/approval-observer.png) | 1280×720 | – | – | – | – | – | – |
| [approval-rejected](screenshots/before/approval-rejected.png) | 1280×720 | – | – | – | – | – | – |
| [approval-reviewer](screenshots/before/approval-reviewer.png) | 1280×720 | – | – | – | – | – | – |
| [archived-attempt](screenshots/before/archived-attempt.png) | 1280×720 | – | – | – | – | – | – |
| [artifacts](screenshots/before/artifacts.png) | 1440×900 | – | – | – | – | – | 0 |
| [chain-1280](screenshots/before/chain-1280.png) | 1280×800 | 92% | 700×304.1 | 278×217 | 136.2×66.2 | 11×11 | 0 |
| [chain-1366](screenshots/before/chain-1366.png) | 1366×768 | 88% | 782.6×295.7 | 281.4×211 | 130.2×63.4 | 10.5×10.5 | 0 |
| [chain-1440-ru](screenshots/before/chain-1440-ru.png) | 1440×900 | 96% | 825.5×312.5 | 296.5×301 | 142.1×69.1 | 11.5×11.5 | 0 |
| [chain-1440](screenshots/before/chain-1440.png) | 1440×900 | 96% | 825.5×306.5 | 296.5×327 | 142.1×69.1 | 11.5×11.5 | 0 |
| [chain-1920](screenshots/before/chain-1920.png) | 1920×1080 | 100% | 1180.7×201 | 421.3×531 | 188×72 | 12×12 | 0 |
| [chain-2560-ru](screenshots/before/chain-2560-ru.png) | 2560×1440 | 100% | 1654.3×201 | 587.7×933 | 188×72 | 12×12 | 0 |
| [chain-2560](screenshots/before/chain-2560.png) | 2560×1440 | 100% | 1654.3×201 | 587.7×933 | 188×72 | 12×12 | 0 |
| [chain-390](screenshots/before/chain-390.png) | 390×844 | 93% | 358×476.4 | 356×405.1 | 137.6×67 | 11.2×11.2 | 0 |
| [chain-720](screenshots/before/chain-720.png) | 720×450 | 89% | 688×297.8 | 686×220 | 131.7×64.1 | 10.7×10.7 | 0 |
| [chain-768](screenshots/before/chain-768.png) | 768×1024 | 96% | 736×312.5 | 734×491.5 | 142.1×69.1 | 11.5×11.5 | 0 |
| [collapsed](screenshots/before/collapsed.png) | 1440×900 | 99% | 1018.4×201 | – | 178.2×71.3 | 11.9×11.9 | 0 |
| [console-390](screenshots/before/console-390.png) | 390×844 | 93% | 358×476.4 | 356×405.1 | 137.6×67 | 11.2×11.2 | 0 |
| [console-720](screenshots/before/console-720.png) | 720×450 | 89% | 688×297.8 | 686×220 | 131.7×64.1 | 10.7×10.7 | 0 |
| [console-768](screenshots/before/console-768.png) | 768×1024 | 96% | 736×312.5 | 734×491.5 | 142.1×69.1 | 11.5×11.5 | 0 |
| [failed-attempt](screenshots/before/failed-attempt.png) | 1280×720 | – | – | – | – | – | – |
| [fit-100](screenshots/before/fit-100.png) | 1440×900 | 65% | 825.5×567.4 | – | 72.8×28.6 | 7.8×7.8 | 0 |
| [fit-160](screenshots/before/fit-160.png) | 1440×900 | 52% | 825.5×559 | – | 58.2×22.9 | 6.2×6.2 | 0 |
| [fit-20](screenshots/before/fit-20.png) | 1440×900 | 97% | 825.5×481.3 | – | 108.6×42.7 | 11.6×11.6 | 0 |
| [fit-50](screenshots/before/fit-50.png) | 1440×900 | 88% | 825.5×588.9 | – | 98.5×38.7 | 10.5×10.5 | 0 |
| [fit-8](screenshots/before/fit-8.png) | 1440×900 | 92% | 825.5×298.1 | – | 136.2×66.2 | 11×11 | 0 |
| [fullscreen-graph](screenshots/before/fullscreen-graph.png) | 1440×900 | 100% | 1440×900 | 6×180 | 188×72 | 12×12 | 0 |
| [fullscreen-logs](screenshots/before/fullscreen-logs.png) | 1440×900 | 96% | 825.5×306.5 | 1416×797 | 142.1×69.1 | 11.5×11.5 | 0 |
| [jobs-1](screenshots/before/jobs-1.png) | 1440×900 | 100% | 825.5×236 | 296.5×327 | 188×72 | 12×12 | 0 |
| [jobs-100](screenshots/before/jobs-100.png) | 1440×900 | 100% | 825.5×601 | – | 188×72 | 12×12 | 0 |
| [jobs-160](screenshots/before/jobs-160.png) | 1440×900 | 100% | 825.5×601 | – | 188×72 | 12×12 | 0 |
| [jobs-20](screenshots/before/jobs-20.png) | 1440×900 | 100% | 825.5×601 | – | 188×72 | 12×12 | 0 |
| [jobs-50](screenshots/before/jobs-50.png) | 1440×900 | 100% | 825.5×601 | – | 188×72 | 12×12 | 0 |
| [jobs-8](screenshots/before/jobs-8.png) | 1440×900 | 96% | 825.5×306.5 | – | 142.1×69.1 | 11.5×11.5 | 0 |
| [jobs](screenshots/before/jobs.png) | 1440×900 | – | – | 747.1×270 | – | – | 0 |
| [live-10000](screenshots/before/live-10000.png) | 1440×900 | 100% | – | – | – | – | – |
| [live-10001](screenshots/before/live-10001.png) | 1440×900 | 100% | – | – | – | – | – |
| [logs](screenshots/before/logs.png) | 1440×900 | 100% | 573×472 | 549×351 | 148×72 | 12×12 | 0 |
| [matrix-expanded](screenshots/before/matrix-expanded.png) | 1440×900 | 100% | 825.5×343 | – | 264×215 | 12×12 | 0 |
| [matrix](screenshots/before/matrix.png) | 1440×900 | 100% | 825.5×236 | – | 264×40 | 12×12 | 0 |
| [parallel](screenshots/before/parallel.png) | 1440×900 | 95% | 825.5×272.1 | – | 178.6×68.4 | 11.4×11.4 | 0 |
| [resize-side](screenshots/before/resize-side.png) | 1440×900 | 72% | 687.8×261.9 | 434.2×351 | 106.5×51.8 | 8.6×8.6 | 0 |
| [wrapped](screenshots/before/wrapped.png) | 1440×900 | 96% | 825.5×306.5 | 296.5×327 | 142.1×69.1 | 11.5×11.5 | 0 |

## after

| Capture | Viewport | Zoom | Graph | Terminal | Node | Glyph | X |
| --- | --- | --- | --- | --- | --- | --- | --- |
| [ansible-completed-job-logs](screenshots/after/ansible-completed-job-logs.png) | 1440×900 | – | – | – | – | – | – |
| [ansible-running-job-logs](screenshots/after/ansible-running-job-logs.png) | 1440×900 | – | – | – | – | – | – |
| [approval-author](screenshots/after/approval-author.png) | 1440×900 | – | – | – | – | – | – |
| [approval-expired](screenshots/after/approval-expired.png) | 1280×720 | – | – | – | – | – | – |
| [approval-observer](screenshots/after/approval-observer.png) | 1280×720 | – | – | – | – | – | – |
| [approval-rejected](screenshots/after/approval-rejected.png) | 1280×720 | – | – | – | – | – | – |
| [approval-reviewer](screenshots/after/approval-reviewer.png) | 1280×720 | – | – | – | – | – | – |
| [archived-attempt](screenshots/after/archived-attempt.png) | 1280×720 | – | – | – | – | – | – |
| [artifacts](screenshots/after/artifacts.png) | 1440×900 | 100% | – | – | – | – | 0 |
| [chain-1280](screenshots/after/chain-1280.png) | 1280×800 | 100% | 1004×176 | 1002×176 | 178×72 | 17×17 | 0 |
| [chain-1366](screenshots/after/chain-1366.png) | 1366×768 | 100% | 1090×176 | 1088×170 | 195×72 | 17×17 | 0 |
| [chain-1440-ru](screenshots/after/chain-1440-ru.png) | 1440×900 | 100% | 1148×176 | 1146×260 | 196×72 | 17×17 | 0 |
| [chain-1440](screenshots/after/chain-1440.png) | 1440×900 | 100% | 1148×176 | 1146×286 | 196×72 | 17×17 | 0 |
| [chain-1920](screenshots/after/chain-1920.png) | 1920×1080 | 100% | 1628×176 | 1626×466 | 196×72 | 17×17 | 0 |
| [chain-2560-ru](screenshots/after/chain-2560-ru.png) | 2560×1440 | 100% | 2268×176 | 2266×826 | 196×72 | 17×17 | 0 |
| [chain-2560](screenshots/after/chain-2560.png) | 2560×1440 | 100% | 2268×176 | 2266×826 | 196×72 | 17×17 | 0 |
| [chain-390](screenshots/after/chain-390.png) | 390×844 | 100% | 358×354.5 | 356×388.2 | 148×72 | 17×17 | 0 |
| [chain-720](screenshots/after/chain-720.png) | 720×450 | 100% | 688×330 | 686×240 | 148×72 | 17×17 | 0 |
| [chain-768](screenshots/after/chain-768.png) | 768×1024 | 100% | 736×430.1 | 734×471 | 148×72 | 17×17 | 0 |
| [collapsed](screenshots/after/collapsed.png) | 1440×900 | 100% | 1148×563 | – | 196×72 | 17×17 | 0 |
| [console-390](screenshots/after/console-390.png) | 390×844 | 100% | 358×354.5 | 356×388.2 | 148×72 | 17×17 | 0 |
| [console-720](screenshots/after/console-720.png) | 720×450 | 100% | 688×330 | 686×240 | 148×72 | 17×17 | 0 |
| [console-768](screenshots/after/console-768.png) | 768×1024 | 100% | 736×430.1 | 734×471 | 148×72 | 17×17 | 0 |
| [failed-attempt](screenshots/after/failed-attempt.png) | 1280×720 | – | – | – | – | – | – |
| [fit-100](screenshots/after/fit-100.png) | 1440×900 | 45% | 1148×270.4 | – | 50.4×19.8 | 5.4×5.4 | 0 |
| [fit-160](screenshots/after/fit-160.png) | 1440×900 | 39% | 1148×270.4 | – | 43.7×17.2 | 4.7×4.7 | 0 |
| [fit-20](screenshots/after/fit-20.png) | 1440×900 | 100% | 1148×250 | – | 112×44 | 12×12 | 0 |
| [fit-50](screenshots/after/fit-50.png) | 1440×900 | 62% | 1148×270.4 | – | 69.4×27.3 | 7.4×7.4 | 0 |
| [fit-8](screenshots/after/fit-8.png) | 1440×900 | 91% | 1148×270.4 | – | 134.7×65.5 | 15.5×15.5 | 0 |
| [fullscreen-graph](screenshots/after/fullscreen-graph.png) | 1440×900 | 100% | 1440×900 | 1146×105 | 196×72 | 17×17 | 0 |
| [fullscreen-logs](screenshots/after/fullscreen-logs.png) | 1440×900 | 100% | 1148×176 | 1416×797 | 196×72 | 17×17 | 0 |
| [jobs-1](screenshots/after/jobs-1.png) | 1440×900 | 100% | 1148×176 | 1146×286 | 196×72 | 17×17 | 0 |
| [jobs-100](screenshots/after/jobs-100.png) | 1440×900 | 100% | 1148×270.4 | – | 196×72 | 17×17 | 0 |
| [jobs-160](screenshots/after/jobs-160.png) | 1440×900 | 100% | 1148×270.4 | – | 196×72 | 17×17 | 0 |
| [jobs-20](screenshots/after/jobs-20.png) | 1440×900 | 100% | 1148×270.4 | – | 196×72 | 17×17 | 0 |
| [jobs-50](screenshots/after/jobs-50.png) | 1440×900 | 100% | 1148×270.4 | – | 196×72 | 17×17 | 0 |
| [jobs-8](screenshots/after/jobs-8.png) | 1440×900 | 100% | 1148×270.4 | – | 148×72 | 17×17 | 0 |
| [jobs](screenshots/after/jobs.png) | 1440×900 | 100% | – | 743.7×474 | – | – | 0 |
| [live-10000](screenshots/after/live-10000.png) | 1440×900 | 100% | – | – | – | – | – |
| [live-10001](screenshots/after/live-10001.png) | 1440×900 | 100% | – | – | – | – | – |
| [logs](screenshots/after/logs.png) | 1440×900 | 100% | – | 1146×474 | – | – | 0 |
| [matrix-completed-job-logs](screenshots/after/matrix-completed-job-logs.png) | 1440×900 | – | – | – | – | – | – |
| [matrix-expanded](screenshots/after/matrix-expanded.png) | 1440×900 | 100% | 1148×270.4 | – | 220×215 | 17×17 | 0 |
| [matrix-running-job-logs](screenshots/after/matrix-running-job-logs.png) | 1440×900 | – | – | – | – | – | – |
| [matrix](screenshots/after/matrix.png) | 1440×900 | 100% | 1148×176 | – | 220×72 | 17×17 | 0 |
| [parallel](screenshots/after/parallel.png) | 1440×900 | 100% | 1148×254 | – | 196×72 | 17×17 | 0 |
| [resize-bottom](screenshots/after/resize-bottom.png) | 1440×900 | 100% | 1148×240 | 1146×222 | 196×72 | 17×17 | 0 |
| [resize-side](screenshots/after/resize-side.png) | 1440×900 | 100% | 616.2×601 | 517.8×432 | 148×72 | 17×17 | 0 |
| [shell-completed-job-logs](screenshots/after/shell-completed-job-logs.png) | 1440×900 | – | – | – | – | – | – |
| [shell-running-job-logs](screenshots/after/shell-running-job-logs.png) | 1440×900 | – | – | – | – | – | – |
| [side](screenshots/after/side.png) | 1440×900 | 100% | 746.2×601 | 387.8×405 | 148×72 | 17×17 | 0 |
| [wrapped](screenshots/after/wrapped.png) | 1440×900 | 100% | 1148×176 | 1146×286 | 196×72 | 17×17 | 0 |
