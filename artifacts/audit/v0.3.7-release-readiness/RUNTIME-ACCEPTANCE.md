# Исполнение и данные

Итоговый локальный набор на c9e3043, 99 верхнеуровневых PASS. Названия тестов и время всех прогонов внутри успешного набора приведены в [таблице](integration.tsv). Реальные зависимости перечислены в [протоколе](TEST-RESULTS.md).

Сценарий | Проверка | Результат и границы
---|---|---
v1, очереди и DAG | EngineQueueAndLeases, ConcurrentAcquireTakesDistinctJobs, ConcurrentRunCreationReusesIdempotencyKey, RunnerSoak | Несколько процессов, Alpine, matrix, needs, ручное ожидание и idempotency. 40 attempts в повторе без дублей
v2 | PipelineV2RunsCheckoutNetworkArtifactsAndRestart | 18.49 с. HTTP fixture Git, реальный checkout, зависимости, restart, артефакты и отрицательный сценарий
v3 | RunnerV3PublishesOutputsLogsAndArtifacts, RunnerV3MasksSplitLiveOutputAndRetainsItOnCancel | Выходы, файлы, разрывы строк секретов и отмена. Непроверенные исходы внешних команд требуют явной обработки unknown
Доверие снимку | RerunUsesTheOriginalSnapshot, InputRunDoesNotReplaceTheActiveConfiguration, PathFiltersWithOptionalNeedsManualAndRerun | Повтор использует снимок. Отдельно проверены ручные действия и смена оператора
Deploy | ManualMatrixDeploymentLifecycle, ApprovalRejectionRetryAndCancellation, DeploymentSidecarsUseAttemptNetworkAndCleanUp | Согласование, отказ, lock, повтор, отмена и собственная сеть попытки
Раннер | RunnerEnrollmentReplayAndSessionFencing, AssignmentReplaySurvivesServerReplacement, HeartbeatExpiryDoesNotReleaseLeaseAndCancelStaysUncertain | Обновление сессии, fencing, replay. Не выдавать unknown повторно без явного решения
Recovery | RunnerProcessRecoversDockerWithoutRepeatingCommand, ServerProcessRestartPreservesRunningDockerAttempt | 45.57 с для первого теста. Два рестарта процесса, потерянные ответы, недоступность upload, контроль side effect и маскирования. Первый локальный сбой указан в FINDINGS
Docker | DockerWorkspaceForImageUser, DockerSocketIsNotGrantedFromTheYAMLTag, TrustedDockerBuildPushAndRun | Запуск под UID образа, workspace, проверка доверия. 6.22 с на сборку, push в локальный registry:2 и запуск
SSH и Ansible | AnsibleFileSecretAndKnownHost | 45.64 с. Реальные sshd, временный ключ, known_hosts, неверный host и отсутствие клиента. Отдельный production deployment по ssh.session на удалённую инфраструктуру не принят
Состояние | ManagedStateCLI, ManagedInfrastructurePlanApproval, OpenTofuLocalStatePlanAndApply, ManagedStateFencingAndRestore | Terraform 1.14.3 и OpenTofu 1.11.2. Реальные CLI, init, plan, apply, stale plan, manual, fencing, restore. Инфраструктура тестовая
Хранилища | ReleaseS3TLSUploadAndLocalMigration, ManagedStateS3, ProjectStorageImmutableVersionsAndCAS, PrivateDataBetweenIndependentRunners | S3-compatible VersityGW с TLS и собственным CA, multipart и миграция local. Конкурирующие версии, доступ и передача между процессами
Git | GitTalksToLocalGiteaAndForgejo, GitConnectionsIsolateNamesAndStartOnce, GitDefinitionLaunchUsesTheCommit | Реальные Gitea 1.22 и Forgejo 7, локальный Git. Контрактные проверки GitHub отдельно от live webhook
Schedules | ScheduleOccurrenceSurvivesAFailedInsertAndDST, PauseBetweenReadAndReserveDoesNotStart, ManualGitScheduleResolvesCurrentRef, ScheduleIdentityDoesNotFollowAnUnrelatedSnapshot | Резервирование, DST, пауза, текущий ref, сохранение идентичности. Точная авария между commit и перезапуском для каждого timezone не проверена

Для конкретных возможностей сверяться с [матрицей DSL](../../../docs/pipeline/capability-matrix.md). `on.pull_request` в v2/v3 compile only, v1 без этого runtime. Нет полного набора positive/negative/runtime для каждой комбинации hooks, outputs, allow_failure, timeout, вложенных групп, частично доступных refs и всех причин очереди. Отдельно остаются длительное отключение БД и Docker daemon, разрыв связи с внешним SSH после side effect и отказ диска под реальной нагрузкой.
