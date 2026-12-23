# Test results

Base SHA: `3bb374886eb1d9f4c27648dfd98abec5f115348c`.

| Check | Result |
|---|---|
| `gofmt` | clean |
| `go test ./...` | pass |
| `go vet ./...` | pass |
| `go test -race ./internal/engine ./internal/agent` | pass |
| `go test -timeout 40m -tags=integration ./tests/integration` | `ok tests/integration 409.249s` |
| `TestManagedInfrastructurePlanApproval` and `TestOpenTofuLocalStatePlanAndApply` with OpenTofu 1.10.8 | pass |
| Terraform subtest of managed plan approval | skipped, Terraform CLI is not installed |
| Frontend typecheck, lint, Vitest | pass, 76 tests |
| Frontend production build | pass |
| `make web-api` then schema unchanged after regeneration | pass |
| `scripts/docs/check.sh` | pass |
| Playwright against the production build | 40 passed |

Local visual run, not a Proxmox E2E:

- Run #16 planned with OpenTofu 1.10.8, published an allowlisted review, was approved by a second user, and applied.
- Run #17 showed the plan-running note.
- Run #18 showed a delete of `terraform_data.proof` and the destructive notice.

Real Proxmox was not used.
