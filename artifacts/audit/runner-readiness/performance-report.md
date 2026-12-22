# Performance report

No benchmark numbers are invented.

## Integration soak

`TestRunnerSoak` with `AFLOW_SOAK_RUNNERS=3` and `AFLOW_SOAK_RUNS=100`: PASS, `workers=3 runs=100 elapsed=2m18.022s attempts=400 duplicate_attempts=0 duplicate_markers=0`. Evidence: `evidence/integration-head.json`.

## Live 30-minute soak

Evidence: `evidence/soak-30m-final.json`.

- Duration: 1803.2 s
- Launched: 622
- Succeeded: 547
- Timeout failures: 34, all expected
- Canceled: 41
- Unexpected failures: 0
- Wrong job: 0
- Runners: `systemd-guest` 291, `docker-ready` 331
- Server restarted during the run
- Docker runner restarted at job 20
- Running job containers at the end: none

| Sample | Guest RSS KiB | Docker RSS KiB | Guest FDs | Docker FDs | aflow volumes |
|---|---|---|---|---|---|
| Start | 13916 | 13232 | 9 | 8 | 4 |
| About 10 min | 16456 | 16216 | 9 | 9 | 4 |
| About 20 min | 16668 | 16320 | 9 | 9 | 4 |
| End | 16616 | 16296 | 9 | 9 | 4 |

RSS rose during warmup and then stayed near 16–17 MiB. File descriptors did not grow. Docker `system df` was the same at start and end. This is not a proof of zero leaks; it is the measured series for this run.

The soak script did not inject lease expiry. Lease expiry was proven separately.
