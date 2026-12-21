# Карта продукта 0.3.7

COMPLETE относится к названному контракту. PARTIAL означает пробел в покрытии или функции. Прочерк означает, что слой неприменим. Пакеты указаны относительно `internal/`, тесты с короткими именами ищутся в `tests/integration`. Статус отдельных запусков приведён в [протоколе](TEST-RESULTS.md).

Feature | Backend | Database | API | UI | ACL | Runtime | Tests | Docs | Status
---|---|---|---|---|---|---|---|---|---
Bootstrap, login, sessions | identity | users, sessions | auth | setup/login | CSRF, status | expiring cookie | IdentityBootstrapSessionAndScope, identity E2E | security | COMPLETE
Организации, проекты | identity | memberships | organizations/projects | workspace | direct + org | per request | ForeignOrganizationProjectIsHidden | hierarchical-access | COMPLETE
Группы, share, custom | identity | project_sources | access | access review | additive | flag OFF | HierarchyActorOperationScopeMatrix | ADR 0029 | EXPERIMENTAL
Аудит | identity | audit_events 33 | admin/project audit | AuditView | admin или audit.read | cursor, CSV | AuditCSVExportStaysAdminScoped | hierarchical-access | PARTIAL
DSL v1 | compiler, engine | snapshots | pipeline | configuration | write, run | shell, stages | EngineQueueAndLeases | specification | COMPLETE
DSL v2 | compiler, engine | definitions, runs | pipelines | graph | run, play | DAG, manual, artifacts | PipelineV2RunsCheckoutNetworkArtifactsAndRestart | capability-matrix | PARTIAL
DSL v3 | compiler, agent | snapshots | pipeline | modules | scoped credentials | hooks, outputs, ABI 1–3 | RunnerV3PublishesOutputsLogsAndArtifacts | v3/specification | PARTIAL
Pull request v2/v3 | compiler | snapshot | validate | warning | нет grant | отсутствует | compiler | обе схемы | COMPILE_ONLY
Планировщик | engine | pipeline_schedules | schedules | list/actions | schedule.manage | reserve, skip, Git | PauseBetweenReadAndReserveDoesNotStart | specification | PARTIAL
Git push | git | git_integrations | integrations | import, deliveries | org | GitHub contract, Gitea, Forgejo | GitTalksToLocalGiteaAndForgejo | ADR 0016 | PARTIAL
Очередь | engine | attempts | queue, runners | job/status | project, runner | lease, fencing | ConcurrentAcquireTakesDistinctJobs | execution | COMPLETE
Раннер | agent, executor | sessions | enrollment | admin/runners | org, token | reconnect, replay | RunnerProcessRecoversDockerWithoutRepeatingCommand | ADR 0021 | PARTIAL
Matrix, approval | engine, deploy | approvals, locks | environments | graph, approvals | actor + gate | serialization | MatrixRollbackTargetsOneSuccessfulEnvironment | ADR 0025 | COMPLETE
Secrets | variables, deploy | ciphertext | variables | drawer | protected, metadata | env, file | ScopedSecretsRequireCompatibleRunner | variables | PARTIAL
Логи | logs | log_chunks | SSE | live log | project | replay, masking | LogsStopAfterProjectRevoke | execution | COMPLETE
Артефакты | artifacts | metadata | artifacts | download | project | stream | ArtifactStreamsKeepProvenanceAndLimits | ADR 0024 | COMPLETE
Частные данные | artifacts | private_job_objects | scoped | нет выдачи байтов оператору | attempt | межпроцессный | PrivateDataBetweenIndependentRunners | ADR 0024 | COMPLETE
Project storage | artifacts | immutable versions | project storage | versions | storage.project.* | CAS | ProjectStorageImmutableVersionsAndCAS | ADR 0024 | COMPLETE
S3 | blobstore | refs | backend | — | server | TLS, multipart | ReleaseS3TLSUploadAndLocalMigration | ADR 0024 | PARTIAL
Managed state | tfstate | history, locks | HTTP backend | states | state.* | Terraform, OpenTofu | ManagedStateCLI, ManagedInfrastructurePlanApproval | infrastructure-state | PARTIAL
CLI | cmd/flow | — | local | — | local | lint, compile | assets.sh | VERIFY.md | COMPLETE
Поставка | release | — | GitHub, GHCR | distribution | tag, gate | OCI, DEB | policy, native | ADR 0020 | PARTIAL
SSO, HA, autoscaling, Infisical, аналитика | — | — | — | — | — | вне выпуска | — | roadmap | DEFERRED

Сверены исходники и матрица pipeline, ADR 0015, 0016, 0020, 0021, 0024, 0029, предыдущие аудиты product-completion, production-release-pipeline и workspace-product-polish. Preview fixtures отделены от production. Поиск TODO/FIXME в cmd, internal и web/src без тестов и preview не выявил явных маркеров. Это не доказывает достижимость каждого обработчика. У ручного CRON редактирование остаётся в YAML. Встроенного runtime для PR и прямого транспорта файлов модулей нет.

В открытом PR #22 цель CAP_CHOWN уже покрыта основной веткой в `internal/executor/workspace.go` и TestDockerWorkspaceForImageUser. Повторное слияние не требуется. Обновления зависимостей #74 и #76–80 требуют отдельной проверки совместимости. Просмотрены открытые issues и планы развития, ни один PR или issue этим аудитом не закрывался.
