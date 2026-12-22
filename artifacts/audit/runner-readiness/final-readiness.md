# Final readiness

PR: https://github.com/spektrium/Aproximity-Flow/pull/91

Base: `37ae0fc054687dbb08534a7b2a01560b61273c41`

This report covers the final-acceptance pass. Do not merge, tag, or publish from this report alone.

## Status split

- TECHNICAL MERGE READINESS: READY for code head `e3155274782c8b94cc505d7c3b69481159bf115e`. Required GitHub Actions on that head succeeded. This report commit is documentation only and must itself pass the same checks before merge.
- EXTERNAL ACCEPTANCE: INCOMPLETE. Guest OS reboot and Infisical Cloud were not executed. The GitHub `ubuntu-24.04-arm` rehearsal installed the arm64 DEB and passed the registered service check.
- RELEASE 0.4.0 READINESS: NOT READY. No tag, release, or publication was created.

## Targeted fixes after review

| Severity | Defect | Fix |
|---|---|---|
| High | The interactive wizard installed the unit and did not enable or start it. | `interactiveRegister` runs `systemctl enable --now` after a successful install. |
| High | `service install` wrote `/usr/local/bin` and an override unit even when the Debian package was present. | A packaged install keeps `/usr/bin/aproximity-runner` and the package unit, and removes a standalone override that pointed at `/usr/local/bin`. |
| High | Registration through root left `runner.lock` owned by root, and `adoptPackagedIdentity` ignored errors. | Ownership is applied to the config and state trees, including the lock, and a chown failure fails enrollment. |
| Medium | Preflight checked Docker as the invoking user, not as `aflow`. | The root wizard checks Docker as `aflow` and asks before adding that account to the `docker` group. |
| Medium | A saved `data_dir` was replaced by the packaged default. | Flags, then environment, then the saved configuration, then defaults. |
| Medium | Package postinst started every enabled unit, including one an operator had stopped. | `prerm` records `was-active`. `postinst` starts the unit only when that marker exists. |
| Medium | Compose restart `on-failure` did not bring the runner back after a daemon or host restart. | Production, development, trusted, and server-generated Compose use `unless-stopped`. |
| Medium | `health --live` did not check that the runner process was running. | Liveness requires the process lock. Readiness distinguishes missing registration, server loss, and protocol mismatch. |
| Medium | `update` skipped the idle check when `--data-dir` was absent, and it could replace the package binary. | Update requires a data directory, refuses a running runner that is not draining, and refuses `/usr/bin/aproximity-runner`. |
| Medium | The renew immediately before `docker.Launch` ignored `CancelRequested`. | A cancel on that renew records `canceled` and does not launch. |
| Low | `status` reported `busy false` when execution state could not be read. `logs` ignored bad arguments when `journalctl` existed. Registration hid the prompt error. Doctor refused an unconfigured runner before printing checks. Preflight dialed TCP directly and ignored the HTTP proxy. | Those commands now report the real failure. `logs` follows `--config`, `--data-dir`, and the matching environment variables. Doctor skips direct DNS when the runner transport uses a proxy. |

Guest lifecycle evidence: `evidence/lifecycle-final.json`. The wizard ran as `sudo aproximity-runner` in the systemd guest. The service became enabled and active, the lock and config were `0600 aflow`, the pipeline ran on that runner, and the upgraded process executable matched the installed package. This guest is not a reboot.

Docker restart evidence: `evidence/docker-lifecycle-final.json`. After `docker restart`, pipeline `42e5533e-e232-420b-9a1a-fdc624808bf3` succeeded on `docker-life-1797949195` with one attempt.

## Defects found in this pass

| Severity | Defect | Fix |
|---|---|---|
| High | A lost lease could leave the runner blocked and the job container running. | Quarantine stops the owned container, keeps `unknown-<attempt>.json`, and does not retry. Evidence: `evidence/lease-expiry-final.json`, `evidence/recovery-final.json`, `evidence/orphan-container-final.json`. |
| Medium | `service status` discarded `systemctl` output. | `cmd/runner/service.go` prints the unit status. Capture: `evidence/cli-final/service-status-final.txt`. |
| Medium | A missing config was reported as a permission failure. | `cmd/runner/main.go` returns `runner is not configured`. |
| Medium | Package upgrade left an enabled unit stopped. | `packaging/debian/prerm` records `was-active` only when the unit is active. `postinst` starts that unit and leaves a manually stopped enabled unit stopped. |
| Medium | After purge during a job, an exited container and workspace volume remained, and `doctor` looked only at running containers. | `doctor` now warns about leftover job containers and workspace volumes. Live WARN then PASS: `evidence/doctor-leftover-final.json`, `evidence/doctor-clean-final.json`. |
| Low | OpenAPI still advertised runner concurrency up to 20, while the server rejects any value other than 1. | `schemas/openapi.yaml` now allows only 1. Live create with concurrency 2 returned HTTP 400. |

No unresolved Critical or High security defect was confirmed in this pass.

## Lease recovery

After lease expiry the job becomes `unknown`. The runner does not retry it. A running or restarted process with the same identity stops the owned container, cleans owned resources when the attempt is fenced, and can take a later job. The original attempt stays lost and is not started again. Retry requires operator confirmation.

If the runner process is down, the job container can keep running until that runner returns or an operator stops the labeled container. The server cannot reach Docker on the runner host.

Crash restart recovered the same attempt. Pause across lease expiry left the job `unknown` and stopped the container. A dead runner left the container running until the same identity restarted and quarantined it.

## Concurrency

