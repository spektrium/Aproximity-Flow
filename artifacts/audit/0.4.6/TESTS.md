# Протокол проверок

В таблице локальные измерения по этапам. Ноль означает успешное завершение процесса. Нет автоматического перевода FAIL в PASS при повторе. Длительные прогоны и результат GitHub Actions точного head фиксируются в [PR](https://github.com/spektrium/Aproximity-Flow/pull/99) после коммита материалов.

| Команда или проверка | Результат |
|---|---|
| main, go test -count=1 ./... | FAIL 1, 376 с. TestValidatePrivateKeyFileFailsFast, umask 077 превращала создаваемый файл в 0600. Проверка повторена при 022. |
| main, npm ci, npm test, npm run build, make build | PASS 0. Vitest 106. |
| main, go test -tags=integration -count=1 -timeout 40m -v ./tests/integration | FAIL 1, 1104 с, верхний уровень 116 PASS, 6 FAIL, 3 SKIP. Без pg_dump не прошли RestoreLocalInstallation, Schema31UpgradeAndHierarchyRestore, RestorePrivateDataBeforeManualConsumer, UpgradeFromV031TagKeepsHistory. Недоступен стандартный адрес bridge для PipelineV2. TrustedDockerBuildPushAndRun остановлен при подготовке Docker. |
| go test -count=1 ./... и go vet ./... после исправлений сервера | PASS 0, 57 с и 4 с. 29 пакетов с тестами и 8 без них. |
| go test -race -count=1 ./internal/git ./internal/engine ./internal/agent ./internal/secretprovider ./internal/variables | PASS 0, 5 пакетов, 249 с. Начат до последней правки repair. Полный race всех пакетов в этой таблице не подтверждён. |
| go test -tags=integration -count=3 -v ./tests/integration с фильтром TestExternalSecretBarrier.*, TestGitConnectionsIsolateNamesAndStartOnce, TestGitHubHTTPProbeUsesGitHubAPI | PASS 0, 33 из 33, 172 с. Последовательная серия с управляемыми барьерами. |
| go test -tags=infisical -count=1 -v ./internal/secretprovider -run '^TestInfisicalLiveContract$' | PASS 0 после исправления настройки UA. Отдельный повтор 4 с. |
| go test -tags=integration,infisical -count=1 -v ./tests/integration -run '^TestInfisicalRunner$' | PASS 0, 29 с, реальный провайдер и две Docker-задачи. |
| go test -tags=integration -count=1 -v ./tests/integration с фильтром TestReleaseS3TLSUploadAndLocalMigration и TestManagedStateS3 | Первый запуск FAIL 1, неверный относительный путь TLS при старте шлюза. После абсолютного пути PASS 0, 2 из 2 за 17 с. |
| Повтор полной integration после исправлений, до d282e2c | FAIL. При общей нагрузке Ansible завершил проверку с unknown за 200,73 с при deadline 180 с, MatrixDemoRunner не выполнил условие за 120 с. PipelineV2 не получил задание с неподтверждённой связью. Полные счётчики по завершении в PR. |
| PipelineV2 после d282e2c | Первый прогон FAIL на подготовке Docker, второй с установленным Git тоже FAIL. Диагностический clone показал ошибку upstream proxy к локальному адресу. На отдельном Alpine 3.22 с Git и прямым соединением с тестовым сервером PASS за 87,52 с. Время ожидания и проверки содержимого не менялись. |
| cd web, npm ci, npm run typecheck, npm run lint, npm test, npm run build | PASS 0 при разработке, 28 файлов и 112 Vitest. Для последней компоновки импорта отдельная сборка PASS. Проверка CSS меню добавлена позднее. |
| npm run generate:api и git diff --exit-code src/api/schema.d.ts | PASS 0 для основной схемы. После добавления repair_required типы и справочник сгенерированы заново. |
| cd web, npx playwright test --workers=1 | Локально FAIL на workspace-polish (loading), затем на live Ansible. Запущено 43 сценария, без глобальных retries. Import, доступы, граф, реальный shell, matrix, SSE reconnect и внешний retry прошли. Итоговые числа в PR. |
| bash scripts/docs/check.sh | Первый запуск FAIL 1 без архива stable. После bash scripts/docs/backfill-0.3.1.sh PASS 0, 101 страница. unittest 6 PASS, markdownlint 0 ошибок в 54 файлах. |
| bash scripts/github/test.sh | PASS 0, 238 с. Использует имитации публикации. |
| GITHUB_EVENT_NAME=workflow_dispatch sh scripts/github/version.sh v0.4.6-rc.1 | PASS 0. Сборка make VERSION=0.4.6-rc.1 CHANNEL=testing build прошла. |

## Сбои, воспроизведения и область

- На базе падали TestCatalogPagination, TestExternalSecretBarrierProjectChange и TestGitConnectionsIsolateNamesAndStartOnce. Последний увидел два перечисления, отправку по изменённому источнику и ложный успех при скрытом репозитории и ошибке записи. Отдельно упали GitHub probe, проверка ложного 204 на repair и потеря сессии при 401 Git. Исправления и ограничения перечислены в [реестре](FINDINGS.md).
- Для Infisical сначала упали 5 тестов карточки, после исправления прошли. Наблюдатель retry на базе остался на первой попытке. Отдельные попытки проверки выявили 429 при повторной инициализации пользователя и лишние элементы другого списка при широком селекторе. Проверка ограничена нужным списком с сохранением ожидаемого числа. Фокусный и полный сценарии наблюдателя прошли.
- В исходной полной integration пропущены S3, state S3 и RunnerSoak, отдельно четыре вложенных проверки планов и две CLI без tofu/terraform. Не считать пропуски успешными. Дополнительные теги integration,capacity и integration,infisical запускаются отдельно. Проверки не дают профиля максимального DAG, гонок в нескольких процессах и таймеров при длительной нагрузке.
- Первый [CI](https://github.com/spektrium/Aproximity-Flow/actions/runs/52406072853) на 2acf323 прошёл browser, web, images, security и workflows. Go FAIL в PipelineV2, исправлена фикстура. [Документация](https://github.com/spektrium/Aproximity-Flow/actions/runs/52406072943) FAIL из-за отсутствия регенерации справочника API, исправлено в 50a8a45. Вывод этого запуска не подтверждает финальную ревизию.

## Дополнение M1

- FAIL на 9b0697c. POST предварительной проверки вернул 404. Первый запуск сборки новой ручки выявил неверный аргумент WriteError, исправлено.
- PASS `go test -count=1 -tags integration ./tests/integration -run '^TestProjectSourceRoundTrip$'`. После добавления барьера запуска при регистрации hook 3,228 с. Проверены отказ без CSRF, ложное подтверждение, конфликт очереди и компенсация.
- PASS `go test -count=1 -tags integration ./tests/integration -run TestGitTalksToLocalGiteaAndForgejo`, обе локальные реализации с возвратом, 31,404 с.
- PASS `go test -count=1 ./...`, `go vet ./...`, `npm run generate:api`, `npm run build`, `npm run lint`, `npm test` (112). Справочник API обновлён. Сборка портала и проверка 101 страницы прошли. Для повторного запуска prepare.py требуется пустой рабочий каталог.
- FAIL старт Vite из-за блокировки завершённого процесса. После устранения исходный тест перехватил навигацию вместо API, 7/8. Ограничено правилом /api/v1. На повторно использованном сервере лимит входа 429, 2 PASS, 2 FAIL, 4 NOT RUN. PASS на новом процессе и базе `npx playwright test --project git --project status --workers=1`, 8/8 за 1,5 мин. Таймауты не менялись. Полный CI финального head приведён в PR.
