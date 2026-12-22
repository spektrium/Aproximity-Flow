# E2E matrix

Statuses: PASS, FAIL, BLOCKED, SKIP. A row is PASS only when the scenario was executed.

Evidence lives in `evidence/`.

## Live CLI and registration

| Test ID | Environment | Scenario | Expected | Actual | Result | Evidence |
|---|---|---|---|---|---|---|
| CLI-PTY | linux-amd64 tty | First launch | Banner and registration prompt | Banner, not registered, Server URL | PASS | pty-first-run.txt |
| CLI-HELP | linux-amd64 | Global help | Commands and examples | help exit 0 | PASS | cli-help-now.txt |
| CLI-NOCOLOR | linux-amd64 | NO_COLOR | No ANSI | plain | PASS | remaining-e2e.json |
| CLI-DUMB-JSON | TERM=dumb | Doctor JSON | No ANSI, FAIL | exit 1 JSON | PASS | remaining-e2e.json |
| CLI-UNKNOWN | linux-amd64 | Unknown command | exit 2 | unknown command | PASS | remaining-e2e.json |
| REG-INVALID | linux-amd64 | Invalid token | non-zero, no leak | invalid registration token | PASS | live-e2e.json |
| REG-UNREACH | linux-amd64 | Unreachable server | connection failure | connection refused | PASS | live-e2e.json |
| REG-OK | linux-amd64 | Non-interactive enroll | enrolled | enrolled | PASS | live-e2e.json |
| REG-REPEAT | linux-amd64 | Repeat enroll | already_enrolled | already_enrolled | PASS | live-e2e.json |
| REG-TOKENFILE | linux-amd64 | Token file | enrolled, no leak | enrolled | PASS | remaining-e2e.json |
| REG-ENV | linux-amd64 | register from environment | no prompt | enrolled | PASS | remaining-e2e.json |
| TLS-NOCA | linux-amd64 | HTTPS without CA | verification failed | TLS certificate verification failed | PASS | remaining-e2e.json |
| TLS-CA | linux-amd64 | Custom CA, dummy token | invalid token | invalid registration token | PASS | remaining-e2e.json |
| DOC-LIVE | linux-amd64 | Doctor live | exit 0 | exit 0 | PASS | doctor-live.json |
| DOC-FAIL | linux-amd64 | Doctor unreachable | FAIL | FAIL | PASS | doctor-fail.txt |
| CFG-MASK | linux-amd64 | config show | masked | masked | PASS | live-e2e.json |

## Docker and DEB

| Test ID | Environment | Scenario | Expected | Actual | Result | Evidence |
|---|---|---|---|---|---|---|
| DOC-START | docker | Token-file first start | container starts | started | PASS | docker-deb-e2e.json |
| DOC-IDENTITY | docker | Persistent identity | runner id | dea4e93c-994f-4d44-97fd-4aeb86f1bbad | PASS | docker-deb-e2e.json |
| DOC-HEALTH | docker | live/ready | healthy | healthy | PASS | docker-deb-e2e.json |
| DOC-JOB | docker | Real job | succeeded | succeeded | PASS | docker-deb-e2e.json |
| DOC-VOLUME | docker+host | Workspace volume | host volume | aflow volumes observed | PASS | docker-deb-e2e.json |
| DOC-RESTART | docker | Restart | same identity | same id | PASS | docker-deb-e2e.json |
| DOC-RECREATE | docker | Recreate | same identity | same id | PASS | docker-deb-e2e.json |
| DOC-STOP | docker | Graceful stop | exit 0 | 0 | PASS | docker-deb-e2e.json |
| DOC-NOCONF | docker | Unregistered | non-zero | exit 2 | PASS | docker-deb-e2e.json |
| DEB-UPGRADE | deb | 0.0.1 to 0.0.2 | identity kept | checksum unchanged | PASS | packaging-review.md |
| DEB-REMOVE | deb | remove | config kept | kept | PASS | docker-deb-e2e.json |
| DEB-PURGE | deb | purge idle | identity removed | removed | PASS | docker-deb-e2e.json |
| SYSTEMD | systemd guest | service lifecycle | start/stop/restart | active after enroll, restart, and guest restart | PASS | systemd-acceptance.txt |
| SYSTEMD-JOB | systemd guest | real job | succeeded | de92f6b6 succeeded | PASS | systemd-acceptance.txt |
| HOST-REBOOT | linux | host reboot | service returns | VM reboot is not available | BLOCKED | environment |
| ARM64-QEMU | qemu-user | arm64 binary | version prints | 0.0.3-dev | PASS | followup-e2e.txt |
| ARM64-DOCKER | linux-arm64 docker | dpkg install under binfmt | package installs | 0.0.3-dev | PASS | fault-e2e.json |
| ARM64-NATIVE | linux-arm64 | native hardware install | package installs | amd64 host | BLOCKED | environment |

