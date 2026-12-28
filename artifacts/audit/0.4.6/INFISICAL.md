# Внешние секреты

Self-hosted Infisical 0.167.29, образ infisical/infisical с digest `sha256:f734ecff139662a9fe37af530706fda2cbef8510ddd35a360ef427a71385542a`. На VFS распаковка целого образа исчерпала место. Для живого теста извлечён backend того же образа, запущен локально через Node 26.15.1. PostgreSQL 18.7, отдельная БД, Redis 7, закрытый loopback HTTP. Транспорт production TLS этим тестом не проверялся.

Созданы два проекта и отдельная machine identity Universal Auth с доступом только к первому. В dev использованы одноразовые маркеры в корне и вложенной папке. Первичная настройка с неверным идентификатором клиента дала FAIL. После настройки client ID обе явные проверки контракта завершились успешно.

| Проверка | Результат |
|---|---|
| Живой контракт клиент → Infisical | PASS TestInfisicalLiveContract. Получены metadata, папка и два значения, проверены отсутствующий ключ и отказ в другом проекте. |
| Живой контракт Flow → Infisical → Docker | PASS [TestInfisicalRunner](../../../tests/integration/infisical_runner_test.go#L34). Authenticated HTTP для создания, test, mapping, переменной и YAML. Доверенный run создаётся через engine.Store в тесте. Реальный runner исполняет две задачи. Первая сверяет digest без печати значения, во второй alias отсутствует. Это не проверка доверия внешнему Git. |
| Роли и назначение | PASS TestExternalSecretACLMatrix и TestV3ResolvesOnlyRequestedExternalAlias, включая пустой запрос, на управляемом провайдере. Все сочетания групп с двумя Git-источниками NOT RUN. |
| Выдача | PASS барьеры Cancel, LeaseExpiry, RunnerRevoke, MappingChange, ProjectChange, ProviderDisable, PolicyRevision, PermissionLoss, BindingChange. При замене проекта до исправления принимался старый ответ. |
| Ротация и повтор | PASS TestConcurrentRotationKeepsOneCredential, TestStageRotationRefusesStoredSecretOnNewOrigin, TestExternalSecretProviderLifecycle, TestExternalSecretReplayRejectsRotatedValue. Провайдер для инъекций управляемый. |
| Журнал и частичный ответ | PASS TestExternalSecretRedactFailsClosedAfterMaskLoss, TestExternalSecretMasksFollowTerminalCommit, TestExternalSecretMasksClearedAfterLostLease, TestExternalSecretPartialDeliveryKeepsNoGrant. Полная проверка ANSI, multiline, скачивания, cache и артефактов с live-значением NOT RUN. |

Путь решения проходит от разрешений проекта и запроса alias конкретной задачи через variables, проверку mapping, окружения и пути в secretprovider, Universal Auth с версией конфигурации и сетевой политики, повторную сверку после ответа, проверку выдачи engine и маски журнала до передачи runner. Для воспроизведения создать отдельные проекты и передать окружение тестов из временного хранилища CI. Запускать оба opt-in теста с указанными в [TESTS](TESTS.md) тегами. Не сохранять необработанные ответы, сертификаты с ключом, токены, cookies и дампы.

NOT RUN — несколько процессов Flow при смене CA, прокси и истечении токена, две реальных среды с запретом отдельного префикса, одновременные G/L с одним alias и разными значениями, аудит всех каналов утечки после restart. Наличие маски журналов не делает безопасной отправку содержимого в артефакты из самой задачи.
