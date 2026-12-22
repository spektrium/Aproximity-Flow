# Final readiness

Status: **NOT READY**

Base: `37ae0fc054687dbb08534a7b2a01560b61273c41`

The runner CLI, diagnostics, Docker persistence, DEB upgrade, live pipelines, and self-hosted Infisical delivery were exercised. The Definition of Done is not fully met.

## Done

- Interactive and non-interactive registration, including token file and environment.
- Doctor against a live server and Docker.
- DEB upgrade kept identity. Remove kept config. Purge removed idle identity.
- Docker restart and recreate kept identity. Jobs used host-visible volumes.
- YAML v1/v2/v3, artifacts, project storage, cancel, timeout, two runners.
- Runner crash and server restart during a job.
- Infisical self-hosted delivery and log masking.
- Local release dry-run without tag or publish.
- Integration rerun: 128 passed, 0 failed, 10 skipped. Follow-up Ansible, Terraform, and OpenTofu tests passed.
- systemd guest: install, missing-config skip, enroll, start, restart, stop, job, and guest restart.
- Live Ansible and OpenTofu pipelines succeeded.
- Network interruption during a job recovered. Lease expiry left the job `unknown`.
- Job container kill and a 16 MiB memory cap failed the job. A filled runner filesystem made doctor fail and blocked execution-state persistence.
- Built-in file secret delivery succeeded on a verified ref. Private data moved from the systemd guest runner to the Docker runner.
- The arm64 package installed in an arm64 Docker container.
- Docker daemon restart kept runner `dea4e93c` and a later job succeeded.

## Blockers

- Host reboot was not executed. The VM PID 1 is `tini`.
- Native arm64 hardware install was not executed.
- Infisical Cloud was not run.
- GitHub Actions must pass on the pull request before merge can be considered.

Do not merge on this report alone. Do not create a release or tag from this branch.
