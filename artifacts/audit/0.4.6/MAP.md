# Карта 9b414a4

Список для планирования, результаты отдельно в TESTS и UI-MATRIX. CLI flow, сервер, раннер и утилита release из cmd. PostgreSQL хранит ACL, снимки, leases, расписания, события и метаданные. Local/S3 хранят объекты. Очередь получает уведомления и раз в 5 с проверяет восстановление. Сетевые вызовы не должны удерживать SQL-блокировки.

| Область | Пример проверки из integration | Наблюдение |
|---|---|---|
| Identity | TestHierarchyActorOperationScopeMatrix | HTTP 403/404, memberships, audit |
| Compiler | TestCompilerSnapshotIsScoped | snapshot и диагностика |
| Scheduler | TestManualGitScheduleResolvesCurrentRef | тик и число runs |
| Runner | TestDeploymentApprovalDoesNotLeaseAndSameEnvironmentSerializes | leases, attempts и heartbeat |
| Git | TestGitConnectionsIsolateNamesAndStartOnce | deliveries → runs → status |
| Infisical | TestExternalSecretBarrierBindingChange | число вызовов и отсутствие grant |
| Logs | TestLogsAreChunkedScopedAndReplayable | sequence и маски |
| Approvals | TestApprovalRejectionRetryAndCancellation | решения и digest |
| Storage | TestArtifactBytesMoveOverHTTP | метаданные и тело |
| IaC | TestManagedStateArchiveRevokesCredentials | lock и версии |
| Upgrade | TestConcurrentAuditUpgrade | goose и readyz |
| Distribution | см. unit | grant, hash |

## go list ./... (37)

```text
aproximity.dev/flow/cmd/flow
aproximity.dev/flow/cmd/release
aproximity.dev/flow/cmd/runner
aproximity.dev/flow/cmd/server
aproximity.dev/flow/internal/agent
aproximity.dev/flow/internal/artifacts
aproximity.dev/flow/internal/blobstore
aproximity.dev/flow/internal/compiler
aproximity.dev/flow/internal/deploy
aproximity.dev/flow/internal/distribution
aproximity.dev/flow/internal/engine
aproximity.dev/flow/internal/executor
aproximity.dev/flow/internal/git
aproximity.dev/flow/internal/identity
aproximity.dev/flow/internal/logs
aproximity.dev/flow/internal/modules
aproximity.dev/flow/internal/planreport
aproximity.dev/flow/internal/platform/buildinfo
aproximity.dev/flow/internal/platform/config
aproximity.dev/flow/internal/platform/db
aproximity.dev/flow/internal/platform/db/sqlc
aproximity.dev/flow/internal/platform/features
aproximity.dev/flow/internal/platform/health
aproximity.dev/flow/internal/platform/httpx
aproximity.dev/flow/internal/release
aproximity.dev/flow/internal/runctx
aproximity.dev/flow/internal/runnerauth
aproximity.dev/flow/internal/secretbridge
aproximity.dev/flow/internal/secretprovider
aproximity.dev/flow/internal/server
aproximity.dev/flow/internal/sysenv
aproximity.dev/flow/internal/testssh
aproximity.dev/flow/internal/tfstate
aproximity.dev/flow/internal/variables
aproximity.dev/flow/migrations
aproximity.dev/flow/packaging
aproximity.dev/flow/schemas
```

## chi.Walk, состав TestOpenAPIOperationsAreMounted (193)

