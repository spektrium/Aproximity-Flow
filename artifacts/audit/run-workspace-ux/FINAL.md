# Run Workspace · PR #98

Draft. Owner visual acceptance is outstanding. [Four versions side by side](comparison.html) · [Native captures and review](FINAL-MANIFEST.md) · [Validation excerpts](results.txt). Open the HTML locally alongside screenshots. The original [test report](TEST-MATRIX.md) describes the earlier implementation.

| Revision | SHA |
| --- | --- |
| Before #96 | 17591dbb7e879d34213ca4f403de0fba663648f9 |
| 0.4.5 / base | 4f755c05badfeb853d7ee73deaa108ac57ae3d22 |
| Initial #98 evidence | d1ed8e4f8d48e52c38b12864596c659aa387624b |
| Workspace implementation | d11c7e5b8cd7734b286d5612d03600bce2d234ac |
| Attempt label fix | b5cd9a528c4a7c0e25fd338cd9250abfd9f49973 |
| Storage fix and final build | 18b6a1e4ebade2562bd2e86c1698d18490f0ebde |

## Overview at fresh preferences

Local project lab-5, [same runs](runs.json), run d3ec3d9b-bba5-4d2f-b783-dce155db46f3, preflight attempt 1 succeeded. Expanded sidebar, light EN, browser 100%. Each build uses its own default graph zoom (0.4.5 used 92/88/96/100/100%, both #98 builds 100%). CSS pixels rounded. Last column counts whole 20 px lines in the terminal, excluding partially visible lines.

| Window | 0.4.5 graph / log | Initial #98 graph / log | Final graph / log | Lines |
| --- | --- | --- | --- | --- |
| 1280×800 | 700×304 / 278×217 | 1004×176 / 1002×176 | 1004×154 / 1002×227 | 11 |
| 1366×768 | 783×296 / 281×211 | 1090×176 / 1088×170 | 1090×154 / 1088×221 | 11 |
| 1440×900 | 826×307 / 296×327 | 1148×176 / 1146×286 | 1148×154 / 1146×337 | 16 |
| 1920×1080 | 1181×201 / 421×531 | 1628×176 / 1626×466 | 1628×154 / 1626×517 | 25 |
| 2560×1440 | 1654×201 / 588×933 | 2268×176 / 2266×826 | 2268×154 / 2266×877 | 43 |

The five nodes occupy one row at all five sizes. The centered 1440 board occupies 992×90 below a 45 px toolbar. The 184×78 frames have 22 px headings, 7 px horizontal insets and 18 px gutters. Cards went from 196×72 to 170×48 (164×48 at 1280), circle 22, glyph 16, title 13.5/17, metadata 11.5/15. Search input ~375 px. At 1366 the terminal gains 51 px over initial #98, from 8 to 11 full lines. RU header wraps at 1440, leaving 15 lines. At 1280×720 EN leaves 7. Follow application is the new default, with independent per-account light/dark overrides.

## Findings and limits

- P1 grouping and density. jobGroups and PipelineGraph use numbered dependency depth, underlying finished/total and separate success information. Stages uses actual stage names. Completion can include a rejected gate. Bottom remains default. Fit is explicitly an overview for large graphs. At 160 nodes the 35% view needs Actual size for details. At 100% use pan, search and center.
- P1 matrix. [12-member run](screenshots/final/matrix.json) includes prep → build → summarize and member → summarize. Four measurements at 0, 101, 216 and 0 px after center, 14 paths each, member port deviations ≤1 px. Hidden members share directional overflow ports. Bulk action accepted 12/12. A partially scrolled row can show only a sliver. [General geometry](screenshots/final/geometry.json) samples SVG paths every 3 units against inset card rectangles and checks edge x coordinates. This is a sample, without a proof for arbitrary DAGs.
- P1 approval. The approvals endpoint can return expired while the pipeline job still reports awaiting_approval. The inspector fences old requests and signals the run on status/eligibility changes. The banner can show a refresh in progress. Only the server advances job status. Stale context disables decisions. At 1280×720 the ordinary reviewer sees quorum, digest and buttons without scrolling. The author is denied self-approval but retains server-authorized rejection. The observer has neither action. With retry present, long denial text can ellipsize on the card. Full status remains in the inspector and accessible description.
- P2 queues and themes. Compact status plus full reason in the inspector. Native and fallback fullscreen, six theme combinations, light/dark ANSI and constrained search. Global project switcher clipping for long paths remains in the wider 0.4.6 backlog. No schema, engine, protocol or release changes. Native arm64 and systemd release checks remain separate.

## Reproduction

Use [the original environment and fixture instructions](TEST-MATRIX.md) in disposable databases. Linux, two CPU quota, 8 GiB memory limit, Go 1.27.5, Chromium 156.0.8078.79, PostgreSQL 18.7 clients, rootless Docker. Use umask 022. Keep login state, tokens, runner files and private plans outside source control.

1. Run npm ci --prefer-offline, npm run build, npm run typecheck, npm run lint and npm test in web. PASS, 105 tests in 27 files. Vite warns about large chunks.
2. Run go test ./..., go vet ./..., go test -race ./internal/engine/... from root. PASS, including cached results. Documentation venv with shellcheck, python -m unittest discover -s scripts/docs -p 'test_*.py' (6 passed), sh scripts/docs/check.sh and bash scripts/github/test.sh passed. The latter uses simulated publishing.
3. For integration, use the host and Ansible image in TEST-MATRIX. Build a checkout image with Git using the session CA as a BuildKit secret during installation. No TLS bypass. Export AFLOW_CHECKOUT_IMAGE=aflow-checkout:local. Run sh scripts/ci/integration.sh. Full uncached package passed in 648.480 s, including the backup and upgrade test selection. This run used the unchanged backend sources during the UI iteration. The nonverbose script does not enumerate skips. Terraform CLI was absent.
4. Use OpenTofu 1.8.11 on PATH and python3 artifacts/audit/run-workspace-ux/destructive.py from root. Go overlay uses the managed-state test with local terraform_data, creates the resource, plans one deletion and applies the exact approved saved plan. An independent writer advances state for the stale case. Three scenarios passed including manual. IDs and digests appear in results.txt. This exercises real binary binding and rejection of stale state. The automatic case opens the compiled UI on a loopback test server, verifies the warning, exact digest and deletion count, clicks Approve and checks HTTP 204. At 1280×720 the destructive warning is fully visible, reaching Review requires one panel scroll. See [warning](screenshots/final/approval-destructive.png) and [confirmation](screenshots/final/approval-destructive-review.png). No separate Terraform CLI was tested.
5. In this folder run node final.cjs then node matrix.cjs (chains zoom and stress with shared in-memory cookies), node check-final.cjs. Set UX_PASSWORD, AFLOW_E2E_CHROMIUM_PATH and optionally UX_URL (final server, default localhost port 8084). A fresh capture server on 8198 avoided a per-process HTTP 429 during repeated logins. Keep 8083 on base with the same DB. For fresh data regenerate runs.json in a disposable copy first. check-final reads saved measurements offline. 52 views passed plus matrix, [real Chromium zoom](screenshots/final/zoom.json) and [live stress](screenshots/final/stress.json). Browser 200% used the Chromium setting in a disposable profile, 1440×813 → 720×406 CSS px. The physical screenshots use CDP to avoid Playwright clipping.
6. The stress runner posts through the real API. On a shared host, 4186 ms from navigation to worker 9999 and 886 ms from append to visible next batch. 24 mounted rows at 10,000, one history request, one stream, zero drift from 90,000 px through pause, theme, Side, Bottom, fallback, Escape and collapse. Timing includes backend and browser scheduling. This checks boundary records and anchor retention. It does not compare all 10,001 lines byte by byte.

### Base comparison

The original four outstanding server failures were selected with go test -v -run inside the same CI harness at 0.4.5. Recovery and OpenTofu passed there, so their earlier timeouts remain unexplained. V2 and trusted build failed on base with stock checkout. Reproducing the runtime apk add git step on alpine:3.22 failed TLS certificate verification. Both tests passed on base with the prepared checkout image. That isolates a working environment change without establishing that every earlier timeout had one cause. The final full package used that image.

```sh
printf 'FROM alpine:3.22\nRUN --mount=type=secret,id=session_ca,target=/etc/ssl/certs/ca-certificates.crt apk add --no-cache git\n' |
  docker build --secret id=session_ca,src=/etc/ssl/certs/ca-certificates.crt -t aflow-checkout:local -
```

### Additional interaction checks

Run node transitions.cjs in the same capture environment. PASS. Actual mouse drag followed by a dispatched pointercancel or released pointer capture stopped further changes. Native Escape restored focus to both triggers. Side → Bottom → Side, storage migration, invalid JSON and simulated denial of workspace Storage methods worked. A probe search stayed out of localStorage. Account-specific preference isolation is covered in unit tests. This does not exercise every OS-level touch cancellation, cross-account or route transition in a browser.

### Browser fixtures

Use the installed Chromium path, absolute AFLOW_E2E_RUNNER, AFLOW_E2E_ANSIBLE_IMAGE=aflow-e2e-ansible:local and AFLOW_E2E_BASE_URL pointing at a local development server per database. In web run npx playwright test --workers=1. Fresh database ux98final on port 3098. The separate preview project reuses the preview server on 4174. Real runner and API exercises use the production web build. The earlier failure report used two workers. No test timeouts increased.

For the base worktree at 4f755c0, use its own tests, the same dependencies and a new ux98base database on port 3198. Select with -g 'workspace history and project resources|streams real ansible|keeps production pages within|keeps logs scoped'. The log test in 0.4.5 predates the new splitter. The final suite additionally checks both limits, outward no-op, shrink/restore, theme persistence and reset. Timings from different worker counts cannot establish a performance regression or its absence.

To reproduce the separate permission checks, copy web/e2e to a disposable directory with web/node_modules linked beside it. Run node with the absolute path to roles.cjs in that e2e copy to generate roles.spec.ts. Use the local Playwright project with the copied testDir, 60 s default timeout, 10 s expect, one worker, Chromium and saved identity from the same local server (uxsuite on port 3000). Each test creates its own users, organization, project and runner. Keep credentials local. Expiry timing starts at the first expired response sampled every 250 ms. Observations of the panel, server and graph are sequential upper bounds.

### Results on d11c7e5

- Full Playwright **42/42** in 10.1 minutes in one invocation, including workspace history (23.6 s), real Ansible (42.2 s), log selection and resizing (12.8 s) and multilingual layout (2.8 min). The previous failures remain recorded in TEST-MATRIX. [CI](https://github.com/spektrium/Aproximity-Flow/actions/runs/52390223348) and [documentation](https://github.com/spektrium/Aproximity-Flow/actions/runs/52390223280) passed on the implementation.
- Separate checks **3/3** in 51.9 s including explicit re-open. The first expired response still coincided with awaiting_approval. Panel expired and buttons removed by +1824 ms, server job confirmed by +1830 ms, graph by +1833 ms. Old vote 409, author retry 204, fresh pending request and controls on re-open. Network interruption disabled decisions. Revoking permission closed the dialog and the server denied the vote (403). After restoring rights the first voter reached 1/2, a duplicate received 409, a second voter completed the quorum. Concurrent approve/reject returned 409/204. The additional votes use the authenticated API while the browser observes. The main suite exercises the dialogs.
- **Open P2 · automatic refresh after external retry failed.** A separate probe left the reviewer on a completed, reloaded run while the author retried. The server created a new pending request, but after 10 s the reviewer still saw the expired job and no decision controls. Terminal runs stop polling. Reproduce by omitting both navigation steps after retry in roles.cjs. Reopening the run works. Keep this limitation separate from expiry convergence on a live run. No background loop was added for completed runs.
- Base comparison passed 8/8 (four identity dependencies and four targeted scenarios in 4.9 min). No repeat of the four browser failures under these conditions. Some base checks shared CPU with other verification processes on the same host. Timeouts on the earlier two-worker run remain unattributed.

### Attempt selector follow-up

Reviewing the initial #98 and d11c7e5 Ansible screenshots exposed a separate defect. The header showed Succeeded but the closed selector still displayed Running for attempt 1. Reka's registered text could persist after a status change with a stable attempt ID. b5cd9a528c4a7c0e25fd338cd9250abfd9f49973 opts just this field into reactive label rendering and asserts the trigger itself during and after streaming. Other selects retain their previous rendering. The application source difference from d11c7e5 is limited to AppSelect.vue and JobInspector.vue. The E2E change adds assertions in live-execution.spec.ts.

The production build with that change passed all three live-stream tests. In [the final Ansible capture](screenshots/final/ansible-completed-job-logs.png) both labels now read Succeeded. The full b5cd9a5 run on ux98attempt, port 3398, finished **41/42**. The logs test failed after reload. The expected dark terminal returned to the app theme. This exposed an intermittent preferences collision.

### Independent storage keys

The organization store and run settings both wrote aflow.workspace.USER. An organization ID could replace JSON and vice versa. Commit 18b6a1e reserves that key for organization selection. Run settings use aflow.runWorkspace.USER. The first reader or organization selector migrates known fields from surviving v1/v2 JSON. Data previously overwritten by another writer cannot be recovered. The store keeps in-memory selection if storage access fails.

The final build passed 106 unit tests in 27 files, including both write orders and account switching. transitions.cjs additionally writes a simulated organization value between a terminal change and reload, checks dark persists, then migrates old JSON. The migration, disabled and corrupt storage checks passed. The five default desktop geometries matched the previous build. The light-theme series now retains the explicit +64 px graph resize from the interaction sequence until reset. The 218 px graph on those three captures demonstrates persistence. Default is still 154 px.

#### Capture provenance

The final directory combines original full-window captures across the three listed implementation commits. The default chain comparisons and other final.cjs views were captured at b5cd9a5 and remeasured at 18b6a1e. geometry.json is from the latter. Light app terminal overrides and Artifacts use the new captures following the storage fix. Project selector text can vary with asynchronous navigation. All default five-job comparisons use the same project and run. The failed and archived beta pair is from the final 18b6a1e run. Live job output and the four main permission screenshots use the b5cd9a5 suite. The remaining specialized fixtures (large matrix, zoom, stress, extended permissions and destructive plan) were captured at d11c7e5. Their tests are reported separately. They were not all repeated after the two localized fixes. The earlier screenshots under pre96, before and after remain unchanged.

The first local browser launch for 18b6a1e failed setup after replacing the production build directory while the server was running. The process on 3498 returned HTTP 404 for /setup, 3 preview tests passed, 5 failed and 34 could not start. After starting the server against the completed build, the response on 3598 matched the built index byte-for-byte. The full suite started from the beginning on ux98prefs. No existing assertions were removed or timeouts changed.

**Final implementation result · 18b6a1e** — 42/42 passed in one 9.3 min run, one worker, no skips. [CI](https://github.com/spektrium/Aproximity-Flow/actions/runs/52394206799) and [documentation](https://github.com/spektrium/Aproximity-Flow/actions/runs/52394206805) both succeeded. The evidence-only commit that follows changes this audit directory and STATUS.md. Its independent check links are in PR #98. Visual sign-off and merge remain with the owner.