## Runtime and pipelines

| Test ID | Environment | Scenario | Expected | Actual | Result | Evidence |
|---|---|---|---|---|---|---|
| JOB-V1 | docker | v1 job | succeeded | succeeded | PASS | remaining-e2e.json |
| JOB-V2 | docker | v2 job | succeeded | succeeded | PASS | remaining-e2e.json |
| JOB-V3 | docker | v3 outputs | succeeded | succeeded | PASS | remaining-e2e.json |
| JOB-STORAGE | docker | project storage | succeeded | publish and verify succeeded | PASS | remaining-e2e.json |
| JOB-ARTIFACT | docker | artifacts | succeeded | succeeded | PASS | remaining-e2e.json |
| JOB-CANCEL | docker | cancel | canceled | canceled | PASS | remaining-e2e.json |
| JOB-TIMEOUT | docker | timeout | failed | failed | PASS | remaining-e2e.json |
| JOB-MULTI | docker | two runners | succeeded | succeeded | PASS | remaining-e2e.json |
| RUN-CRASH | docker | runner kill and restart | job finishes | succeeded | PASS | remaining-e2e.json |
| SRV-RESTART | docker | server restart during job | job finishes | succeeded | PASS | remaining-e2e.json |
| RUN-LOCK | linux | second process | lock error | locked | PASS | remaining-e2e.json |
| DRAIN | linux | local drain | draining true | true | PASS | remaining-e2e.json |
| STOP | linux | SIGTERM | process exits | 0 | PASS | live-e2e.json |
| SOAK-SEQ | docker | 8 sequential jobs | 8 succeeded | 8/8 | PASS | remaining-e2e.json |
| JOB-ANSIBLE | docker | Ansible | succeeded | live pipeline 60db9092 succeeded | PASS | followup-e2e.txt |
| JOB-TOFU | docker | OpenTofu | succeeded | live pipeline 9bb6b565 succeeded | PASS | followup-e2e.txt |
| JOB-SSH | docker | SSH via Ansible | succeeded | TestAnsibleFileSecretAndKnownHost PASS | PASS | followup-e2e.txt |
| NET-INTERRUPT | linux | API drop during job | job finishes | 60fc37d7 succeeded | PASS | followup-e2e.txt |
| LEASE-EXPIRE | linux | freeze runner 130s | unknown, no stale overwrite | fffe149d unknown | PASS | followup-e2e.txt |
| JOB-KILL | docker | kill job container | failed | 7bb18309 failed | PASS | fault-e2e.json |
| JOB-OOM | docker | 16 MiB memory cap | failed | 651b0be3 failed | PASS | fault-e2e.json |
| JOB-FILESEC | gitea+docker | file secret on verified ref | succeeded, masked | a3bb8503 succeeded | PASS | fault-followup.json |
| JOB-XFER | two runners | private data | succeeded | 305ec595 systemd then docker | PASS | fault-followup.json |
| DOCKER-DOWN | linux | missing Docker socket | job does not succeed | runner waited, job stayed queued | PASS | fault-e2e.json |
| DISK-FULL | linux | 8 MiB tmpfs filled | doctor FAIL or persist error | doctor exit 1, persist error | PASS | fault-e2e.json |
| DAEMON-RESTART | docker | daemon restart | identity kept, job runs | dea4e93c kept, ef47fb51 succeeded | PASS | daemon-restart.txt |
| CLI-VERIFY | linux | verify alias | doctor JSON | exit 0 | PASS | fault-e2e.json |
| INF-JOB | Infisical | env and file delivery | succeeded, masked | 16/16 PASS | PASS | infisical-e2e.json |
| INFISICAL-CLOUD | cloud | Cloud US/EU | live delivery | no credentials | BLOCKED | environment |
| SEC-UNAUTH | linux | bad token | rejected | rejected | PASS | remaining-e2e.json |
| SEC-SOCKET | docker | no job socket | succeeded | succeeded | PASS | remaining-e2e.json |
| UI-ONBOARD | browser | runner wizard | DEB/Docker instructions | install text and hints visible | PASS | ui-runner-wizard-install.png |

