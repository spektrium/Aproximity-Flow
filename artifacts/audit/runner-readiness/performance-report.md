# Performance report

No benchmark numbers are invented. These are the measurements taken on this VM.

## Earlier soak

`TestRunnerSoak` with `AFLOW_SOAK_RUNNERS=1` and 10 runs: PASS, 39.882 s, 40 attempts, 0 duplicate attempts, 0 duplicate markers, runner RSS 17980 KiB.

## Live sequential jobs

Eight sequential v1 jobs on one runner: 8/8 succeeded.

| Sample | RSS KiB | CPU | FDs |
|---|---|---|---|
| Before the 8 jobs | 15268 | 0.0 | 7 |
| After the 8 jobs | 15288 | 0.0 | 7 |

RSS change: +20 KiB. FD count unchanged.

Leftover Docker volumes named `aflow-*` after the run were the persistent runner volumes `aflow-ready-config` and `aflow-ready-state`, not job workspaces.

## Limits

This is a short soak, not a multi-hour load test. Goroutine counts were not sampled from a pprof endpoint. Host reboot and systemd restart loops were not measured.
