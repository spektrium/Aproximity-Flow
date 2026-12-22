# Known limitations

- One job per runner process. Concurrency greater than 1 is a server assignment; this process still runs one lease at a time.
- Exactly-once execution is not guaranteed. Leases, fencing, and the local journal prevent a stale attempt from replacing a newer result. A crash can leave an attempt `unknown` until recovery.
- The runner needs Docker. Access to the Docker socket is host-level privilege.
- HTTP is refused unless both the runner and the server explicitly allow it.
- Interactive registration is Linux TTY only. Other platforms use `--token-stdin`.
- Doctor does not send a heartbeat. Last-seen is observed after `run`.
- `apt` upgrade interrupts a running job with SIGTERM and a 60 second drain.
- Purge keeps identity when execution state or spool logs remain.
- The VM PID 1 is `tini`. systemd lifecycle was executed in a privileged Ubuntu guest with systemd as PID 1. Host reboot was not available.
- Native arm64 hardware installation was not executed. The arm64 package installed in a Docker arm64 container under binfmt, and the arm64 binary printed its version under qemu-user.
- After lease expiry the job becomes `unknown`. The runner exits with `assignment ownership could not be confirmed` and keeps `execution.json`. A restart preserves that stale assignment until an operator inspects it.
- Infisical Cloud was not run.
- GitHub Actions for this branch are accepted only after the pull request checks finish.
- Release 0.4.0 is not tagged or published by this work.
