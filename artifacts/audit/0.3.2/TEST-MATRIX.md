# Матрица проверок 0.3.2

Среда: Linux, Go из репозитория, Node.js 22.24.0, PostgreSQL 16 на `127.0.0.1`. Docker не установлен. `AFLOW_TEST_DATABASE_URL` указывал на локальную роль `flow`.

| Проверка | Результат |
|---|---|
| `go test ./...` | PASS |
| `go vet ./...` | PASS |
| `go test -race` для `engine`, `modules`, `executor`, `compiler`, `deploy` | PASS |
| `go test -race ./...` целиком | NOT RUN |
| PostgreSQL integration, набор ниже | PASS, 22.276s |
| `TestProtectedPlayAndRetryRequireTheSamePermission` | PASS |
| `TestRevokedInitiatorBlocksDeployment` | PASS |
| `TestManualDeploymentChecksTheActorAfterApproval` | PASS |
| Frontend `typecheck`, ESLint, Vitest 22, production build | PASS. Vite предупредил о чанке больше 500 КБ |
| `python3 scripts/docs/test_reference.py` | PASS, 3 теста |
| Playwright, визуальные ширины, темы и языки | NOT RUN |
| Docker executor, workspace `0755`, symlink helper | NOT RUN. Код и unit-тест разбора `USER` есть. `TestDockerWorkspaceForImageUser` не запускался |
| Ansible runtime с образом и SSH | NOT RUN. `TestRequirePlayHosts` без Ansible PASS |
| OpenTofu, Terraform, S3, Gitea, Forgejo | NOT RUN |
| Soak, 100 pipeline, рестарты под нагрузкой | NOT RUN |
| Чистая установка, обновление с 0.3.1, DEB, образы | NOT RUN |
| Gitleaks | NOT RUN. Бинарник в среде отсутствует |
| `TestPipelineV2RunsCheckoutNetworkArtifactsAndRestart` | NOT RUN. Нужен Docker |
| `TestTrustedDockerBuildPushAndRun` | NOT RUN. Нужен Docker |

## PostgreSQL-набор, который прошёл

`TestClientCannotGrantProtectedStatus`, `TestCompilerSnapshotIsScoped`, `TestOrdinaryJobsStayQueuedWhenDeploymentsAreAttached`, `TestEnvironmentSecretsFollowProtectionAndStayMaskedUntilFinish`, `TestDeploymentApprovalDoesNotLeaseAndSameEnvironmentSerializes`, `TestManualDeploymentChecksTheActorAfterApproval`, `TestProtectedPlayAndRetryRequireTheSamePermission`, `TestRevokedInitiatorBlocksDeployment`, `TestEngineQueueAndLeases`, `TestConcurrentAcquireTakesDistinctJobs`, `TestConcurrentRunCreationReusesIdempotencyKey`, `TestRerunUsesTheOriginalSnapshot`, `TestIdentityBootstrapSessionAndScope`, `TestLogsAreChunkedScopedAndReplayable`, `TestPathFiltersWithOptionalNeedsManualAndRerun`, `TestMigrationReadinessRollback`, `TestRunnerProtectionSelection`, `TestHeartbeatExpiryDoesNotReleaseLeaseAndCancelStaysUncertain`, `TestCancelBeforeStartClosesAssignment`, `TestRunnerEnrollmentReplayAndSessionFencing`, `TestUnknownRequiresExplicitRetryConfirmation`, `TestRunnerQueueReasonsAndMetrics`, `TestScheduleIdentityDoesNotFollowAnUnrelatedSnapshot`, `TestScopedSecretsRequireCompatibleRunner`, `TestDockerSocketIsNotGrantedFromTheYAMLTag`, `TestStorageUpgradeFromSchema23KeepsLegacyCache`, `TestProtectedVariablesStayOffUnprotectedJobs`, `TestInputRunDoesNotReplaceTheActiveConfiguration`, `TestScheduleOccurrenceSurvivesAFailedInsertAndDST`, `TestManagedStateArchiveRevokesCredentials`, `TestManagedStateFencingAndRestore`, `TestManagedStateAttemptCredential`, `TestArtifactsStayInProjectAndIncludesStayPinned`, `TestArtifactBytesMoveOverHTTP`, `TestArtifactStreamsKeepProvenanceAndLimits`.

Полный `go test -tags=integration ./tests/integration` не запускался: значительная часть тестов требует Docker.

## E2E из задания

| ID | Статус |
|---|---|
| E2E-01 … E2E-20 | NOT RUN в этой среде, кроме фрагментов, которые совпадают с PostgreSQL-набором выше: очередь, секреты, миграция, storage upgrade, артефакты по HTTP, отмена до старта, unknown retry |

Скриншоты визуального аудита не снимались.
