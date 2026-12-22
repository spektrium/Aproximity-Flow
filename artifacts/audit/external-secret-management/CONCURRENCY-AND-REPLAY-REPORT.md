# Concurrency and replay

The barrier tests stop a real resolution on a blocking HTTP server. They do not assert a mock return value in place of the grant path.

| Case | Test | Result |
| --- | --- | --- |
| Cancel while resolution is blocked | `TestExternalSecretBarrierCancel` | PASS |
| Lease expiry while resolution is blocked | `TestExternalSecretBarrierLeaseExpiry` | PASS |
| Runner revoke while resolution is blocked | `TestExternalSecretBarrierRunnerRevoke` | PASS |
| Project permission loss | `TestExternalSecretBarrierPermissionLoss` | PASS |
| Provider disable | `TestExternalSecretBarrierProviderDisable` | PASS |
| Mapping change | `TestExternalSecretBarrierMappingChange` | PASS |
| Network policy revision | `TestExternalSecretBarrierPolicyRevision` | PASS |
| Binding change | `TestExternalSecretBarrierBindingChange` | PASS |
| Concurrent rotation | `TestConcurrentRotationKeepsOneCredential` | PASS, one activate winner |
| Replay after value rotation | `TestExternalSecretReplayRejectsRotatedValue` | PASS |
| Partial delivery | `TestExternalSecretPartialDeliveryKeepsNoGrant` | PASS |
| Redact after mask loss | `TestExternalSecretRedactFailsClosedAfterMaskLoss` | PASS |

The full integration run exited 0 with 115 passed and 0 skipped. See `evidence/integration.json`.

Real runner reconnect after process restart is `runner-reconnect` in `evidence/real-infisical-e2e.json`.

A stale attempt or an unauthorized actor did not receive a secret in these tests.
