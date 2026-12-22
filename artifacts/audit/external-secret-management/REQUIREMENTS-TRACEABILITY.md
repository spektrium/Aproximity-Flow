# Requirements traceability

Commit with the security and barrier fixes: `24c9fe937d40183a0ebb536e0df14002f946f2c2`. UI fixes are in the following commit on `feature/external-secret-management`.

| Requirement | Result | Evidence |
| --- | --- | --- |
| Cancel between lease check and secret send | PASS | `TestExternalSecretBarrierCancel` in `evidence/integration.json` |
| Lease expiry during provider HTTP | PASS | `TestExternalSecretBarrierLeaseExpiry` |
| Runner revoke and reconnect | PASS | `TestExternalSecretBarrierRunnerRevoke`; real reconnect in `evidence/real-infisical-e2e.json` |
| Mapping or ACL change during resolution | PASS | `TestExternalSecretBarrierMappingChange`, `TestExternalSecretBarrierPermissionLoss`, `TestExternalSecretBarrierBindingChange` |
| Network policy change | PASS | `TestExternalSecretBarrierPolicyRevision` |
| Concurrent StageRotation and ActivateRotation | PASS | `TestConcurrentRotationKeepsOneCredential` |
| Replay after Infisical value change | PASS | `TestExternalSecretReplayRejectsRotatedValue`; real `value-rotation` |
| Server restart loses in-memory masks | PASS, fail closed | After restart, `GET /api/v1/attempts/{id}/logs` returned 500 and no secret text |
| Partial delivery keeps masks | PASS | `TestExternalSecretPartialDeliveryKeepsNoGrant` |
| Foreign organization cannot read a value | PASS | `TestExternalSecretACLMatrix` |
| SSRF, proxy, DNS, redirect, IPv4/IPv6, metadata | PASS | `internal/secretprovider` network tests, including `2001:db8::/32` and `100::/64` |
| Real self-hosted Infisical lifecycle | PASS | `evidence/real-infisical-e2e.json` |
| Ansible, OpenTofu, registry | PASS | same file |
| Two organizations and listed roles | PASS | `TestExternalSecretACLMatrix` |
| `go test ./...`, `go vet ./...`, race | PASS | `evidence/go-test.txt`, `evidence/go-vet.txt`, `evidence/go-race.txt` |
| Full integration suite, one run | PASS with skips | 112 passed, 0 failed, 3 skipped. Skips are not PASS |
| Frontend typecheck, lint, Vitest, build | PASS | `evidence/frontend-*.txt`; 68 Vitest tests |
| Playwright | PASS | `evidence/playwright.txt` and `evidence/playwright-after-ui.txt`, 40 passed in each run |
| Migration upgrade and rollback | PASS | `TestMigrationReadinessRollback`, `TestUpgradeFromV031TagKeepsHistory`, `TestSchema31UpgradeAndHierarchyRestore` |
| Backup and restore of a database with providers | PASS | Restored server on `127.0.0.1:18081` logged in, listed 1 provider, and `POST .../test` returned 200. Dump did not contain the lab secret values or the client secret |
| Load 10/50/100 | PASS | `evidence/load.json` |
| Visual acceptance | PASS after fixes | `VISUAL-ACCEPTANCE.md` and `evidence/screens/` |
| Infisical Cloud US/EU | NOT RUN | No real cloud account |
| S3 upload and managed state | NOT RUN | `AFLOW_TEST_S3_ENDPOINT` unset; tests skipped |
| Runner soak | NOT RUN | `AFLOW_SOAK_RUNNERS` unset; test skipped |
