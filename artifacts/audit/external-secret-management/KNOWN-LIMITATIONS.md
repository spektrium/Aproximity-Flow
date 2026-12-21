# Known limitations

- Infisical Cloud acceptance is NOT RUN. No safe cloud test account was available. Self-hosted acceptance is tracked separately in TEST-REPORT.
- Version pinning is not exposed on bindings.
- Optional secret semantics were not added.
- In-memory server masks are lost on process restart.
- Go memory is not guaranteed to be wiped.
- A trusted pipeline can exfiltrate secrets it is allowed to receive.
- One shared machine identity has the blast radius of every Infisical permission it holds.
- Dynamic secrets, remote value rotation, and bidirectional sync are out of scope.
- Other external providers are not implemented.
