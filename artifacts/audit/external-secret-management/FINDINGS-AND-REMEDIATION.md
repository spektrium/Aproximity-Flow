# Findings and remediation

Baseline main: `43918af75005d62f7535d18518310f241f94e856`.

The findings below were rechecked on `e82f2220a271a997675dbe8e1c08be3e356a7b6c` before this remediation. That commit only changed the system-status browser assertion from schema 33 to 34. The security findings were still present.

## Fixed in this change

| ID | Defect | Remediation | Evidence |
| --- | --- | --- | --- |
| AFSEC-01 | v3 resolved every external alias before filtering the assignment | Attempt scope is taken from the compiled plan. Only selected aliases are fetched. | `tests/integration/external_resolution_scope_test.go` (`TestV3ResolvesOnlyRequestedExternalAlias`) |
| AFSEC-02 | Provider HTTP client used `ProxyFromEnvironment` | Proxy is disabled. Destination checks apply to the dialed address. | `TestTransportDoesNotUseEnvironmentProxy` |
| AFSEC-03 | Metadata protection covered two addresses and link-local could pass a private-network allow | Metadata, link-local, multicast, unspecified, and documentation ranges are denied even when private networks are allowed. IPv6 zone identifiers are rejected. | `TestAddressClassDeniesMetadataAndLinkLocal` |
| AFSEC-04 | `abandonGrant` ignored cleanup errors, used the caller context, and could fail a running replay | Cleanup uses a bounded background context, returns the error, and finishes only a still-leased attempt with the same epoch and runner. | Code in `internal/engine/store.go`; unit package tests pass. A barrier matrix of every revoke race is not complete. |
| AFSEC-05 | Token cache and store fields were initialized lazily | Store fields use `sync.Once`. Cache entries carry a generation. Invalidate closes waiters and drops idle connections. A stale refresh is not stored. | `TestTokenCacheSingleflight`, `TestTokenCacheDropsRefreshInterruptedByInvalidate`, `go test -race` |
| AFSEC-06 | Rotation activation was not compare-and-swap | Activation updates only the probed candidate and revision. A conflicting candidate returns conflict. Endpoint or CA edits do not reuse the stored Client Secret. | Code in `internal/secretprovider/store.go`. Concurrent rotation integration is not complete. |
| AFSEC-07 | Delivery fingerprint was plain SHA-256 and the insert was not atomic | HMAC-SHA256 with the credential key, attempt id, and alias. `INSERT ... ON CONFLICT DO UPDATE ... RETURNING` keeps the first digest. | `TestDeliveryDigestIsKeyed` |
| AFSEC-08 | Log masks selected null ciphertext of external rows | Builtin ciphertext is selected only when `source_type = 'builtin'`. Job outputs also receive in-memory external masks and fail closed when a delivery exists but the masks are gone. | SQL and `DeliveryMasks`. A mixed-project log integration run is not complete. |
| AFSEC-09 | Secret references were expanded | `expandSecretReferences=false` and `includeImports=false`. | `TestInfisicalLoginAndResolve` |

Network policy changes increment schema 35 `revision` and drop cached sessions.

## Later delivery fixes

Commit `24c9fe937d40183a0ebb536e0df14002f946f2c2` closed the remaining delivery races: cancel and lease recheck before grant, binding recheck, StageRotation refusal when origin or CA changes without a new client secret, denial of IPv6 `2001:db8::/32` and `100::/64`, and fail-closed log reads after in-memory masks are gone. Barrier and ACL tests are listed in `CONCURRENCY-AND-REPLAY-REPORT.md`.

## Checked against Infisical v0.167.29

`sudo docker pull infisical/infisical:v0.167.29` succeeded. Digest `sha256:f734ecff139662a9fe37af530706fda2cbef8510ddd35a360ef427a71385542a`. The adapter contract and a Flow Server plus Runner lifecycle against that instance are recorded in `REAL-INFISICAL-E2E.md` and `evidence/real-infisical-e2e.json`.

## Still open

GitHub Actions on `f7fbb249e58d429f8e49a834def6b3140e4bff87` passed, including browser. The local full integration run passed 115 tests with 0 skips, including S3 TLS and runner soak. The empty provider list was checked in the browser. Infisical Cloud US and Cloud EU are NOT RUN. See `MERGE-READINESS.md`.

PR merge readiness stays NOT READY. Release 0.4.0 stays NOT READY.