## Integration suite

The earlier suite recorded 128 passed, 0 failed, and 10 skipped. Those skips are not successes. The final rerun on PostgreSQL 18.7 enabled Ansible, Terraform, OpenTofu, S3, and soak: **115 top-level PASS, 0 FAIL, 0 SKIP**. Evidence: `evidence/integration-head.json`.

| Test | Earlier skip | Final result |
|---|---|---|
| `TestAnsibleFileSecretAndKnownHost` | `AFLOW_TEST_ANSIBLE_IMAGE` unset | PASS |
| `TestManagedInfrastructurePlanApproval/tofu` | tofu CLI unavailable | PASS |
| `TestManagedInfrastructurePlanApproval/terraform` | terraform CLI unavailable | PASS |
| `TestManagedInfrastructurePlanApproval/tofu-stale` | tofu CLI unavailable | PASS |
| `TestManagedInfrastructurePlanApproval/tofu-manual` | tofu CLI unavailable | PASS |
| `TestReleaseS3TLSUploadAndLocalMigration` | S3 endpoint unset | PASS |
| `TestRunnerSoak` | `AFLOW_SOAK_RUNNERS` unset | PASS, 3 workers, 100 runs |
| `TestManagedStateCLI/terraform` | terraform CLI not installed | PASS |
| `TestManagedStateCLI/tofu` | tofu CLI not installed | PASS |
| `TestManagedStateS3` | S3 endpoint unset | PASS |

## Final live rows

| Test ID | Environment | Scenario | Result | Evidence |
|---|---|---|---|---|
| LEASE-QUARANTINE | docker | lease expiry | PASS, job `unknown`, container stopped, next job succeeded, one attempt | lease-expiry-final.json |
| CRASH-RECOVER | docker | kill runner during job | PASS, same attempt recovered | recovery-final.json |
| ORPHAN-CONTAINER | docker | runner down across lease expiry | PASS, restart quarantined the container | orphan-container-final.json |
| SOAK-30M | docker + systemd guest | 30 minutes, cancel, timeout, artifacts, logs, restarts | PASS | soak-30m-final.json |
| DEB-UPGRADE-ACTIVE | systemd guest | upgrade during a long job | PASS, same attempt succeeded | deb-final.json |
| DEB-PURGE-ACTIVE | systemd guest | purge during a long job | PASS, identity kept, job `unknown`, one attempt | deb-final.json |
| DEB-REBOOT | real VM | guest OS reboot | BLOCKED | reboot-acceptance-harness.md |
| DOCKER-FINAL | docker | token, health, second instance, daemon restart | PASS | docker-final.json |
| INF-SELFHOST | Infisical self-hosted | delivery and masking | PASS, 16/16 | infisical-e2e-head.txt |
| INFISICAL-CLOUD | Cloud US/EU | live delivery | BLOCKED | no Cloud credentials |
| ARM64-NATIVE | native arm64 host | package install | BLOCKED | emulation only |

Host reboot was not executed.
