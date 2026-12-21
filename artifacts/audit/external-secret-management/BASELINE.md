# Baseline

- Repository: spektrium/Aproximity-Flow
- Baseline SHA: `43918af75005d62f7535d18518310f241f94e856` (PR #88)
- Schema on main: 33
- Runner protocol: 2
- Infisical was not implemented. Issue #13 tracks the integration.
- Secrets live in `variables`, sealed with AES-GCM `AFLOW_CREDENTIAL_KEY`.
- Delivery is `ForAttempt` after the lease commit, typed by `X-Aflow-Secret-Delivery: 1`.
- Protected refs, runners, environments, and trigger sources are enforced on the server.
- `go test ./...` and `go vet ./...` passed on the baseline SHA before this change.
- PostgreSQL in this environment: 16.16. CI uses 18.7. Node in this environment: 22.24.0. README asks for Node 24.