One protocol 2 process runs one job. The UI wizard sends concurrency 1. The server rejects any other value. The scheduler gives a protocol 2 runner one slot. Scale-out is separate runner instances with distinct identity, configuration, and data directories. A second Docker instance was registered, ran a tagged job, and kept its identity after recreate without the token mount.

## Update command

`aproximity-runner update` does not call apt, replace a Docker image, or restart systemd. It refuses `/usr/bin/aproximity-runner` and requires a data directory so an active job can be checked. A running runner must be draining before the binary is replaced. A local file is installed only when `--sha256` matches. A server download requires `--public-key`, a verified manifest signature, a matching protocol, and the artifact digest. Replacement is atomic and keeps the previous binary for `--rollback`. Unsigned download is refused. Diagnostic capture: `evidence/diagnostics-final.txt`.

## Checks executed

- `go test ./...`: PASS
- `go vet ./...`: PASS
- frontend typecheck, lint, Vitest 68, build: PASS
- `bash scripts/docs/check.sh`: PASS
- Integration on PostgreSQL 18.7 with Ansible, Terraform, OpenTofu, S3, and soak enabled: 115 top-level PASS, 0 FAIL, 0 SKIP. Evidence: `evidence/integration-head.json`.
- `TestRunnerSoak` workers=3 runs=100: PASS, 2m18s, 400 attempts, 0 duplicate attempts.
- Live 30-minute soak: 1803.2 s, 622 launched, 547 succeeded, 34 expected timeout failures, 41 canceled, 0 unexpected failures, both `docker-ready` and `systemd-guest`, server restart, Docker runner restart, no running job container at the end. Evidence: `evidence/soak-30m-final.json`.
- Self-hosted Infisical: 16/16 PASS on the rerun. Evidence: `evidence/infisical-e2e-head.txt`.
- DEB guest checks: idle upgrade, short and long active upgrade, remove, reinstall, purge with execution state, purge during a long job, clean purge. Evidence: `evidence/deb-final.json`.
- Docker checks: token absent, health without credentials, unregistered exit, job without socket, second instance, graceful restart, liveness during server outage, daemon restart. Evidence: `evidence/docker-final.json`.
- GitHub Actions on `e3155274782c8b94cc505d7c3b69481159bf115e`: `go`, `web`, `images`, `security`, `workflows`, `browser`, `verify`, `rehearsal / build`, `rehearsal / native (amd64, ubuntu-24.04)`, and `rehearsal / native (arm64, ubuntu-24.04-arm)` succeeded. `stable-rehearsal` was skipped because the branch is not `release/`. The arm64 job printed `registered-service=PASS`. Workflows: https://github.com/spektrium/Aproximity-Flow/actions/runs/51081264009 and https://github.com/spektrium/Aproximity-Flow/actions/runs/51081264069.

## Previously skipped integration tests

The earlier suite recorded 10 skips. None of those skips is counted as success. Each was rerun on this head:

| Test | Earlier skip reason | Environment used now | Result |
|---|---|---|---|
| `TestAnsibleFileSecretAndKnownHost` | `AFLOW_TEST_ANSIBLE_IMAGE` unset | `aflow-ssh:ci` | PASS, 37.45 s |
| `TestManagedInfrastructurePlanApproval/tofu` | tofu CLI unavailable | `/usr/local/bin/tofu` | PASS |
| `TestManagedInfrastructurePlanApproval/terraform` | terraform CLI unavailable | `/usr/local/bin/terraform` | PASS |
| `TestManagedInfrastructurePlanApproval/tofu-stale` | tofu CLI unavailable | `/usr/local/bin/tofu` | PASS |
| `TestManagedInfrastructurePlanApproval/tofu-manual` | tofu CLI unavailable | `/usr/local/bin/tofu` | PASS |
| `TestReleaseS3TLSUploadAndLocalMigration` | `AFLOW_TEST_S3_ENDPOINT` unset | TLS MinIO on `127.0.0.1:9443` | PASS |
| `TestRunnerSoak` | `AFLOW_SOAK_RUNNERS` unset | 3 workers, 100 runs | PASS |
| `TestManagedStateCLI/terraform` | terraform CLI not installed | `/usr/local/bin/terraform` | PASS |
| `TestManagedStateCLI/tofu` | tofu CLI not installed | `/usr/local/bin/tofu` | PASS |
| `TestManagedStateS3` | `AFLOW_TEST_S3_ENDPOINT` unset | TLS MinIO on `127.0.0.1:9443` | PASS |

## External blockers

- Guest OS reboot: BLOCKED. This VM has PID 1 `tini` and no `/dev/kvm`. The privileged systemd guest is not a reboot. Harness: `reboot-acceptance-harness.md`.
- Native ARM64: the GitHub `ubuntu-24.04-arm` rehearsal installed the arm64 DEB and printed `registered-service=PASS`. A separate hardware install outside that runner was not executed.
- Infisical Cloud US/EU: NOT RUN. No Cloud credentials were available. Self-hosted Infisical was exercised.

## Soak resources

Guest runner RSS moved from 13916 KiB to 16616 KiB and then stayed near 16.6 MiB. Docker runner RSS after its restart stayed near 16.3 MiB. File descriptors stayed at 9. Workspace volume count returned to 4. Docker disk usage was unchanged between the start and end samples. One RSS sample is not a leak proof; the sample series shows a warmup plateau rather than continued growth. A pre-existing exited container from an earlier runner, `aflow-job-6f8c1f82-5d76-4df5-b0fd-d086f3fd21d9`, was already present before the soak and was left in place.
