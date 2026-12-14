# Протокол проверки

Дата локальных измерений 14 декабря 2026 года. Ветка от bd938b3. Версия кода до фиксации отчёта f0db7f2. Отдельные запуски проводились по мере исправлений, без переноса статуса с main. Итоговый SHA ветки и результаты Actions приведены в описании PR. [Сценарии 01–30](TEST-MATRIX.md) и [ограничения](KNOWN-LIMITATIONS.md).

## Стенд

Linux amd64, лимиты 2 CPU и 8 GiB. Go 1.27.5, Node 24.22.3, системный Chromium 156, Docker 29.9.2 rootless VFS, Compose 2.40.3. PostgreSQL 18.7 с отдельной базой на тест. OpenTofu 1.8.11, Terraform 1.17.3. S3-compatible RustFS 1.0.7 с HTTPS и локальным CA. Для экономии места после первых прогонов тот же бинарник RustFS из контейнера запущен на хосте с отдельным тестовым bucket. На стенде ограниченная сеть, для checkout использована локальная сборка Alpine с Git и доверием к CA. Используются временные ключи. Полные логи, содержимое переменных и дампы в Git не включены.

## Результаты по этапам

| Проверка | Статус | Команда и результат |
|---|---|---|
| Go | PASS | `go test ./...`, `go vet ./...`, `go test -race ./...` после исправления OpenAPI. Код с тегом integration запускается отдельно |
| Контракты | PASS | `go test ./schemas ./cmd/flow ./internal/compiler ./internal/server` в составе общего запуска. `TestOpenAPIOperationsAreMounted` проверяет 103 пары, исходный тест обнаружил 13 ошибок. `npm run generate:api` обновил типы |
| Инструменты | PASS | `flow --help`, help команд lint, compile, server и runner. `sh scripts/ci/validate-config.sh all`, включая Compose и sh -n. [50 полных YAML](evidence/pipelines.csv), без inventory и файлов стороннего синтаксиса |
| Frontend | PASS | В web выполнены `npm run typecheck`, `npm run lint`, `npm run test` (31 в 11 файлах), `npm run build` и `npm run build:preview`. Входной JS 450,22 kB |
| Chromium, первый запуск ветки | PASS | 28/28 за 3,1 мин, до добавления отдельного SSE-сценария матрицы |
| Chromium с параллельной нагрузкой | FAIL | 27/28 за 6,8 мин. В отдельном повторе 3/4. В обоих случаях 40 с до первой строки Ansible истекли до имитации обрыва. При повторе запуск получил unknown. Это не свидетельство потери строки после reconnect |
| Отдельный Chromium matrix SSE | PASS | `npx playwright test --workers=1 --project=logs -g 'real matrix'`. Две настоящие регистрации и Docker, идентификация и тест за 1,4 мин |
| Chromium последовательно | PASS | Один worker, 29/29 за 5,2 мин. Проверены shell, матрица и Ansible с обрывом SSE |
| Интеграции до устранения проблем стенда | FAIL | Выход за 600 с, отдельный запуск за 611,8 с с ошибками сервисов, non-root checkout, чтения Docker events и trusted Docker. Повтор упёрся в отсутствие места. Исправлена исполнимость локального helper, подготовлены образы и освобождены слои временного RustFS |
| Интеграции all2 | FAIL | 1137,2 с при одновременных сборках и soak. 64 PASS, 1 FAIL из-за общего времени двух проверок прерывания bootstrap, 1 NOT RUN для опционального soak. Пройдены Docker, оба Git-провайдера, две SSH-цели, перезапуски, локальный registry, S3, оба CLI и 4 варианта plan/approval. [Имена и длительности](evidence/integration.csv) |
| Проверка bootstrap и очистки после исправления | PASS | repeats — оба режима bootstrap, MatrixDemoRunner и короткий RunnerSoak с проверкой очистки. Все три прошли за 104,854 с |
| Финальный локальный пакет | PASS | finalintegration на f0db7f2. Все 66 тестов верхнего уровня за 644,335 с без пропусков. Перед командой интеграций ниже заданы AFLOW_SOAK_RUNNERS=3 и AFLOW_SOAK_RUNS=2. Длительный прогон приведён отдельно |
| Пример A | PASS | Дополнительный запуск файлов v1 и v2 на сервере и Docker-раннере. В v1 три успеха, в v2 четыре после ручного Play. У каждой задачи одна попытка |
| Дополнения к большому пакету | PASS | forgejo — приватный Git checkout SHA (35,0 с). pair — реальные CLI и два независимых managed state, 6,9 с |
| Большая матрица | PASS | max — 128 Docker-задач за 292,8 с. Команда и интерпретация ниже |
| Непрерывная нагрузка | PASS | periodic — 61 запуск за 2 ч 00 мин 20,846 с. Учитывается отдельно от all2. Один остаточный том при принудительном завершении тестовых процессов описан в [измерениях](PERFORMANCE.md) |
| Установка | PASS | `make deb VERSION=0.3.2-audit`, dpkg-deb проверил amd64 и arm64. На Debian amd64 повторно выполнены установка 0.3.1 и обновление. [Протокол сервера, DEB и двух восстановлений](UPGRADE-REPORT.md) |
| Сканирование | PASS | `govulncheck ./...` после исправления пяти находок, `npm audit` и `gitleaks dir --redact --no-banner --max-target-megabytes 2`. Отдельно проверены все 20 коммитов кода через gitleaks git. См. [SECURITY-AUDIT](SECURITY-AUDIT.md) |
| Документация | PASS | `python -m unittest discover -s scripts/docs -p 'test_*.py'` (3), `python scripts/docs/reference.py --check`, `sh scripts/docs/check.sh`. Markdownlint 0 ошибок в 45 файлах, strict, полные примеры, ссылки и якоря 93 страниц, скан портала. Собрана версия 0.3.1 из снимка, preview из текущего дерева |
| Предварительные CI | PASS | [04b99e6](https://github.com/spektrium/Aproximity-Flow/actions/runs/49270771117), [cef00e8](https://github.com/spektrium/Aproximity-Flow/actions/runs/49284118349), [509ed46](https://github.com/spektrium/Aproximity-Flow/actions/runs/49286557513). Сборка образов, Compose и smoke, Go, web и браузер. Наличие внешних CLI и S3 в локальной серии не подразумевает их наличие в Actions |

## Повторение

Для интеграций указать AFLOW_TEST_DATABASE_URL с правом создавать одноразовые базы, Docker и доступный из bridge адрес локального Git через AFLOW_TEST_DOCKER_HOST. Подготовить тестовые образы по [.github/workflows/ci.yml](../../../.github/workflows/ci.yml). Передать AFLOW_TEST_ANSIBLE_IMAGE. Установить оба CLI и настроить тестовый S3 по условиям TestManagedStateS3 и TestReleaseS3TLSUploadAndLocalMigration. Если внешний ресурс не задан, проверить список фактически выполненных подслучаев в verbose-выводе.

```sh
go test -count=1 -tags=integration -timeout 40m -v ./tests/integration
go test -count=1 -tags=integration,capacity -timeout 25m -v -run '^TestMatrixAtCapacity$' ./tests/integration
AFLOW_SOAK_RUNNERS=3 AFLOW_SOAK_RUNS=61 AFLOW_SOAK_INTERVAL=2m \
  go test -timeout 135m -count=1 -tags=integration -run '^TestRunnerSoak$' -v ./tests/integration
```

Для Playwright использовать чистую базу, собранные бинарники и production web, задать AFLOW_E2E_BASE_URL, AFLOW_E2E_RUNNER и AFLOW_E2E_ANSIBLE_IMAGE. Запустить из web. Через AFLOW_E2E_CHROMIUM_PATH можно выбрать установленный Chromium. Тесты preview используют отдельную сборку. Не направлять сценарии первичной настройки на существующий сервер.

В [CSV](evidence/integration.csv) сохранены названия и время тестов без payload. Столбец batch различает исходный прогон и повтор. Строки подтестов вложены в родительский итог. Их время не суммируется с родительским. В [JSON](evidence/measurements.json) содержатся только агрегаты и обезличенные отсчёты.
