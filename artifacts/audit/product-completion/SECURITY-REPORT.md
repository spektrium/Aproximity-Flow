# Security report

Baseline: `d04c4ac894fb63200940c959c15a4727966e2d25`.

## What was rechecked

- Deny by default remains. Unknown permissions return false.
- Platform admin does not read a foreign project. `TestForeignOrganizationProjectIsHidden` creates two organizations and asserts both directions.
- Play/Retry operator revocation blocks lease. `TestPlayOperatorRevocationBlocksLease`.
- Environment grants do not return after project re-grant. `TestEnvironmentGrantDoesNotReturnAfterProjectRegrant`.
- Group manager does not receive secrets, state, or protected run. `TestGroupManagerIsNotProjectMaintainer`.
- Custom roles cannot receive `runner.manage`. `TestExpandedCustomRoleAndRejectedSystemGrant`.
- Log reads stop after project revoke. `TestLogsStopAfterProjectRevoke`. SSE rechecks on each poll through `logs.Store.Read`.
- Queued initiator revocation remains covered by `TestQueuedAccessRevocation` and `TestStartRechecksRevokedInitiator`.
- Last organization owner and last platform admin protections remain in existing hierarchy tests.
- Secret values are not a permission. System audit export omits secret material and requires platform admin. Project audit requires `audit.read` and stays inside that project. `TestProjectAuditStaysScoped`.
- Delegated environment and audit grants survive resolve. `TestResolvedCatalogKeepsEnvironmentAndAuditGrants`.
- Retry uses the current operator. `TestRetryUsesTheNewOperatorForDeploy`.
- The last hierarchical source revoke clears leftover environment grants. `TestHierarchyActorOperationScopeMatrix`.
- Pull request runs stay untrusted if a caller creates one through the API. Automatic PR delivery is still absent.

## Runtime authorization model

- Pipeline initiator: `pipeline_runs.created_by`.
- Trigger identity: webhook or schedule actor stored on the run.
- Manual operator / retry operator: `job_runs.operator_id` with action `play` or `retry`.
- Approval actor: existing approval records.
- Execution identity: runner lease and fencing epoch.

Rights are rechecked at queue, Play/Retry, approval, lease, Start, credential issue, and protected deploy. A started attempt keeps its lease until cancel, revoke handling, or expiry. External side effects already performed are not undone.

## Remaining security gaps

- Custom roles still include implicit Viewer read.
- Hierarchy stays off by default after the acceptance matrix passed.
- Live GHCR publication and a long-lived browser SSE revoke were not executed.
- Live SSE after revoke was checked at the store Read boundary, not as a long-lived browser stream.
- Temporary state and storage credentials after revoke rely on existing credential expiry and revalidation tests; a dedicated two-organization credential theft suite was not added.
- Infisical is not implemented.

## Verdict input

Security readiness is PARTIAL until live publication checks are accepted and the owner reviews the hierarchy matrix.
