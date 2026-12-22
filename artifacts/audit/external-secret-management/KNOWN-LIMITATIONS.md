# Known limitations

- Infisical Cloud acceptance is NOT RUN. No safe cloud test account was available.
- The adapter contract and a Flow Server plus Runner lifecycle were checked against self-hosted Infisical v0.167.29. See `REAL-INFISICAL-E2E.md`.
- Version pinning is not exposed on bindings.
- Optional secret semantics were not added.
- In-memory server masks are kept for 15 minutes and are lost on process restart. Job outputs then fail closed if a delivery fingerprint exists and the masks are gone. Runner-side masking still applies to the runner's own logs.
- GitHub Actions on `f7fbb249e58d429f8e49a834def6b3140e4bff87` passed. The later evidence commit still needs its own CI result. Infisical Cloud US and Cloud EU remain NOT RUN.
- Go memory is not guaranteed to be wiped.
- A trusted pipeline can exfiltrate secrets it is allowed to receive.
- One shared machine identity has the blast radius of every Infisical permission it holds.
- Dynamic secrets, remote value rotation, and bidirectional sync are out of scope.
- Other external providers are not implemented.
