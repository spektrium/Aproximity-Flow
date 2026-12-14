# Сквозные сценарии

PASS относится только к границе в последнем столбце. Если реальный тест покрыл часть маршрута, оставшаяся часть вынесена отдельно. Имена в таблице относятся к [tests/integration](../../../tests/integration), если явно не указан другой каталог. Итоги конкретных прогонов и повторов — [TEST-RESULTS](TEST-RESULTS.md).

| ID | Статус | Граница, проверка и наблюдение |
|---|---|---|
| 01 | PASS | Обычная v1 с build и test. В примере A успешно прошли build, test-smoke и test-unit. TestEngineQueueAndLeases, TestRunnerEnrollsAndRunsAContainer, [запуск на старой версии](UPGRADE-REPORT.md) |
| 02 | PASS | TestPipelineV2RunsCheckoutNetworkArtifactsAndRestart. Настоящие Docker и Git, зависимости и файлы, ручной gate удерживает запуск. В отдельном запуске A файлы дошли до обеих проверок, затем ручной Play завершил release |
| 03 | PASS | TestRunnerV3PublishesOutputsLogsAndArtifacts, TestRunnerV3MasksSplitLiveOutputAndRetainsItOnCancel и тесты modules. Хуки, ошибки, выходы, файлы и маскирование |
| 04 | PASS | TestMatrixDemoRunner. Две оси, четыре уникальные проверки, проверены попытки и три строки каждого варианта |
| 05 | PASS | В том же запуске вместо bsd-full получен linux-smoke. TestMatrixIncludeExcludeAndManualMetadata проверяет метаданные |
| 06 | PASS | TestGroupsDoNotChangeEdges, jobGroups.test.ts, v1 из A. Прежние рёбра, одинаковые метки имеют разные ключи стадий |
| 07a | PASS | TestManualMatrixDeploymentLifecycle. Два одновременных Play для test-02, одна выдача, остальные без попытки. TestMatrixDemoRunner подтверждает реальную загрузку файлов и успех перед demo |
| 07b | BLOCKED | Полная публикация B с отдельными Docker-хостами и учётными записями test-01/02/03 не выполнена |
| 08a | PASS | TestManualMatrixDeploymentLifecycle. Две независимые активные выдачи test-01 и test-03 с разными runner credentials |
| 08b | BLOCKED | Не подтверждён внешний HTTP-ответ одновременно с двух изолированных стендов B |
| 09 | PASS | TestDeploymentApprovalDoesNotLeaseAndSameEnvironmentSerializes и TestManualMatrixDeploymentLifecycle. Конфликт, ожидание, отмена владельца до выдачи, продвижение |
| 10 | PASS | TestMatrixPermissionsAndSecrets и компонентные проверки. Разные полномочия по целям, отдельный отказ. Chromium отдельно проверяет выбор видимых целей и подтверждение |
| 11 | PASS | TestMatrixPermissionsAndSecrets. У двух разрешённых экземпляров один и тот же ключ с разными значениями, запрещённая выдача не создаёт попытку |
| 12 | PASS | TestManualMatrixDeploymentLifecycle. Падение и повтор одного экземпляра, контроль соседних попыток |
| 13 | PASS | TestMatrixDemoRunner. Четыре контейнера проверяют байты одного seed.txt |
| 14 | PASS | Тот же тест. Одна verify читает четыре различных результата. Объединение одноимённых outputs не входит в контракт |
| 15 | PASS | TestServerProcessRestartPreservesRunningDockerAttempt. Перезапуск server в ходе выполнения матрицы |
| 16 | PASS | TestRunnerProcessRecoversDockerWithoutRepeatingCommand. Перезапуск процесса, одно событие start исходного контейнера, обе ветви и артефакты |
| 17 | PASS | TestEngineQueueAndLeases. Истечение lease в БД, старый Finish возвращает ErrStale, статус unknown без автоматического повторения |
| 18 | PASS | [Playwright](../../../web/e2e/live-execution.spec.ts), два реальных раннера, east и west одновременно running. Обрыв только SSE, догрузка один раз, переключение без чужих строк |
| 19 | PASS | TestAnsibleFileSecretAndKnownHost. Две изолированные SSH-цели, реальный ключ и known_hosts, матричный limit, после первого изменения второй маркер отсутствует. Повтор идемпотентен |
| 20 | PASS | TestManagedInfrastructurePlanApproval. Реальные tofu и terraform, две регистрации раннера, приватный план и разные рабочие каталоги, manual, stale и proof. CLI вызывается тестом. Передача реальными отдельными процессами дополнительно проверена в TestPrivateDataBetweenIndependentRunners |
| 21a | NOT APPLICABLE | Динамический state из оси и автоматическое попарное связывание планов не поддерживаются. Проверен отказ общему плану на разные среды в TestApprovedPlanHasOneTargetEnvironment |
| 21b | PASS | TestManagedStateCLI/tofu/independent-states. Реальный init, validate, plan и apply на обоих main.tf из D. После применения east у west ещё нет state, чужой credential получает 401, собственный план west остаётся применимым. Оба proof совпадают |
| 21c | NOT RUN | Запуск всего репозитория D через Git и Flow с двумя операторами. Согласование отдельного плана проверено в 20 |
| 22 | PASS | TestArtifactBytesMoveOverHTTP. Недоступный для записи локальный каталог во время попытки загрузки, ошибка 5xx без публикации. Это не авария S3 во время multipart |
| 23a | PASS | TestProtectedPlayAndRetryRequireTheSamePermission, TestRevokedInitiatorBlocksDeployment, TestRunnerProtectionSelection, TestScopedSecretsRequireCompatibleRunner и утверждение плана |
| 23b | BLOCKED | Цепочка внешнего B с approval и выделенным trusted daemon для каждого хоста |
| 24 | PASS | TestGitConnectionsIsolateNamesAndStartOnce и TestConcurrentRunCreationReusesIdempotencyKey. Повтор webhook и одновременные ручные запросы. Отдельно проверен двойной Play |
| 25 | PASS | TestManualMatrixDeploymentLifecycle. Отложенный запуск после успешного статуса без автозапуска соседей |
| 26 | PASS | Старый Play и повторный запуск отклоняются. TestMatrixRollbackTargetsOneSuccessfulEnvironment проверяет исключение для явного отката |
| 27 | PASS | TestMatrixAtCapacity. 128 контейнерных исполнений, по одной попытке и своему выводу у каждого. Для документа из 160 задач проверены компиляция и граф |
| 28a | PASS | TestGitTalksToLocalGiteaAndForgejo. Forgejo 7, приватный репозиторий, отказ анониму, Git checkout точного SHA, проверка файла, API tree и статус pending |
| 28b | NOT RUN | Доставка реальным Forgejo webhook в Flow, повтор и финальный статус в одном запуске. Обработчик повторной доставки проверен отдельно в 24 |
| 29a | PASS | TestTrustedDockerBuildPushAndRun. Для изолированного registry:2 на loopback проверяются build, push, pull и запуск по digest. Без внешнего JFrog |
| 29b | BLOCKED | Authenticated TLS registry с настоящим разграничением прав publisher и pull на трёх хостах |
| 30 | PASS | [Два восстановления](UPGRADE-REPORT.md) в новые базы и каталоги. Исходные ключи сохранены, state прочитан через новые credentials, история и байты совпали |

## Дополнительные границы

| Сценарий | Статус | Метод |
|---|---|---|
| Managed state и S3 TLS | PASS | TestManagedStateS3, TestReleaseS3TLSUploadAndLocalMigration с локальным RustFS |
| Защита от подмены версии | PASS | TestProjectStorageImmutableVersionsAndCAS и TestManagedStateRevalidatesAfterSlowReadsAndWrites |
| Полный внешне управляемый failover и проверка потери ключа | NOT RUN | Тест восстановления предполагает наличие ключей |
| Доступность через целевой reverse proxy, systemd и Proxmox | BLOCKED | Нет изолированных целевых узлов и конфигурации оператора |
