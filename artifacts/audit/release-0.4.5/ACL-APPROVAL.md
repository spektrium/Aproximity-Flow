# ACL and approval

## Approval

- API remains the authority. Author self-approval returned 403. Observer approval returned 403. Reviewer approval succeeded. A second decision returned 409.
- Playwright: `author, reviewer and observer decide a pending approval from the run inspector` and `reviewer rejection stays on the run and blocks a second decision` passed in the full suite (42 passed).
- Inspector keeps a localized context error and ignores stale responses.
- Not covered by a new Playwright case: two-reviewer quorum, concurrent approve/reject, live role revocation, expiry, and a delayed response.

## ACL

- `team_access` is computed on the server for owner/admin, a manager binding, or `group.manage`.
- Teams navigation uses that flag, so a manager is not required to have a project first.
- No cross-tenant leak was demonstrated in this pass. Direct API denial remains the authority; the UI does not grant access by hiding a link.
- Organization creation API is unchanged. Explicit single-tenant mode is left for 0.5.0.
- Dedicated integration coverage for an empty delegated group, multi-org outsider, and search isolation was not added as new named tests in this pass. Existing identity and engine integration tests passed as part of `go test -tags=integration ./tests/integration`.

## Result

P1 inspector consistency is fixed. Broader approval and empty-group integration cases listed above remain incomplete, so this section is not a full PASS for the requested E2E matrix.
