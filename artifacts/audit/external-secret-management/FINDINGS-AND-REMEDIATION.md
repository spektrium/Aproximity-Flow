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

## Partially checked against Infisical v0.167.29

`sudo docker pull infisical/infisical:v0.167.29` succeeded. Digest `sha256:f734ecff139662a9fe37af530706fda2cbef8510ddd35a360ef427a71385542a`. A lab instance answered `/api/status` and `/api/docs/json`. `go test -tags infisical -run TestInfisicalLiveContract ./internal/secretprovider` exited 0 against that instance: Universal Auth, identity details, project list, one root secret, one multiline secret under `/deploy`, folder listing, a missing key, and a project the identity cannot access. Metadata listing uses `viewSecretValue=false`. This instance returns the placeholder `<hidden-by-infisical>` rather than the value.

That run does not create a Flow provider, mapping, or pipeline, and it does not execute a runner job. It is not the Phase 12 merge gate.

## Not closed

The Flow product end-to-end against Infisical, Infisical Cloud, the full integration package in one run, load tests at 10/50/100 jobs, visual acceptance, the full ACL matrix, and barrier tests for every revoke race are not done. Those remain merge blockers. See `KNOWN-LIMITATIONS.md`, `REAL-INFISICAL-E2E.md`, and `OWNER-CHECKLIST.md`.

PR merge readiness stays NOT READY. Release 0.4.0 stays NOT READY.
