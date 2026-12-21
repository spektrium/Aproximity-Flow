# Результаты локальных проверок

**NOT READY**. Код интерфейса 65022085e65c29d8af333cd81934475601331cbf, база afc48bcbe4b5a0106841ea181ebb9d358b39cf62. Окружение Linux, Chromium 156.0.8078.79, Node 24.22.3, npm 11.19.1, Go 1.27.5, PostgreSQL 18.7, схема 33. Отдельные базы и локальный Docker. Ни одна проверка не требовала доступа к рабочей установке.

## Команды и результаты

Команды npm и Playwright выполнялись в web. Для браузера задан AFLOW_E2E_CHROMIUM_PATH=/usr/bin/chromium, для production также AFLOW_E2E_BASE_URL на локальный Go server. Для полноценных запусков использовались собранный из исходников AFLOW_E2E_RUNNER и AFLOW_E2E_ANSIBLE_IMAGE из tests/integration/testdata/ansible.

|Проверка|Результат|Exit|
|---|---|---|
|База, npm test и npm run build|59 тестов, сборка прошла|0|
|База, npx playwright test --workers=2|32 прошли, 3 ошибки на старом бинарнике раннера, 1 пропуск Ansible|1|
|npm run typecheck и npm run lint|прошли после исправления обработки Enter|0|
|npm run test -- --maxWorkers=2|68 из 68, 16 файлов|0|
|npm run build|production, Vite 8.4.1|0|
|npm run build:preview, npx playwright test --project=preview --output=/tmp/preview-results|3 из 3 на f1c9273|0|
|npx playwright test --workers=2 --output=/tmp/final-e2e|39 из 39 на f1c9273 за 5 мин 54 с, иерархия выключена|0|
|AFLOW_E2E_HIERARCHY=on npx playwright test -c /tmp/new.config.cjs --output=/tmp/new-ux -g 'catalog validates\|three aligned\|infrastructure deep\|hierarchy gate'|4 из 4 на f1c9273, включая группу и роль|0|
|npx playwright test -c /tmp/mobile.config.cjs --output=/tmp/mobileres|5 из 5 на 6502208, включая мобильный ввод, отмену и граф|0|
|npm run build:preview и npx playwright test --workers=2 --output=/tmp/forty-e2e|40 из 40 на 6502208 за 6,4 мин, включая мобильный редактор и реальные логи Ansible|0|
|go test ./...|27 пакетов с тестами|0|
|go vet ./... и sh scripts/licenses/check.sh|прошли|0|
|go test -v -timeout 40m -tags=integration ./tests/integration|87 прошли, 8 ошибок, 4 пропуска на верхнем уровне|1|

Временные конфигурации Playwright выбирали существующие спецификации ux и redesign либо ux и compiler, одного работника и сессию локального тестового администратора. Для повтора на чистой БД используйте штатную конфигурацию и полный прогон с соответствующим AFLOW_E2E_HIERARCHY. Результаты разных прогонов не суммируются. Первые попытки запуска также выявили оставшийся lock preview и ограничение количества входов при параллельном создании сессий. Для повторов использовались отдельные БД и одна сборка preview. Лимит входов сохранён.

## Интеграции

Для повторов использовалась команда `go test -timeout 20m -tags=integration -v -run '<имена тестов>' ./tests/integration` с отдельным AFLOW_TEST_DATABASE_URL. [Протокол по каждому тесту](integration.csv) сохраняет первичный и последующие исходы. По последней попытке каждого из 99 тестов прошли все 99. Результат собран из нескольких запусков. Полный первый запуск занял 1117 с и завершился с exit 1, все его ошибки и пропуски перепроверены отдельно.

- После добавления клиентских утилит PostgreSQL 18 в PATH прошли RestoreLocalInstallation, Schema31UpgradeAndHierarchyRestore, RestorePrivateDataBeforeManualConsumer и UpgradeFromV031TagKeepsHistory.
- С образом Ansible первый повтор под нагрузкой исчерпал лимит, в том числе при проверке неизвестного узла. Отдельно TestAnsibleFileSecretAndKnownHost прошёл за 104 с без изменения таймаута.
- TestPipelineV2RunsCheckoutNetworkArtifactsAndRestart и TestTrustedDockerBuildPushAndRun сначала не смогли получить репозиторий. При использовании адреса тестовой машины в AFLOW_TEST_DOCKER_HOST проверка сети прошла, но Git получил HTTP 503 от прокси при клонировании фикстуры. Временный AFLOW_CHECKOUT_IMAGE на alpine:3.22 с Git перед запуском устанавливал NO_PROXY и no_proxy только для IP локального сервера Git. С ним прошли оба сценария (24 и 17 с, exit 0), включая перезапуск и проверку digest в одноразовом локальном реестре. Продуктовые настройки прокси и код раннера не менялись.
- TestRunnerProcessRecoversDockerWithoutRepeatingCommand и TestOpenTofuLocalStatePlanAndApply сначала превысили время ожидания. При повторе с меньшей нагрузкой оба прошли за 86 с (exit 0). Таймауты и проверки не менялись.
- При AFLOW_SOAK_RUNNERS=1 AFLOW_SOAK_RUNS=2 TestRunnerSoak сначала не уложился в 54 с. Повтор прошёл с 8 попытками без дублирования команд или попыток (exit 0). Это короткая проверка, длительный нагрузочный тест не выполнялся.
- В первом запуске отсутствовали CLI. После добавления Terraform 1.9.8 и OpenTofu из образа 1.8 в PATH команда с GOFLAGS=-count=1 и фильтром `Test(ManagedInfrastructurePlanApproval|ManagedStateCLI)$` прошла со всеми шестью подслучаями (exit 0).
- Для TestReleaseS3TLSUploadAndLocalMigration и TestManagedStateS3 изначально отсутствовал AFLOW_TEST_S3_ENDPOINT. Повтор с отдельным бакетом SeaweedFS 3.80 на loopback, TLS, тестовым CA и GOFLAGS=-count=1 прошёл за 3 с (exit 0). Реальные облачные бакеты не использовались.

## Размеры и время

|JS, kB по Vite|База|6502208|База gzip|6502208 gzip|
|---|---:|---:|---:|---:|
|index|485.11|495.84|155.92|159.37|
|ModulesView|4.22|73.66|1.78|23.88|
|ConfigurationView|6.18|10.65|2.35|3.94|

Начальный JS вырос на 3.45 kB gzip (2.2%). Каталог загружается отдельно с генератором и примерами. Vite на базе занял 6.67 с, в последней сборке 3.23 с. Нагрузка и кеши различались. При 160 заданиях время навигации / раскрытия и выбора / поиска в engine.spec.ts составило 1113 / 487 / 289 мс на базе и 1588 / 1022 / 115 мс на f1c9273, 896 / 718 / 183 мс на 6502208. Это отдельные наблюдения на общей машине, замедление раскрытия требует профилирования в одинаковых условиях.

## Что остаётся

[Протокол экранов](VISUAL-ACCEPTANCE.md), [контроль доступа](ACL-MATRIX.md), [каталог](MODULE-CATALOG-MATRIX.md), [точки входа](FEATURE-PRESERVATION-MATRIX.md). Требуется закончить матрицу состояний, проверить оставшиеся комбинации ролей, длительные операции и сетевые гонки, провести проверку доступности и добавить визуальные эталоны после индивидуального просмотра. Firefox, WebKit и полный аудит со скринридером не выполнялись. Backend, OpenAPI, схема БД и семантика запуска не изменены.
