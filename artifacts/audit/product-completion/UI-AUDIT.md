# UI audit

The visual identity was kept. Changes use existing buttons, tables, skeletons, and alerts.

## Changed screens

- System status shows Goose version, required schema, migration state, revision, channel, runner protocol, and Module ABI. Legacy phase remains visible.
- Schedules list cron, timezone, ref, next run, pause state, last skip, pause/resume/run, and recent starts.
- Job inspector shows every current queue reason and wait duration.
- Audit supports cursor pagination and CSV export.
- Configuration translates the pull request warning in RU and EN.
- Workspace navigation includes Groups when hierarchy is enabled.
- Impact preview shows the named pairs returned by the server.

## Checked in this environment

- Typecheck, ESLint, Vitest, production build, and preview build passed.
- A signed-in browser pass covered System status, All pipelines, project Schedules, Configuration, and Audit log on desktop and a 390 px width, in light EN and dark RU.
- Screenshots are under `artifacts/audit/product-completion/screenshots`.
- Custom-role buttons now follow the resolved permission list.
- Capability names, migration state, channel, audit results, and process time follow the selected locale.

## Remaining UI limits

- Native selects remain. They use the existing field and `app-control` styles.
- Browser `datetime-local` placeholders follow the browser locale, including `mm/dd/yyyy` in a Russian UI.
- Audit and capability tables scroll horizontally when the viewport is narrower than the columns.
- Analytics stays unavailable.
- Hierarchy screens stay hidden until the experimental switch is on.
- A full click-through of every existing button was not repeated for unchanged pages.
