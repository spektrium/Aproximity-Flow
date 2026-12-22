# Compatibility matrix

Contract source: `docs/pipeline/capability-matrix.md`. This task did not add YAML features.

| Capability | Contract | This acceptance |
|---|---|---|
| YAML v1 shell job | Implemented | Live PASS |
| YAML v2 manual job | Implemented | Live PASS |
| YAML v3 outputs | Implemented | Live PASS |
| Artifacts | Implemented | Live PASS |
| Project storage | Implemented, object must exist first | Live PASS after creating `infrastructure/inventory` |
| Cancel | Implemented | Live PASS |
| Timeout | Implemented | Live PASS, job failed as expected |
| Docker executor | Implemented | Live PASS |
| Docker socket in ordinary jobs | Denied | Live PASS |
| Two runners, two jobs | Implemented | Live PASS |
| Private data across systemd and Docker runners | Implemented | Live PASS, generate on `systemd-guest`, verify on `docker-ready` |
| File secret | Implemented, verified ref required | Live PASS on `refs/heads/main`; manual launch without a ref refused delivery |
| SSH | Exercised by the Ansible SSH integration test | PASS |
| Ansible | Live v3 playbook on `aflow-ssh:ci` | PASS |
| OpenTofu | Live v3 init and validate | PASS |
| Terraform | Managed plan and state CLI tests | PASS |
| Infisical self-hosted | Implemented | Live PASS, 16/16 |
| Infisical Cloud | External | BLOCKED |
| Protected execution | Server-side | Existing integration tests; not weakened |
| Manual job without verified ref | `manual_without_ref` | Observed; secrets require a verified ref |

Unsupported settings continue to fail in the compiler or stay queued for a capable runner. This change did not add silent ignores.