```text
DELETE /api/v1/artifacts/{id}
DELETE /api/v1/organizations/{id}/members/{userID}
DELETE /api/v1/projects/{id}/members/{userID}
DELETE /api/v1/projects/{id}/variables/{variableID}
DELETE /api/v1/projects/{project}/storage/{id}
DELETE /api/v1/projects/{project}/terraform/state/{name}/
DELETE /api/v1/projects/{project}/terraform/state/{name}/credentials/{credential}
DELETE /api/v1/projects/{project}/terraform/state/{name}/lock
DELETE /api/v1/runners/{id}
GET /api/v1/admin/audit
GET /api/v1/admin/secret-provider-metrics
GET /api/v1/admin/secret-provider-network-policy
GET /api/v1/artifacts/{id}
GET /api/v1/attempts/{id}/logs
GET /api/v1/attempts/{id}/logs/stream
GET /api/v1/attention
GET /api/v1/auth/bootstrap
GET /api/v1/auth/csrf
GET /api/v1/auth/me
GET /api/v1/auth/sessions
GET /api/v1/distribution
GET /api/v1/distribution/artifacts/{os}/{arch}
GET /api/v1/distribution/instructions
GET /api/v1/distribution/public-key
GET /api/v1/environments/{id}
GET /api/v1/environments/{id}/access
GET /api/v1/environments/{id}/deployments
GET /api/v1/environments/{id}/variables
GET /api/v1/features
GET /api/v1/instance/storage
GET /api/v1/instance/trust
GET /api/v1/integrations/{id}
GET /api/v1/integrations/{id}/bindings
GET /api/v1/integrations/{id}/deliveries
GET /api/v1/integrations/{id}/orgs
GET /api/v1/integrations/{id}/repos
GET /api/v1/jobs/{id}
GET /api/v1/jobs/{id}/context
GET /api/v1/jobs/{id}/private-data
GET /api/v1/modules
GET /api/v1/openapi.yaml
GET /api/v1/organizations
GET /api/v1/organizations/{id}
GET /api/v1/organizations/{id}/access
GET /api/v1/organizations/{id}/integrations
GET /api/v1/organizations/{id}/network-profiles
GET /api/v1/organizations/{id}/pipelines
GET /api/v1/organizations/{id}/runner-connection
GET /api/v1/organizations/{id}/runner-metrics
GET /api/v1/organizations/{id}/runners
GET /api/v1/organizations/{id}/secret-providers
GET /api/v1/pipelines
GET /api/v1/pipelines/{id}
GET /api/v1/projects
GET /api/v1/projects/{id}
GET /api/v1/projects/{id}/access
GET /api/v1/projects/{id}/approvals
GET /api/v1/projects/{id}/artifacts
GET /api/v1/projects/{id}/audit
GET /api/v1/projects/{id}/caches/{name}
GET /api/v1/projects/{id}/definitions
GET /api/v1/projects/{id}/environments
GET /api/v1/projects/{id}/locks
GET /api/v1/projects/{id}/pipeline
GET /api/v1/projects/{id}/pipelines
GET /api/v1/projects/{id}/protected-refs
GET /api/v1/projects/{id}/runner-availability
GET /api/v1/projects/{id}/schedules
GET /api/v1/projects/{id}/secret-provider-mappings
GET /api/v1/projects/{id}/secret-provider-mappings/{mappingID}/browse
GET /api/v1/projects/{id}/variables
GET /api/v1/projects/{project}/storage/
GET /api/v1/projects/{project}/storage/{id}/data
GET /api/v1/projects/{project}/storage/{id}/versions
GET /api/v1/projects/{project}/terraform/state/
GET /api/v1/projects/{project}/terraform/state/{name}/
GET /api/v1/projects/{project}/terraform/state/{name}/versions
GET /api/v1/runners/{id}
GET /api/v1/search
GET /api/v1/secret-provider-types
GET /api/v1/secret-providers/{id}
GET /api/v1/secret-providers/{id}/external-projects
GET /api/v1/secret-providers/{id}/mappings
GET /api/v1/users
GET /healthz
GET /readyz
GET /runner/v1/artifacts/{id}
GET /runner/v1/distribution/artifact
GET /runner/v1/private-data/{id}
GET /runner/v1/project-storage/{id}
LOCK /api/v1/projects/{project}/terraform/state/{name}/lock
PATCH /api/v1/auth/me
PATCH /api/v1/environments/{id}
PATCH /api/v1/organizations/{id}/members/{userID}
PATCH /api/v1/projects/{id}/variables/{variableID}
PATCH /api/v1/secret-providers/{id}
POST /api/v1/approvals/{id}
POST /api/v1/auth/bootstrap
POST /api/v1/auth/login
POST /api/v1/auth/logout
POST /api/v1/auth/password
POST /api/v1/auth/sessions/{id}/revoke
POST /api/v1/distribution/grants
POST /api/v1/environments/{id}/archive
POST /api/v1/environments/{id}/rollback
POST /api/v1/instance/storage/migrate
POST /api/v1/integrations/{id}/delete
POST /api/v1/integrations/{id}/disable
POST /api/v1/integrations/{id}/import
POST /api/v1/integrations/{id}/rotate
POST /api/v1/integrations/{id}/sync
POST /api/v1/integrations/{id}/test
POST /api/v1/integrations/{id}/webhook/repair
POST /api/v1/integrations/{id}/webhook/rotate
POST /api/v1/jobs/{id}/play
POST /api/v1/jobs/{id}/retry
POST /api/v1/locks/{id}/release
POST /api/v1/organizations
POST /api/v1/organizations/{id}/access
POST /api/v1/organizations/{id}/integrations
POST /api/v1/organizations/{id}/integrations/probe
POST /api/v1/organizations/{id}/members
POST /api/v1/organizations/{id}/projects
POST /api/v1/organizations/{id}/repositories
POST /api/v1/organizations/{id}/runners
POST /api/v1/organizations/{id}/secret-providers
POST /api/v1/pipelines/{id}/cancel
POST /api/v1/pipelines/{id}/rerun
POST /api/v1/projects/{id}/definitions/discover
POST /api/v1/projects/{id}/definitions/{definitionID}
POST /api/v1/projects/{id}/environments
POST /api/v1/projects/{id}/launch-preview
POST /api/v1/projects/{id}/members
POST /api/v1/projects/{id}/pipeline
POST /api/v1/projects/{id}/pipeline/lint
POST /api/v1/projects/{id}/pipelines
POST /api/v1/projects/{id}/secret-bindings/validate
POST /api/v1/projects/{id}/variables
POST /api/v1/projects/{project}/storage/
POST /api/v1/projects/{project}/storage/{id}/restore
POST /api/v1/projects/{project}/terraform/state/
POST /api/v1/projects/{project}/terraform/state/{name}/
POST /api/v1/projects/{project}/terraform/state/{name}/archive
POST /api/v1/projects/{project}/terraform/state/{name}/credentials
POST /api/v1/projects/{project}/terraform/state/{name}/force-unlock
POST /api/v1/projects/{project}/terraform/state/{name}/lock
POST /api/v1/projects/{project}/terraform/state/{name}/restore
POST /api/v1/runners/{id}/drain
POST /api/v1/runners/{id}/enrollments
POST /api/v1/runners/{id}/pause
POST /api/v1/runners/{id}/resume
POST /api/v1/runners/{id}/revoke
POST /api/v1/schedules/{id}/pause
POST /api/v1/schedules/{id}/resume
POST /api/v1/schedules/{id}/run
POST /api/v1/secret-provider-mappings/{id}/delete
POST /api/v1/secret-providers/{id}/delete
POST /api/v1/secret-providers/{id}/disable
POST /api/v1/secret-providers/{id}/enable
POST /api/v1/secret-providers/{id}/rotate
POST /api/v1/secret-providers/{id}/rotate/activate
POST /api/v1/secret-providers/{id}/test
POST /api/v1/users
POST /api/v1/users/{id}/disable
POST /api/v1/users/{id}/enable
POST /api/v1/users/{id}/sessions/revoke
POST /hooks/{id}
POST /runner/v1/acquire
POST /runner/v1/artifacts
POST /runner/v1/diagnose
POST /runner/v1/distribution
POST /runner/v1/enroll
POST /runner/v1/finish
POST /runner/v1/heartbeat
POST /runner/v1/logs
POST /runner/v1/private-data
POST /runner/v1/project-storage
POST /runner/v1/release
POST /runner/v1/renew
POST /runner/v1/start
POST /runner/v1/unregister
PUT /api/v1/admin/secret-provider-network-policy
PUT /api/v1/distribution
PUT /api/v1/environments/{id}/access
PUT /api/v1/environments/{id}/variables
PUT /api/v1/instance/trust
PUT /api/v1/organizations/{id}/network-profiles/{name}
PUT /api/v1/projects/{id}/caches/{name}
PUT /api/v1/projects/{id}/protected-refs
PUT /api/v1/projects/{id}/variables/{variableID}/value
PUT /api/v1/projects/{project}/storage/{id}/data
PUT /api/v1/secret-providers/{id}/mappings
UNLOCK /api/v1/projects/{project}/terraform/state/{name}/lock
```

## Vue router (55)

```text
/
/system
/admin
/admin/system
/admin/audit
/admin/organizations
/admin/organizations/:id
/organizations/:id/access/:group?
/projects/:id/access
/projects/:id/audit
/projects/:id
/projects/:id/schedules
/schedules
/login
/setup
/profile
/admin/users
/admin/integrations
/integrations
/secret-providers
/secret-providers/new
/secret-providers/:id
/admin/secret-providers/network
/admin/integrations/new
/integrations/new
/admin/integrations/:id/deliveries
/integrations/:id/deliveries
/admin/integrations/:id
/integrations/:id
/admin/distribution
/organizations
/organizations/:id
/projects
/projects/new
/projects/import
/projects/:id/settings
/projects/:id/pipelines/variables
/projects/:id/pipelines/secrets
/configuration
/modules
/pipelines
/pipelines/:id
/jobs/:id
/artifacts
/project-storage
/infrastructure/states
/environments
/admin/infrastructure
/runners
/runners/new
/runners/:id
/admin/runners
/admin/runners/new
/admin/runners/:id
/:pathMatch(.*)*
```
