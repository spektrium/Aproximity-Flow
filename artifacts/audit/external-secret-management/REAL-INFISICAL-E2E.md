# Real Infisical end-to-end

Verdict: PASS for the self-hosted lab lifecycle. Cloud US and Cloud EU remain NOT RUN.

## Environment

- Infisical `infisical/infisical:v0.167.29`, digest `sha256:f734ecff139662a9fe37af530706fda2cbef8510ddd35a360ef427a71385542a`, `http://127.0.0.1:8085`
- Flow Server schema 35 on `http://127.0.0.1:18080`
- Flow Runner protocol 2, ordinary runner, Docker executor
- Gitea `1.22` so the manual launch resolves `refs/heads/main` and receives trust `ref_not_protected`. A manual run without a ref stays `manual_without_ref` and does not receive secrets.
- Lab secret policy: `protected_refs_only=false`, `protected_runners_only=false`
- Commands and image digests: `evidence/COMMANDS.md`
- Machine-readable result: `evidence/real-infisical-e2e.json`

## Lifecycle

| Step | Result |
| --- | --- |
| Create provider through Flow API | PASS |
| Test connection | PASS |
| Project mapping | PASS |
| External secret bindings | PASS |
| Pipeline v1 | PASS |
| Pipeline v2 | PASS |
| Pipeline v3 with explicit secret scope | PASS |
| Environment and file delivery | PASS |
| Multiline file secret | PASS |
| Manual job after the Infisical value changed | PASS |
| Runner reconnect | PASS |
| Provider disable | PASS, job failed |
| Infisical stop | PASS, job failed |
| Infisical start and recovery | PASS |
| Ansible | PASS |
| OpenTofu | PASS |
| Registry login with the delivered password | PASS |
| New attempt after value rotation | PASS |
| Runner revoke | PASS |
| Plaintext absent from dump, logs, and artifacts | PASS |

Cloud acceptance was not replaced with a mock.
