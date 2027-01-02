# Операции HTTP API

Таблица сформирована из [OpenAPI](../../schemas/openapi.yaml). Пути приведены с префиксами маршрутов сервера. Проверьте аутентификацию, запрос и схему ответа в OpenAPI. [Введение в API](../portal/api.md)

| Метод и путь | Операция | Назначение | Ответы в контракте |
|---|---|---|---|
| `GET /api/v1/admin/audit` | `auditEvents` | — | 200, 400, 401, 403 |
| `GET /api/v1/admin/secret-provider-metrics` | `getSecretProviderMetrics` | Low-cardinality provider counters | 200 |
| `GET /api/v1/admin/secret-provider-network-policy` | `getSecretProviderNetworkPolicy` | Platform outbound policy for secret providers | 200 |
| `PUT /api/v1/admin/secret-provider-network-policy` | `setSecretProviderNetworkPolicy` | Replace the platform outbound policy | 200 |
| `POST /api/v1/approvals/{id}` | `decideApproval` | Approve, reject, or revoke | 204 |
| `GET /api/v1/attention` | `listAttention` | List visible jobs and runs that need a person | 200, 400 |
| `GET /api/v1/auth/bootstrap` | `getBootstrap` | Whether first-run setup is still required | 200 |
| `POST /api/v1/auth/bootstrap` | `bootstrap` | Create the first administrator | 201, 401, 403, 404, 409 |
| `GET /api/v1/auth/csrf` | `issueCSRF` | Issue a CSRF token | 200 |
| `POST /api/v1/auth/login` | `login` | Start a session | 200, 401, 403, 429 |
| `POST /api/v1/auth/logout` | `logout` | Revoke the current session | 204, 401 |
| `GET /api/v1/auth/me` | `getMe` | Current user | 200, 401 |
| `PATCH /api/v1/auth/me` | `updateMe` | Change the display name | 200 |
| `POST /api/v1/auth/password` | `changePassword` | Change password and rotate the session | 200 |
| `GET /api/v1/auth/sessions` | `listSessions` | List the caller's sessions | 200 |
| `POST /api/v1/auth/sessions/{id}/revoke` | `revokeSession` | — | 204 |
| `GET /api/v1/environments/{id}` | `getEnvironment` | Read one environment | 200 |
| `PATCH /api/v1/environments/{id}` | `updateEnvironment` | Update an environment | 200 |
| `GET /api/v1/environments/{id}/access` | `listEnvironmentAccess` | List environment permissions | 200 |
| `PUT /api/v1/environments/{id}/access` | `setEnvironmentAccess` | Replace environment permissions | 204 |
| `POST /api/v1/environments/{id}/archive` | `archiveEnvironment` | Archive an environment | 204 |
| `GET /api/v1/environments/{id}/deployments` | `listDeployments` | Deployment history | 200 |
| `POST /api/v1/environments/{id}/rollback` | `rollbackDeployment` | Start a rollback from a successful deployment in this environment | 202 |
| `GET /api/v1/environments/{id}/variables` | `listEnvironmentVariables` | List environment variable names. Values are returned only with environment or secret manage permission. Protected values are never returned | 200 |
| `PUT /api/v1/environments/{id}/variables` | `putEnvironmentVariable` | Store a scoped environment variable | 204 |
| `GET /api/v1/features` | `listFeatures` | List capabilities in this build | 200, 500 |
| `GET /api/v1/instance/storage` | `getArtifactStorage` | Active storage backend and usage by class | 200 |
| `POST /api/v1/instance/storage/migrate` | `migrateArtifactStorage` | Copy local artifacts to S3 | 200 |
| `GET /api/v1/instance/trust` | `getTrustBundle` | Instance trust bundle | 200 |
| `PUT /api/v1/instance/trust` | `setTrustBundle` | Update instance trust settings | 204 |
| `GET /api/v1/integrations/{id}` | `getGitIntegration` | — | 200, default |
| `GET /api/v1/integrations/{id}/bindings` | `listGitBindings` | — | 200, default |
| `POST /api/v1/integrations/{id}/delete` | `deleteGitIntegration` | — | 204, default |
| `GET /api/v1/integrations/{id}/deliveries` | `listGitDeliveries` | — | 200, default |
| `POST /api/v1/integrations/{id}/disable` | `disableGitIntegration` | — | 204, default |
| `POST /api/v1/integrations/{id}/import` | `importGitRepositories` | — | 200, 204, default |
| `GET /api/v1/integrations/{id}/orgs` | `listGitOrganizations` | — | 200, default |
| `GET /api/v1/integrations/{id}/repos` | `searchGitRepositories` | — | 200, default |
| `POST /api/v1/integrations/{id}/rotate` | `rotateGitToken` | — | 204, default |
| `POST /api/v1/integrations/{id}/sync` | `syncGitIntegration` | — | 200, default |
| `POST /api/v1/integrations/{id}/test` | `testGitIntegration` | — | 200, default |
| `POST /api/v1/integrations/{id}/webhook/repair` | `repairGitWebhook` | — | 204, default |
| `POST /api/v1/integrations/{id}/webhook/rotate` | `rotateGitWebhook` | — | 200, default |
| `GET /api/v1/jobs/{id}/context` | `getJobContext` | Environment, approval, network, and service context for a job | 200 |
| `POST /api/v1/jobs/{id}/play` | `playManualJob` | Start a manual job after its prerequisite gates | 204, 401, 403, 404, 409 |
| `GET /api/v1/jobs/{id}/private-data` | `listPrivateJobData` | List private job data metadata | 200, 403, 404 |
| `POST /api/v1/jobs/{id}/retry` | `retryJob` | Queue a new attempt of an existing finished job | 204, 403, 404, 409 |
| `POST /api/v1/locks/{id}/release` | `releaseResourceLock` | Release a resource lock after reconciliation | 204 |
| `GET /api/v1/openapi.yaml` | `getOpenAPI` | OpenAPI document | 200 |
| `GET /api/v1/organizations` | `listOrganizations` | Organizations visible to the caller | 200 |
| `POST /api/v1/organizations` | `createOrganization` | — | 201 |
| `GET /api/v1/organizations/{id}` | `getOrganization` | — | 200, 404 |
| `GET /api/v1/organizations/{id}/access` | `organizationAccess` | Visible groups and delegable permissions. Managers also receive roles and bindings. | 200, 404 |
| `POST /api/v1/organizations/{id}/access` | `changeAccess` | Preview an access change or commit with the returned fingerprint and CSRF token. | 200, 400, 403, 404, 409 |
| `GET /api/v1/organizations/{id}/integrations` | `listGitIntegrations` | — | 200, default |
| `POST /api/v1/organizations/{id}/integrations` | `createGitIntegration` | — | 201, default |
| `POST /api/v1/organizations/{id}/integrations/probe` | `probeGitIntegration` | — | 200, default |
| `POST /api/v1/organizations/{id}/members` | `addMember` | — | 204 |
| `PATCH /api/v1/organizations/{id}/members/{userID}` | `setMemberRole` | — | 204, 409 |
| `DELETE /api/v1/organizations/{id}/members/{userID}` | `removeMember` | — | 204, 409 |
| `GET /api/v1/organizations/{id}/network-profiles` | `listNetworkProfiles` | Network profiles and whether this build enforces them | 200 |
| `PUT /api/v1/organizations/{id}/network-profiles/{name}` | `setNetworkProfile` | Enable or disable a network profile | 204 |
| `GET /api/v1/organizations/{id}/pipelines` | `listWorkspaceRuns` | List up to 25 visible project runs, newest first | 200, 400 |
| `POST /api/v1/organizations/{id}/projects` | `createProject` | — | 201 |
| `POST /api/v1/organizations/{id}/repositories` | `connectManualRepository` | — | 201, default |
| `GET /api/v1/organizations/{id}/runner-connection` | `runnerConnection` | Read the deployment's suggested endpoint and cleartext policy | 200, 404 |
| `GET /api/v1/organizations/{id}/runner-metrics` | `runnerMetrics` | Read organization-scoped queue and runner gauges | 200, 404 |
| `GET /api/v1/organizations/{id}/runners` | `listRunners` | List runners in a visible organization | 200, 401, 404 |
| `POST /api/v1/organizations/{id}/runners` | `createRunner` | Create a runner and an enrollment token | 201, 403 |
| `GET /api/v1/organizations/{id}/secret-providers` | `listSecretProviders` | Organization secret providers without credentials | 200 |
| `POST /api/v1/organizations/{id}/secret-providers` | `createSecretProvider` | Create an Infisical connection. The client secret is write-only. | 201 |
| `GET /api/v1/pipelines` | `listAccessibleRuns` | List up to 25 visible runs across accessible projects, newest first | 200, 400 |
| `GET /api/v1/pipelines/{id}` | `getPipelineRun` | Get the run and its jobs with ordered attempt history | 200, 401, 404 |
| `POST /api/v1/pipelines/{id}/rerun` | `rerunPipeline` | Queue a finished run's original snapshot and execution context | 200, 201, 403, 404, 409 |
| `GET /api/v1/projects` | `listProjects` | Projects the caller can read | 200 |
| `GET /api/v1/projects/{id}` | `getProject` | — | 200, 404 |
| `GET /api/v1/projects/{id}/access` | `effectiveProjectAccess` | — | 200, 403, 404 |
| `GET /api/v1/projects/{id}/approvals` | `listApprovals` | Approvals in a project | 200 |
| `GET /api/v1/projects/{id}/audit` | `projectAuditEvents` | — | 200, 400, 401, 403, 404 |
| `GET /api/v1/projects/{id}/definitions` | `listPipelineDefinitions` | List pipeline documents in a project | 200, 404 |
| `POST /api/v1/projects/{id}/definitions/discover` | `discoverPipelineDefinitions` | Read pipeline documents from one resolved commit | 200, 409 |
| `POST /api/v1/projects/{id}/definitions/{definitionID}` | `setPipelineDefinitionEnabled` | Enable or disable one pipeline document | 200, 403 |
| `GET /api/v1/projects/{id}/environments` | `listEnvironments` | List project environments | 200 |
| `POST /api/v1/projects/{id}/environments` | `createEnvironment` | Create an environment | 201 |
| `POST /api/v1/projects/{id}/launch-preview` | `previewPipelineLaunch` | Resolve a launch without creating a run | 200, 409 |
| `GET /api/v1/projects/{id}/locks` | `listResourceLocks` | Environment and concurrency locks | 200 |
| `POST /api/v1/projects/{id}/members` | `grantProject` | — | 204 |
| `DELETE /api/v1/projects/{id}/members/{userID}` | `revokeProject` | — | 204 |
| `GET /api/v1/projects/{id}/pipeline` | `getPipelineSnapshot` | Latest immutable pipeline snapshot | 200, 404 |
| `POST /api/v1/projects/{id}/pipeline` | `savePipelineSnapshot` | Store a compiled snapshot | 201, 400, 403 |
| `POST /api/v1/projects/{id}/pipeline/lint` | `lintPipeline` | Compile a pipeline document without storing it | 200, 400, 404 |
| `GET /api/v1/projects/{id}/pipelines` | `listPipelineRuns` | List runs for a visible project, newest first | 200, 400, 401, 404 |
| `POST /api/v1/projects/{id}/pipelines` | `createPipelineRun` | Queue the latest snapshot, or a version 2 plan specialized with inputs | 200, 201, 400 |
| `GET /api/v1/projects/{id}/protected-refs` | `getProtectedRefs` | Read the protected ref policy for the project's linked repository | 200, 404 |
| `PUT /api/v1/projects/{id}/protected-refs` | `setProtectedRefs` | Replace the protected ref policy | 200, 400, 403, 404 |
| `GET /api/v1/projects/{id}/runner-availability` | `projectRunnerAvailability` | Whether a standard runner is online in the project organization. Job eligibility is checked separately. | 200, 401, 404 |
| `GET /api/v1/projects/{id}/schedules` | `listProjectSchedules` | List schedules saved from pipeline documents | 200, 404 |
| `POST /api/v1/projects/{id}/secret-bindings/validate` | `validateSecretBinding` | Resolve a reference and discard the value | 200 |
| `GET /api/v1/projects/{id}/secret-provider-mappings` | `listProjectSecretMappings` | Mappings visible to a project | 200 |
| `GET /api/v1/projects/{id}/secret-provider-mappings/{mappingID}/browse` | `browseSecretMapping` | Metadata inside an allowed mapping. Values are omitted. | 200 |
| `POST /api/v1/projects/{id}/source-switch` | `switchGitSource` | Activate the reviewed repository or return to the reserved one after explicit trust approval | 200, 409, default |
| `POST /api/v1/projects/{id}/source-switch/preview` | `previewGitSourceSwitch` | Compare source identity, protected refs and scheduled tips without changing the project | 200, 409, default |
| `GET /api/v1/projects/{project}/storage` | `listProjectStorage` | — | 200 |
| `POST /api/v1/projects/{project}/storage` | `createProjectStorageObject` | — | 201 |
| `DELETE /api/v1/projects/{project}/storage/{id}` | `deleteProjectStorageObject` | — | 200, 409 |
| `GET /api/v1/projects/{project}/storage/{id}/data` | `downloadProjectStorageVersion` | — | 200 |
| `PUT /api/v1/projects/{project}/storage/{id}/data` | `publishProjectStorageVersion` | — | 201, 409 |
| `POST /api/v1/projects/{project}/storage/{id}/restore` | `restoreProjectStorageVersion` | — | 200, 409 |
| `GET /api/v1/projects/{project}/storage/{id}/versions` | `listProjectStorageVersions` | — | 200 |
| `GET /api/v1/projects/{project}/terraform/state` | `listInfrastructureStates` | — | 200, default |
| `POST /api/v1/projects/{project}/terraform/state` | `createInfrastructureState` | — | 201, default |
| `GET /api/v1/projects/{project}/terraform/state/{name}` | `getHTTPState` | — | 200, default |
| `POST /api/v1/projects/{project}/terraform/state/{name}` | `updateHTTPState` | — | 200, default |
| `DELETE /api/v1/projects/{project}/terraform/state/{name}` | `deleteHTTPState` | — | 200, default |
| `POST /api/v1/projects/{project}/terraform/state/{name}/archive` | `archiveInfrastructureState` | — | 204, 423 |
| `POST /api/v1/projects/{project}/terraform/state/{name}/credentials` | `issueStateCredential` | — | 201, default |
| `DELETE /api/v1/projects/{project}/terraform/state/{name}/credentials/{credential}` | `revokeStateCredential` | — | 204, default |
| `POST /api/v1/projects/{project}/terraform/state/{name}/force-unlock` | `forceUnlockState` | — | 204, default |
| `POST /api/v1/projects/{project}/terraform/state/{name}/lock` | `lockHTTPState` | — | 200, default |
| `DELETE /api/v1/projects/{project}/terraform/state/{name}/lock` | `unlockHTTPState` | — | 200, default |
| `POST /api/v1/projects/{project}/terraform/state/{name}/restore` | `restoreStateVersion` | — | 204, default |
| `GET /api/v1/projects/{project}/terraform/state/{name}/versions` | `listStateVersions` | — | 200, default |
| `GET /api/v1/runners/{id}` | `getRunner` | Read a runner in a visible organization | 200, 404 |
| `DELETE /api/v1/runners/{id}` | `archiveRunner` | Remove a revoked runner from management and retain its attempt history | 204, 403, 409 |
| `POST /api/v1/schedules/{id}/pause` | `pauseSchedule` | — | 204, 403, 404 |
| `POST /api/v1/schedules/{id}/resume` | `resumeSchedule` | — | 204, 403, 404 |
| `POST /api/v1/schedules/{id}/run` | `runSchedule` | — | 201, 403, 404 |
| `POST /api/v1/secret-provider-mappings/{id}/delete` | `deleteSecretProviderMapping` | Delete an unused mapping | 204 |
| `GET /api/v1/secret-provider-types` | `listSecretProviderTypes` | Compiled-in provider types | 200 |
| `GET /api/v1/secret-providers/{id}` | `getSecretProvider` | Provider metadata without credentials | 200 |
| `PATCH /api/v1/secret-providers/{id}` | `updateSecretProvider` | Update the public configuration. An empty credential is not accepted here. | 200 |
| `POST /api/v1/secret-providers/{id}/delete` | `deleteSecretProvider` | Delete an unused provider | 204 |
| `POST /api/v1/secret-providers/{id}/disable` | `disableSecretProvider` | Stop new secret resolutions | 200 |
| `POST /api/v1/secret-providers/{id}/enable` | `enableSecretProvider` | Enable secret resolutions | 200 |
| `GET /api/v1/secret-providers/{id}/external-projects` | `listExternalSecretProjects` | Projects visible to the machine identity | 200 |
| `GET /api/v1/secret-providers/{id}/mappings` | `listSecretProviderMappings` | Project scope mappings | 200 |
| `PUT /api/v1/secret-providers/{id}/mappings` | `putSecretProviderMapping` | Create or replace a project mapping | 200 |
| `POST /api/v1/secret-providers/{id}/rotate` | `stageSecretProviderRotation` | Stage replacement credentials without activating them | 200 |
| `POST /api/v1/secret-providers/{id}/rotate/activate` | `activateSecretProviderRotation` | Activate staged credentials after a successful test | 200 |
| `POST /api/v1/secret-providers/{id}/test` | `testSecretProvider` | Authenticate and read identity details without reading a secret value | 200 |
| `GET /api/v1/users` | `listUsers` | List users | 200, 403 |
| `POST /api/v1/users` | `createUser` | Create a user with a one-time password | 201 |
| `POST /api/v1/users/{id}/disable` | `disableUser` | — | 204, 409 |
| `POST /api/v1/users/{id}/enable` | `enableUser` | — | 204 |
| `POST /api/v1/users/{id}/sessions/revoke` | `revokeUserSessions` | — | 204 |
| `GET /healthz` | `getLiveness` | Process liveness | 200, 503 |
| `POST /hooks/{id}` | `receiveGitWebhook` | — | 200, 202, 409, default |
| `POST /hooks/{id}/{epoch}` | `receiveActivatedGitWebhook` | Accept a signed delivery for one repository activation | 200, 202, 409, default |
| `GET /readyz` | `getReadiness` | Traffic readiness | 200, 503 |
| `POST /runner/v1/acquire` | `acquireRunnerAssignment` | Claim a job or replay an existing assignment | 200, 204, 409, 503 |
| `POST /runner/v1/diagnose` | `diagnoseRunnerCredential` | Verify authentication and read protocol range without claiming a session | 200, 401 |
| `POST /runner/v1/enroll` | `enrollRunnerProtocol` | Exchange a scoped enrollment token for a runner credential | 201, 401, 409 |
| `POST /runner/v1/finish` | `finishRunnerAttempt` | Record an immutable terminal result or replay its acknowledgement | 204, 409 |
| `POST /runner/v1/heartbeat` | `runnerHeartbeat` | Claim or refresh the runner process incarnation | 200, 204, 409 |
| `POST /runner/v1/logs` | `appendRunnerLog` | Append or replay a sequenced log chunk | 200, 409 |
| `POST /runner/v1/release` | `releaseRunnerSession` | Release the current runner session after it drains | 204, 409 |
| `POST /runner/v1/renew` | `renewRunnerLease` | Renew the current lease and read persistent cancellation state | 200, 409 |
| `POST /runner/v1/start` | `startRunnerAttempt` | Acknowledge and start the current attempt | 204, 409 |
