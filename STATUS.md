# Состояние

## 0.4.5 production polish, схема 36

- База `984bc5f8312e80575feadec76acbd3a7ba7fa75d` (merge PR #96). Ветка `fix/0.4.5-production-polish`. Тег, релиз, публикация и merge не назначались. `v0.4.5` на GitHub отсутствует.
- Мастер раннера читает официальный GitHub catalog, если частный Distribution не настроен. `Current()` остаётся подписанным каналом для `runner update`.
- Миграция `00036_distribution_grant_kind.sql` привязывает допуск скачивания к типу артефакта. Репетиция 35 → 36 отозвала короткоживущий grant и сохранила пользователя.
- Исправлены гонки согласования в инспекторе, `team_access` для пустой делегированной группы, пагинация внимания и серверный поиск.
- Локально прошли `go test ./...`, `go vet ./...`, race для engine/agent/distribution/identity, frontend typecheck/lint/94 Vitest/build, `scripts/docs/check.sh`, `scripts/github/test.sh`. Integration: `ok tests/integration 401.650s`. Playwright: 42 passed за 3.6 минуты.
- Публичный `v0.4.0`: манифест schema 2, DEB amd64 установлен, arm64 на amd64 отклонён. systemd и native arm64: BLOCKED. OpenTofu/Terraform: SKIP.
- Локальная репетиция `v0.4.5-rc.1` на `070c8ff34d2b3b1e37b807720ab098ee063b80f7` собрала DEB, OCI amd64/arm64, SHA256SUMS, SBOM и план публикации без записи в registry или GitHub Release. systemd-приёмка кандидата: BLOCKED.
- Отчёт: `artifacts/audit/release-0.4.5/`. Статус выпуска: **NOT READY** до systemd/arm64 приёмки и зелёного CI на точном head.

## UX 0.5.0, схема 35

- База `17591dbb7e879d34213ca4f403de0fba663648f9`. Ветка `cursor/ux-design-overhaul-0.5.0-cd8d`. Тег, релиз, номер версии и merge не назначались.
- Ежедневный UI больше не требует выбора организации. Bootstrap создаёт `Default` только если организаций ещё нет. Существующие tenant, ACL и секреты не переписываются.
- Навигация: обзор, проекты, запуски, «Требуют внимания», команды и доступ, администрирование. В проекте — вложенные Пайплайны, Конфигурация, Хранилище и Управление проектом. YAML остаётся в редакторе определения.
- Пустой селектор проекта на странице запуска заменён Project Switcher. DAG получил Fit, масштаб, pan, minimap, сворачиваемый инспектор и ряды для длинных цепочек. Согласование открывается в инспекторе ожидающей задачи.
- Глобальная история читает `GET /api/v1/pipelines`. Очередь внимания читает `GET /api/v1/attention` с полным счётчиком.
- Локально прошли `go test ./...`, `go vet ./...`, frontend typecheck/lint/94 Vitest/build, `scripts/docs/check.sh`. Integration: `ok tests/integration 453.755s`. Race для engine и agent прошёл. OpenTofu plan/apply и `TestManagedStateCLI` для tofu и terraform прошли. Playwright `e2e/logs.spec.ts`: 5 passed. Полный Playwright и GitHub Actions записываются после push.
- Отчёт: `artifacts/audit/ux-0.5.0/`. Это не merge, не тег и не релиз.

## Post-0.4.0 operational polish, схема 35

- База `3bb374886eb1d9f4c27648dfd98abec5f115348c`. Ветка `fix/post-0.4.0-operational-polish`. Тег, релиз, номер версии и merge не назначались.
- Исправлены подтверждённые дефекты эксплуатации: диагностика компилятора и частичное обнаружение документов, UI политики доверия, участники и права, политика согласования и согласование из запуска, безопасный прогресс и review плана, контекст блокировок, fail-fast проверка SSH-ключа, подписи inputs и DAG по зависимостям.
- Дополнительно: задача без окружения получает job CA, прокси, known hosts и private DNS; файл CA читается процессом задачи при снятых capabilities. Секреты окружения по-прежнему выдаются только через gate.
- Локально прошли `go test ./...`, `go vet ./...`, race для engine и agent, frontend typecheck/lint/76 Vitest/build, `scripts/docs/check.sh`. Полный integration run: `ok tests/integration 409.249s`. Playwright: 40 passed. Локальный OpenTofu 1.10.8: plan, согласование вторым пользователем, apply и destructive review. Реальный Proxmox не использовался.
- Отчёт: `artifacts/audit/post-0.4.0-operational-polish/`.

## Финальная подготовка 0.4.0, схема 35

- База `9c4e3fc11423267f49bd7c9494e429130d365a67`. PR #91 уже в `main`. Тег, релиз и публикация не назначались.
- Исправлены подтверждённые дефекты: поздний `finish` после отмены, 15-минутный срок масок внешних секретов, чтение уже сохранённого журнала после restart, ACL списка переменных окружения и кеша, weekly-разбор `FROM --platform`.
- Закрывающая проверка: маски снимаются только после commit терминального состояния. Rollback, cancel и ещё не зафиксированная потеря lease маски не снимают. `RedactStored` пропускает повторную внешнюю маскировку только когда масок уже нет; ошибка чтения масок остаётся отказом. Документы v1 и v2 получают секреты, разрешённые политикой попытки, без явного списка. v3 получает только названные секреты.
- Локально прошли `go test ./...`, `go vet ./...`, race для engine/agent/secretprovider/variables, frontend typecheck/lint/68 Vitest/build, `scripts/docs/check.sh`, `scripts/github/test.sh` и `TestUpgradeFromV031TagKeepsHistory`. Полный integration run: `ok tests/integration 406.380s`. Playwright: 40 passed за 3.5 минуты. Production Compose smoke: PASS. Backup/restore `flow_e2e`: 5 users, 38 projects, 20 runs, схема 35. Self-hosted Infisical: адаптер PASS и пайплайн `77219917-3c6e-4bd9-b984-0dffa4b63cb3` доставил запрошенный секрет без значения в журнале.
- Закрывающий прогон: `TestExternalSecretMasksFollowTerminalCommit`, `TestExternalSecretMasksClearedAfterLostLease`, `TestExternalSecretRedactFailsClosedAfterMaskLoss`, `scripts/docs/check.sh`. S3-compatible smoke на локальном SeaweedFS 3.80 с TLS: `TestReleaseS3TLSUploadAndLocalMigration` 0.91s и `TestManagedStateS3` 0.58s, включая отказ чужому пользователю. MinIO в этой среде не скачался.
- Отчёт: `artifacts/audit/release-0.4.0/REPORT.md`. Проверенный CI SHA до закрывающего коммита: `958f0577426056b14a713bfb8381a6421ffc9b70`. Обязательные проверки на нём прошли за 10 мин 14 с. Превышение на 14 секунд не считается блокером. Публичная установка из assets `v0.4.0` — приёмка после публикации. Перезагрузка гостевой ОС и Infisical Cloud US/EU не выполнялись.

## Точечные исправления раннера, схема 35

- PR #91. База `37ae0fc054687dbb08534a7b2a01560b61273c41`. Тег, релиз и публикация не назначались.
- Мастер после согласия включает и запускает службу. Пакет Debian не получает второй бинарник в `/usr/local/bin`. После регистрации через root файлы, включая `runner.lock`, принадлежат `aflow`.
- Сохранённый `data_dir` больше не затирается значением по умолчанию. Обновление пакета запускает только службу, которая была активна.
- `go test ./...`, `go vet ./...`, frontend typecheck/lint/Vitest/build и `scripts/docs/check.sh` прошли.
- В systemd guest мастер `sudo aproximity-runner` довёл службу до enabled/active, пайплайн `850ed907-27a6-4588-be5d-87493d7cdf7f` выполнил этот раннер. После обновления процесс совпал с установленным пакетом. Перезагрузка гостевой ОС не выполнялась.
- Docker-раннер с отдельной меткой после `docker restart` выполнил пайплайн `42e5533e-e232-420b-9a1a-fdc624808bf3`.
- `logs` учитывает выбранный config и data dir. `health` для отсутствующей регистрации отвечает `runner is not registered`. Doctor при HTTP proxy не требует прямого DNS.
- GitHub Actions на `e3155274782c8b94cc505d7c3b69481159bf115e`: `go`, `web`, `images`, `security`, `workflows`, `browser`, `verify`, `rehearsal / build` и native amd64/arm64 прошли. `stable-rehearsal` пропущен, потому что ветка не `release/`.
- TECHNICAL MERGE READINESS: READY для этого code head. Коммит отчёта должен пройти те же проверки. EXTERNAL ACCEPTANCE: INCOMPLETE. RELEASE 0.4.0: NOT READY.

## Финальная приёмка раннера, схема 35

- База `37ae0fc054687dbb08534a7b2a01560b61273c41`. PR #91. Тег, релиз и публикация не назначались.
- Потеря lease оставляет задачу `unknown`. Раннер останавливает контейнер попытки, сохраняет архив и не повторяет задачу. Следующая задача принимается.
- Один процесс протокола 2 выполняет одну задачу. Сервер отклоняет другую concurrency. OpenAPI теперь допускает только 1.
- `doctor` предупреждает об оставшемся контейнере или томе задачи, включая уже остановленный контейнер.
- `go test ./...`, `go vet ./...`, frontend typecheck/lint/Vitest/build и `scripts/docs/check.sh` прошли. Интеграционный прогон: 115 верхнеуровневых PASS, 0 FAIL, 0 SKIP. Ранее пропущенные 10 тестов выполнены.
- Живой soak 1803 с: 622 запуска, оба раннера, без неожиданных отказов. Self-hosted Infisical: 16/16.
- Перезагрузка гостевой ОС, native ARM64 и Infisical Cloud не выполнены. Отчёт: `artifacts/audit/runner-readiness/final-readiness.md`.
- TECHNICAL MERGE READINESS зависит от GitHub Actions финального head. EXTERNAL ACCEPTANCE: INCOMPLETE. RELEASE 0.4.0: NOT READY.

## Готовность раннера, схема 35

- База `37ae0fc054687dbb08534a7b2a01560b61273c41`. Протокол раннера 2, схема 35 и Module ABI не менялись. Тег, релиз и публикация не назначались.
- CLI получил запуск без аргументов, справку, `config`, `logs`, `health` и `doctor` со статусами PASS/WARN/FAIL/SKIP. `enroll`, `verify`, `drain`, `resume` и `update` сохранены.
- Живые проверки: регистрация, doctor, YAML v1/v2/v3, артефакты, project storage, отмена, timeout, два раннера, crash/restart, перезапуск сервера, Docker identity, DEB upgrade/remove/purge, self-hosted Infisical 16/16.
- `go test ./...`, `go vet ./...`, typecheck, lint, Vitest и frontend build прошли. Документация `scripts/docs/check.sh` прошла после backfill архива 0.3.1. Локальный `make release VERSION=0.0.2-dev` собрал DEB amd64/arm64, SBOM и манифест без публикации.
- Повторный integration run на PostgreSQL 18.7: 128 passed, 0 failed, 10 skipped. Последующие прогоны Ansible, Terraform и OpenTofu прошли. S3 не задан. Отдельный soak из 10 прогонов ранее прошёл.
- systemd guest: установка, пропуск без конфигурации, регистрация, start/stop/restart, задача и перезапуск контейнера. Живые Ansible и OpenTofu пайплайны завершились успешно. Обрыв API на 8 секунд не помешал задаче. Истечение lease оставило pipeline `unknown`.
- Убийство контейнера задачи и лимит памяти 16 МиБ завершили задачу ошибкой. Заполненный tmpfs 8 МиБ дал doctor FAIL и отказ записи состояния. Файловый секрет доставлен на проверенный ref. Private data переданы с systemd-раннера на Docker-раннер. Пакет arm64 установлен в контейнере arm64.
- `verify` теперь выполняет ту же диагностику, что и `doctor`.
- Перезапуск Docker daemon сохранил identity `dea4e93c`, контейнер снова стал healthy, задача `ef47fb51` завершилась успешно.
- Перезагрузка хоста, native arm64 и Infisical Cloud не выполнены. GitHub Actions этой ветки ещё не приняты. Статус: **NOT READY**. Отчёты: `artifacts/audit/runner-readiness/`.

## Внешние секреты, схема 35

- База `43918af75005d62f7535d18518310f241f94e856`. Миграции `00034_external_secret_providers.sql` и `00035_secret_provider_policy_revision.sql`. Сервер требует схему 35. Протокол раннера не менялся. Версия, тег и публикация не назначались.
- Повторный аудит закрыл гонки выдачи: отмена leased attempt, повторная проверка binding, отказ StageRotation при смене origin без нового Client Secret, запрет IPv6 documentation и discard, fail-closed чтение журнала после потери масок.
- Реальный self-hosted Infisical `v0.167.29` прошёл через Flow Server и Runner: v1, v2, v3, env и file, ручной запуск после смены значения, reconnect, disable, outage, Ansible, OpenTofu и registry. Значения не найдены в дампе секретных полей, журналах и артефактах. Cloud US/EU: NOT RUN.
- `go test -count=1 ./...`, `go vet ./...` и race-тесты прошли. Один локальный integration run с S3 TLS и soak: 115 passed, 0 failed, 0 skipped. Frontend typecheck, lint, 68 Vitest и build прошли. Нагрузка 10/50/100 завершилась без ошибок. Дамп базы с провайдером восстановлен, проверка соединения после restore вернула 200.
- Визуальные дефекты списка, mapping, сетевой политики и drawer исправлены и перепроверены в браузере.
- На `e10374f` проверка browser упала: `keeps production pages within the viewport` не нашла `#content h1`. Страницы организации, настроек проекта, переменных и секретов теперь сохраняют `h1` во время загрузки и ошибки. На `f7fbb249e58d429f8e49a834def6b3140e4bff87` GitHub Actions прошли, browser: 40 Playwright.
- Пустой список провайдеров проверен в браузере на English/light/1440 и Russian/dark/390. Один локальный integration run с S3 TLS и soak: 115 passed, 0 failed, 0 skipped.
- На `b4306482341e52771e6ef3e89ef1fe8e85875980` GitHub Actions прошли, browser: 40 Playwright. PR mergeable.
- PR #90 и релиз 0.4.0: NOT READY. Infisical Cloud US/EU: NOT RUN. Ограничения: `artifacts/audit/external-secret-management/MERGE-READINESS.md`.

## Готовность диалога запуска в PR #88

- В [следующем запуске browser](https://github.com/spektrium/Aproximity-Flow/actions/runs/50892593112/job/157092980136) тест каталога прошёл. Тест множественного выбора не дождался Resolve. При задержке списка организаций локально воспроизведена активная кнопка Run до появления диалога. Причина конкретного таймаута CI по журналу не установлена.
- Теперь кнопка доступна после готовности страницы и рабочей области. Загрузка истории и конфигураций учитывает организацию текущего проекта, что устраняет повторный запрос при синхронизации организации. В тесте задержан реальный ответ списка организаций. Сборка, линтер, 68 тестов Vitest и 4 связанных сценария Playwright прошли локально. Таймауты, сервер и права не менялись.

## Каталог модулей в PR #88

- В [browser, CI #217](https://github.com/spektrium/Aproximity-Flow/actions/runs/50888312221/job/157078224837) Playwright ждал доступности проверки v3 в течение 60 с. При задержке ответа об организациях удалось воспроизвести сброс выбора проекта. Каталог теперь дожидается готовности рабочей области, повторно открывает выбор при уточнении организации из ссылки и игнорирует ответы предыдущих запросов.
- В тест добавлена задержка запроса без подмены ответа и проверка ID проекта. Локально прошли npm run build, npm run lint, 68 тестов Vitest и 5 сценариев Playwright из compiler и ux в Chromium с PostgreSQL. Отдельно проверена ссылка из другой активной организации при задержке списка проектов. Сервер, миграции, проверка прав и таймауты сохранены.

## Интерфейс рабочей области, код 6502208

- База afc48bc. Обновлены обзор, выбор проекта, импорт, отображение прав и инфраструктура. Каталог строит шаги по дескрипторам v3. Редактор требует повторной проверки при изменении текста. [Архитектура](artifacts/audit/frontend-ux/UX-ARCHITECTURE.md) и [сопоставление функций](artifacts/audit/frontend-ux/FEATURE-PRESERVATION-MATRIX.md).
- [Проверки](artifacts/audit/frontend-ux/TEST-REPORT.md) прошли для 68 тестов Vitest, 40 Playwright и 27 пакетов Go. В исходном интеграционном прогоне прошли 87 из 99. Оставшиеся 8 ошибок и 4 пропуска закрыты отдельными повторами. В [манифесте](artifacts/audit/frontend-ux/visual/manifest.csv) есть все 40 имён маршрутов.
- Схема 33 сохранена. Сервер, OpenAPI, миграции, протокол раннера, версия продукта и выпуск не менялись.
- **NOT READY**. Нужны [индивидуальная визуальная проверка](artifacts/audit/frontend-ux/VISUAL-ACCEPTANCE.md), дополнительные сочетания ролей и отказов, проверка доступности и сценарии генерации для остальных модулей. Отдельно проверить время раскрытия больших графов.

## Исправление финальной публикации 0.3.7

- В [run 50763964197, job 156769783519](https://github.com/spektrium/Aproximity-Flow/actions/runs/50763964197/job/156769783519) Skopeo отклонил ссылку с тегом и digest при анонимном скачивании manifest платформы. Теперь ссылка на дочерний manifest содержит только digest; проверка versioned index, config, layers и аттестаций сохранена.
- Fake Skopeo в policy tests теперь требует digest-only reference. Локально усиленный тест воспроизвёл ошибку до исправления (exit 1), после исправления весь `bash scripts/github/policy_test.sh` прошёл (exit 0); `bash -n` обоих изменённых скриптов прошёл. Реальный GHCR, Skopeo, ShellCheck и полный CI в локальной среде не запускались.
- Миграций и изменений runtime нет. Тег `v0.3.7` и его draft с 32 assets оставлены без изменений. Повтор старого run использует прежний commit; для следующей поставки необходимо отдельное решение владельца без перемещения тега или перезаписи digest.

## Кандидат 0.3.7, PR #86

База `21bfb9cb81f6fcf7fe172769a87f40a8d698d94f`. Код поставки `ee6bc88658c82f574dc6312f87ade2e8400fbbaa`. Схема **33**, протокол 2, Module ABI 1–3. Иерархия по умолчанию выключена. Версия не опубликована.

- 00033 сохраняет историческую привязку аудита. Неизвестные связи остаются только в системном журнале. Измерьте время backfill на копии. Для возврата нужна согласованная резервная копия. Проверены исходные SQL шести тегов, конкурентный запуск миграций и восстановление на отдельной базе.
- Исправлены продолжение CSV, изоляция запросов UI, отказ на несовместимой схеме и проверки поставки. Релизный образ сервера переведён на Alpine 3.25. Для обеих версий сборки `7169c913881af14631c9a7ed2fda57ad632e3998` прошли OCI, QEMU, Trivy, установка на нативных Ubuntu amd64 и arm64 и реальное задание через зарегистрированную systemd-службу.
- На `c9e30431f3663e2c1479d09417b59e15805be1c7` прошли 99 интеграционных тестов без пропусков и race четырёх пакетов. 59 Vitest и 36 Playwright проверены отдельно. [Протокол](artifacts/audit/v0.3.7-release-readiness/TEST-RESULTS.md) связывает результаты с ревизиями.
- Следующие шаги владельца описаны в [отчёте](artifacts/audit/v0.3.7-release-readiness/REPORT.md). Публичная установка, проверка аттестаций выпуска и полное внешнее восстановление не приняты. Следующие разделы описывают предыдущие этапы.


## Завершение продукта, ACL и релизная автоматизация

База `d04c4ac894fb63200940c959c15a4727966e2d25`. Добавлена миграция `00032_acl_runtime.sql`. Сервер требует схему 32. Протокол раннера 2. Module ABI 1–3. Иерархия остаётся выключенной, пока нет `AFLOW_HIERARCHY=on` или `aflow.hierarchy=on`. Версия, тег и публикация не назначались. Настройки репозитория не менялись.

- Каталог проекта сохраняет делегированные `environment.deploy`, `environment.approve` и `audit.read`. `GET /api/v1/projects/{id}/audit` требует видимый проект и `audit.read`. Системный аудит остаётся у администратора платформы. Управление участниками и группами получают руководители организации.
- Отзыв последнего иерархического источника снимает пользовательские гранты окружений. Retry записывает нового оператора до повторной проверки deployment gate.
- Матрица Actor × Operation × Scope для двух организаций, выключение иерархии, переход 31→32 и восстановление дампа прошли в интеграционных тестах. По умолчанию иерархия выключена.
- Резервирование occurrence требует `active AND NOT paused`. Ручной запуск Git-расписания разрешает ref, проверяет definition и вызывает существующий `CreateRun`.
- Публикация выбирает Latest среди опубликованных Release с assets, не считает source-only Release готовым дистрибутивом и анонимно проверяет слои через пустой authfile.
- Навигация обычного пользователя показывает только применимые разделы. Общие select и date controls используют стили приложения. Groups в боковом меню не дублируются.
- На `cf01df5fa28b55ac5b581f0befb28c9cd08297fe` прошли все 8 GitHub Actions, включая rehearsal/build, Trivy, SBOM и amd64 systemd. Репетиция собрала `0.3.5-rc.1` без публикации. Локально на дереве `4b75950a012c4d865c35f8ed07018c28fea56675` прошли `gofmt`, `go test ./...`, `go vet ./...`, race для изменённых пакетов, полный интеграционный набор за 326.785 с, typecheck, ESLint, 58 Vitest, production и preview build, 36 Playwright, документация, policy tests, shellcheck и actionlint.
- Следующий шаг владельца — ревью этой ветки и отдельный выбор следующей версии. Общий READY не заявляется. [Итог](artifacts/audit/product-completion/FINAL-READINESS.md)

## Поставка: production release pipeline


База `3cde8f8b6c8cc19c1048b41b751a2027fd1e0432`. Новых миграций нет. Схема 31. Протокол раннера 2. Module ABI 1–3. Лицензия AGPL-3.0-only. Теги, релизы и образы этим изменением не публиковались. Настройки репозитория не менялись.

- Исправлен `startup_failure` выпусков v0.3.3 и v0.3.5: проверка документации больше не запрашивает `pages: write` и `id-token: write`. Публикация Pages вынесена в отдельный workflow. Публичный выпуск добавляет образ `docs` и не использует тег `sha-<commit>`.
- Локально прошли `gofmt`, `go test` для `cmd/flow`, `internal/release` и `internal/engine`, `actionlint` 1.7.7, `shellcheck` 0.9.0 и `bash scripts/github/test.sh`. Две сборки DEB `0.3.5-rc.1` на этой машине дали одинаковые sha256. Docker, native arm64, systemd и анонимный GHCR pull здесь не принимались.
- Репетиция на `73b7022` остановилась на исправленных HIGH в Debian 12.15 образа сервера. Сборка обновляет пакеты сервера, раннера и образа документации. На `39e6605` сервер и раннер обеих архитектур прошли скан. На `a956506` документация осталась на nginx 1.30.6-r1: незакреплённый `apk add` не снимает версию из `/etc/apk/world`. На `87fa75b` nginx обновился, amd64 прошёл скан, arm64 остался на Alpine 3.24 `busybox` 1.37.0-r32 (`CVE-2026-38754`, исправление 1.37.0-r33 для arm64 не опубликовано). Сборка ставит busybox из Alpine 3.25. На `e8fb23e` сканы server, runner и docs обеих архитектур прошли. Дальше Syft 1.58.0 отверг схему `deb:` у пакета раннера. Скрипт передаёт `.deb` как `file:`. Локальный Syft 1.58.0 на фиктивном `aproximity-runner_0.3.5-rc.1_amd64.deb` записал пакет `aproximity-runner` `0.3.5-rc.1` типа `deb`. Полный набор SBOM на GitHub ещё не принят. На `b22c003` проверка документации упала при записи `/etc/apk/repositories`: `Interrupted system call`. Тот же Dockerfile на `e8fb23e` собрался. Запись репозитория повторяется до пяти раз. `ci` на `e8fb23e` прошёл. Сами образы здесь не собирались: Docker не установлен. Ожидание `FLOW_LIVE_MISSED` в матрице увеличено до 30 с.
- Следующий шаг владельца — ruleset, environment `release` и видимость GHCR по [чеклисту](artifacts/audit/production-release-pipeline/OWNER-CHECKLIST.md). Общий production-ready не заявляется. [Итог](artifacts/audit/production-release-pipeline/FINAL-READINESS.md)

## Интеграция рабочей области и выравнивание продукта

База `b6fab615705e7f49f6fe351bc7fe26872542e163`. Новых миграций нет. Схема 31. Иерархия остаётся выключенной. Версия продукта не менялась.

- Изменения PR #82 не были предками `main`. Они добавлены отдельным squash-коммитом без переписывания истории. Более новый `main` содержал только пустой merge #81.
- `Start` снова проверяет право инициатора до запуска. Последнего активного владельца организации нельзя отключить или понизить. Чтение сетевых профилей требует те же системные и организационные права, что и запись. Субъекты окружений считаются по живым ролям.
- `/projects/:id` открывает обзор на данных проекта. `/pipelines` без выбранного проекта показывает запуски организации и не наследует последний проект. Администрирование отделено и возвращает в рабочую область.
- Локально прошли `go test ./...`, `go vet ./...`, race для identity, deploy и engine, 7 иерархических и 9 прочих интеграционных тестов на PostgreSQL 16.16, typecheck, Vitest 53, production build и Playwright `workspace-polish`. Полный интеграционный набор, образы и MkDocs в этой среде не запускались. Docs Actions run 50092423984 не стартовал из-за оплаты аккаунта.
- Следующий шаг — не включать иерархию по умолчанию, пока не закрыты отзыв активного lease, оператор отложенного действия, пагинация и аудит отказов. [Отчёт](artifacts/audit/workspace-product-polish/REPORT.md)

## Рабочая область и иерархический доступ

База `d4187ea1851e52f198fc70ecd05f7e678a4a681c`. Нужна схема 31. Протокол раннера и ABI прежние. Проверки системных прав включены. Иерархия выключена по умолчанию. Включать только на изолированной копии.

- Проверены переходы с 0.3.1 и 30, восстановление дампа и блокировка небезопасного отката. Перед обновлением сохранить БД, ключи и файлы.
- Прошли Go unit, vet, race для трёх пакетов, web build, lint, 52 Vitest, 35 разных сценариев Playwright в нескольких сериях и проверка документации. После сбоя отмены контейнера исправлена обработка ответа процесса и прошли три повтора. Повторный полный интеграционный прогон на `b7387b5` прошёл без пропусков (74 теста за 641 с). После правок прошли 8 целевых проверок, включая одновременное отключение администраторов. GitHub Actions для [#81](https://github.com/spektrium/Aproximity-Flow/pull/81) и [#82](https://github.com/spektrium/Aproximity-Flow/pull/82) заблокированы до запуска из-за оплаты или лимита аккаунта.
- Следующий шаг — проверить оставшиеся сценарии отзыва доступа и делегирования, серверную пагинацию, аудит и CI. [Отчёт и риски](artifacts/audit/hierarchy/REPORT.md) · [Снимки](artifacts/screenshots/hierarchy/README.md)

## Лицензия AGPL-3.0-only и готовность публичного репозитория

Основа `5362f311c727181c4c9f5f20beae8a11c2b3f5bb`. Схема 30, протокол раннера 2 и Module ABI не менялись. Новых миграций нет. Версия в CHANGELOG остаётся 0.3.2 в разработке.

- В корне лежит неизменённый текст GNU AGPL v3. SPDX: `AGPL-3.0-only`. Сервер показывает ссылку на соответствующий исходный код. Изменённая сетевая сборка задаёт `AFLOW_SOURCE_URL`.
- Actions на `c0df3221ef621ee4c39739be506708bb243c4de1`: `go`, `web`, `browser`, `images`, `security` и `verify` прошли. `rehearsal / build` собрал merge `6f698a8be4ab22e7441e98a1fc6265cd8942bf0e` как кандидат `0.3.2-rc.1` без публикации. `deploy` пропущен. Прогон `4d1a192` падал на скрытом `THIRD_PARTY_NOTICES.md`; это исправлено в `c0df322`.
- `go test ./...`, `go vet ./...` и `go test -race ./...` прошли локально. Frontend: typecheck, lint, 47 тестов Vitest и production build прошли. `TestUpgradeFromV031TagKeepsHistory` прошёл на PostgreSQL 16.16. Строгая сборка документации прошла после архива 0.3.1. Gitleaks 8.30.0, govulncheck и npm audit без находок в доступной проверке. Docker в этой среде не установлен: образы, Trivy, Compose config, Playwright и полный интеграционный прогон не запускались.
- Публичное открытие, публикация образов и заявление production readiness не делаются. [Итог](artifacts/audit/public-readiness/FINAL-READINESS.md) · [Чеклист владельца](artifacts/audit/public-readiness/OWNER-CHECKLIST.md)

## Подготовка публичного репозитория

База `be77e86b2d893a13cb2cff29842e80155646a59a`. Подготовлены публичная установка, галерея, материалы сообщества, CI, Pages, недельные проверки и выпуск по тегу с отдельным build-only запуском. Схема 30 и протокол 2 без изменений. Новых миграций нет.

- Локально прошли Go test, vet, race для engine и agent, сборка трёх бинарников, typecheck, lint, 45 тестов Vitest, production build и 33 теста Playwright в двух запусках с реальным Docker. В первом прогоне остался старый web/dist, а повторная проверка авторизации на том же стенде упёрлась в rate limit. Проверено после пересборки на чистом стенде.
- Сверены OpenAPI, 53 YAML-примера и сценария, Compose config, строгая сборка портала и ссылки Pages. Gitleaks, npm audit и govulncheck без находок. Собраны DEB amd64/arm64 и SPDX. Проверены apt на amd64 и локальный smoke с TLS PostgreSQL, регистрацией и артефактом.
- Полный интеграционный прогон завершился с ошибками Redis (место), Forgejo (тайм-аут), сети checkout и trusted Docker. Все четыре сценария прошли при отдельных повторах после предварительной загрузки Forgejo, настройки AFLOW_TEST_DOCKER_HOST, NO_PROXY и helper с Git. Также прошли Ansible, обновление со схемы 23 и восстановление дампа. Полный Docker build исчерпал диск VFS. Smoke выполнен на финальных стадиях с локальными сборками. В Actions на 16f6768 успешно собраны штатные образы amd64, проверены Compose и Trivy. Локальная сборка и проверка подписи с одноразовым ключом прошли. Для PR с изменениями упаковки добавлена репетиция multiarch без прав записи. Публичные пакеты, systemd и внешние контуры остаются на проверку.
- До изменения видимости нужны утверждение лицензии, проверка метаданных и прав, CI и репетиция релиза. [Матрица](artifacts/audit/public-readiness/TEST-MATRIX.md) · [Решения владельца](artifacts/audit/public-readiness/OWNER-CHECKLIST.md)


## Вход и первый запуск

- От `847a81c`. Выделен AuthLayout для /login и /setup. Диагностика /system доступна после входа. Добавлены безопасный возврат, уведомление об истечении сессии и обработка смены CSRF-cookie между вкладками.
- Локально прошли Go test и vet, интеграционный TestIdentityBootstrapSessionAndScope на PostgreSQL 18, typecheck, ESLint, 45 тестов Vitest, production build и 7 сценариев Playwright (identity, status, preview). Через локальный HTTPS-прокси проверены Secure/HttpOnly/SameSite=Lax, перезапуск сервера и выход. Скриншоты в `artifacts/ui/authentication/`.
- Нет миграций и изменений API. Риск при обрыве связи между bootstrap и logout — выданная сервером сессия может остаться активной. Для дальнейшей работы над SMTP и Advanced ACL нужны отдельные решения о восстановлении доступа, приглашениях и правах.

## Кандидат 0.3.2-rc.1

- Ветка от `70a6562`. Новых миграций нет. Схема 30, протокол раннера 2 и Module ABI 3 не повышались.
- `TestUpgradeFromV031TagKeepsHistory` и `TestStorageUpgradeFromSchema23KeepsLegacyCache` прошли на PostgreSQL 16. Файлы `00001`–`00023` совпадают с тегом `v0.3.1`. Непустой `system_context` блокирует понижение схемы 30. `pg_dump` / `pg_restore` сохранили пользователя, SHA, ref, контекст и журнал. Чужой ключ не расшифровал ciphertext.
- Комплект приёмки — `acceptance/0.3.2-rc.1/`. Пайплайны не копировались. ZIP собирает `scripts/pack.sh`. Proxmox, Forgejo, JFrog, OCI и systemd в этой среде не проверялись.
- Манифест перечисляет `Module ABI: 1-3`. Сборка пакетов и контрольные суммы — `artifacts/audit/release-candidate-0.3.2/distribution/BUILD.md`.
- На `45408548` GitHub Actions зелёные: `ci / go`, `ci / web`, `ci / browser`, `ci / images`, `documentation / verify`. Job `images` гоняет образы `0.0.0-integration`, не опубликованный `0.3.2-rc.1`.
- Следующий шаг владельца — изолированный стенд по `acceptance/0.3.2-rc.1/ACCEPTANCE.md`. Тег и публикация релиза не создаются. Вердикт кандидата и stable остаётся NO-GO.

## Диагностика очереди для 0.3.2-rc

- Основа `6c2a169`. Новых миграций нет. Схема PostgreSQL 30, протокол раннера 2 и Module ABI 3 не менялись. Политика выдачи задач не менялась.
- `queue_reason` различает отсутствие раннера, несовпадение меток, защищённый раннер, возможности ABI и секретов, offline, паузу, drain, Docker, занятый слот, зависимости, ручное действие, согласование, блокировку группы, блокировку окружения и неизвестный результат блокировки. Причина — категория сервера. Имя раннера и чужой проект в неё не входят.
- Проверены гипотезы системного контекста из ADR 0027. Имя актора и публичный URL читаются при выдаче. Git SHA, ref и бит защиты остаются в колонках. Нулевой UUID определения наружу не попадает. Подмена `AFLOW_REF_PROTECTED` и `AFLOW_GIT_SHA` в steps задачи не меняет выдачу.
- `go test ./...` и `go vet ./...` прошли. `go test -race` для engine, compiler, sysenv, deploy, executor, variables, git и cmd/runner прошёл. Сборки `cmd/server` и `cmd/runner` прошли. Интеграция PostgreSQL 16 по очереди, восстановлению, variables, deploy queue и новым причинам прошла. `TestProjectStorageBetweenPipelineRuns` остановился через 45 с, потому что Docker недоступен. Docker, soak, Playwright, OCI, Forgejo, Proxmox и JFrog в этой среде не запускались. Frontend: typecheck, ESLint, Vitest 32 и production build прошли.
- Следующий шаг — ревью этого PR. Дистрибуция, обновление с v0.3.1, backup и acceptance kit остаются отдельным PR после принятия. [Протокол](artifacts/audit/release-candidate-0.3.2/runtime/TEST-RESULTS.md)

Сервер требует схему PostgreSQL 30. Типизированная выдача credentials требует протокол раннера 2. Для задач с Managed State нужен Module ABI 2. Приватная передача файлов, подтверждённые планы и команды Project Storage требуют Module ABI 3. [Развёртывание](docs/deployment.md) · [Обновление](docs/upgrades/server.md)

## Системные CI-переменные

- [Issue #67](https://github.com/spektrium/Aproximity-Flow/issues/67). [ADR 0027](docs/adr/0027-system-ci-context.md). Сервер закрепляет Git metadata, источник запуска и решение о защите. Повтор запуска копирует этот контекст и не запрашивает провайдера заново. `AFLOW_SHA` остаётся ревизией checkout и совпадает с `AFLOW_GIT_SHA`. Короткий SHA — 12 символов и не является идентификатором.
- Удаление тега запуск не создаёт. Неразрешённый annotated tag запуск не создаёт. Сдвинутый тег может стартовать, но `trust_reason` равен `tag_moved` и запуск не защищён. Поля pull request остаются пустыми: событие не доставляется.
- Условия `git`, `run`, `project` и `environment` считаются при создании запуска. Снимок не переписывается. Повторы меняют номер попытки и раннер, Git metadata сохраняется. Проектные переменные, секреты, dotenv и выходы шагов не заменяют `AFLOW_*`.
- Миграция `00030_system_context.sql`. Протокол раннера остаётся 2: новое поле grant `system_context` старый раннер игнорирует. Digest `examples/pipeline.yaml` остаётся `c5f34ede8e059cb7ecf5a0ccd5b229ded7ba48c274a487da17bef9fd5564e30d`.
- Страница запуска показывает ref, тег, короткий SHA, публичный trigger и каталог системных переменных без секретов. RU/EN.
- `go test ./...` и `go vet ./...` прошли. Frontend: `npm run typecheck`, `npm run lint`, Vitest 31 и `npm run build` прошли. Интеграция с PostgreSQL, Playwright и проверка страницы запуска в браузере не запускались: в среде нет PostgreSQL и Docker. Digest `examples/pipeline.yaml` проверен тестом компилятора.

## Навигация и ресурсы в PR #68

- [Сравнение экранов и карта маршрутов](artifacts/audit/full-system-0.3.2/ui-redesign/NAVIGATION-BEFORE-AFTER.md). Проектное меню заменяет глобальное. Документы отделены от истории. Окружения и хранилище открываются списком, создание вынесено в боковые панели.
- Появился GET /api/v1/organizations/{id}/pipelines с проверкой доступа, серверными фильтрами и страницами по 25 запусков. Дашборд получает статистику всего периода. В списках целей и объектов появились сведения о выкладках и версиях. Нет новых миграций, изменений протокола и зависимостей UI.
- Go test, vet, выборочные интеграции с PostgreSQL, Docker, OpenTofu и Terraform, 31 тест Vitest, typecheck, lint и обе сборки прошли. В первом прогоне Chromium прошли 30 из 31. После обновления сценария явного выбора проекта проверка артефактов прошла отдельно. [Покрытие и дополнительные прогоны](artifacts/audit/full-system-0.3.2/ui-redesign/BROWSER-TESTS.md).
- Ограничения прежних списков согласований, целей и опубликованных версий описаны в [аудите ресурсов](artifacts/audit/full-system-0.3.2/ui-redesign/RESOURCE-PAGES-AUDIT.md). Следующие шаги — ручная проверка PR и приёмка на внешних стендах. Релизная оценка не менялась.

## Аудит 0.3.2 после PR #24

- Ветка от `bd938b3`. В [ADR 0026](docs/adr/0026-static-matrix-deployment-safety.md) зафиксированы проверка размера до раскрытия, перенос аргументов v3, изоляция утверждённых планов и правила повторной выкладки. Исправлены освобождение блокировок до выдачи lease и пересчёт зависимостей после решения по approval. Новых миграций нет. Сохраняются схема 29, протокол 2 и Module ABI 3.
- Граф показывает доступные цели, подтверждение и результат каждого Play. Входной JS уменьшился с 542,41 до 450,22 kB. Исправлены пути OpenAPI. Все 103 описанные операции совпадают с маршрутизатором. [Скриншоты и проверки UI](artifacts/audit/full-system-0.3.2/UI-AUDIT.md).
- Финальный локальный прогон прошёл без пропусков, 66 интеграционных тестов и 29 сценариев Chromium. Прошли Go test, vet, race и govulncheck, typecheck, lint, 31 Vitest, production build, проверка 50 YAML, strict build и ссылки портала. Проверены PostgreSQL 18.7, Docker, 128 контейнерных исполнений, S3 TLS, два SSH-хоста, Terraform и OpenTofu, обновления с 0.3.1 и development, восстановление из локальной копии. [Протокол и повторные проверки](artifacts/audit/full-system-0.3.2/TEST-RESULTS.md).
- За два часа на трёх раннерах прошёл 61 pipeline, 244 попытки без повторов. После остановки остался том последней попытки. В тестах добавлено ожидание очистки. При одновременных сборках наблюдались таймауты Docker и старта Ansible. Серию на два часа после правки teardown не повторяли.
- **NOT READY**. Следующий шаг — [изолированная приёмка](artifacts/audit/full-system-0.3.2/HOME-LAB-ACCEPTANCE.md) на отдельных хостах, подтверждение Git webhook, TLS registry, systemd и восстановления из внешней копии. [Итог и риски](artifacts/audit/full-system-0.3.2/RELEASE-READINESS.md).

## Группы задач и статическая матрица на этапе PR #24

- [Issue #12](https://github.com/spektrium/Aproximity-Flow/issues/12). [ADR 0025](docs/adr/0025-job-groups-and-matrix.md). `group` — метка внутри стадии. Матрица по-прежнему раскрывается в обычные задачи. `include` и `exclude` называют все оси. Одна матрица — не больше 128 задач, документ — не больше 160. Двести комбинаций отклоняются. Динамический список окружений отклоняется.
- Необязательная ручная задача остаётся `manual.blocking: false` или `optional` вместе с `when: manual`. Повторный Play не создаёт вторую попытку. Секреты, блокировки и окружения остаются серверными. Файл окружение не создаёт.
- Новой миграции нет. Старые снимки не получают полей группы. Протокол раннера и ABI не меняются: значения осей приходят обычными переменными окружения. Digest `examples/pipeline.yaml` остаётся `c5f34ede8e059cb7ecf5a0ccd5b229ded7ba48c274a487da17bef9fd5564e30d`.
- Граф сворачивает группу из двух и более задач, показывает счётчики и не считает группу успешной, пока успешны не все участники. Поиск графа фильтрует имя, экземпляр и значения матрицы и подписан отдельно от поиска списка задач. Запуск всех видимых ручных задач спрашивает подтверждение и вызывает существующий Play для каждой.
- `go test ./...` и `go vet ./...` прошли. В том числе digest `examples/pipeline.yaml`, схемы примеров и ключ `group`. `go test -race ./internal/compiler/ ./internal/engine/ ./cmd/flow/ ./schemas/` прошёл. Frontend: `npm run typecheck`, `npm run lint`, Vitest 27 и `npm run build` прошли. Vite предупредил о чанке больше 500 КБ.
- Интеграция с PostgreSQL, Playwright по живому серверу и deployment на стенд в этой среде не запускались: нет Docker и PostgreSQL. Поведение графа проверено компонентным тестом: сворачивание, фильтр одного экземпляра и событие запуска ручных задач. Для реального запуска нужны заранее созданные окружения, раннер и политика сервера.

## UI/UX и потоковое выполнение 0.3.2

- Добавлена группа ресурсов, доступ к проектным разделам из компактного меню и клавиатурные подсказки. Обновлены оформление select, выбор нескольких параметров запуска, focus management и очередь уведомлений. У существующих разделов сохранены маршруты и права доступа.
- V3 передаёт вывод shell, hooks и поддерживаемых CLI-модулей во время выполнения. Runner маскирует части секретов до записи spool. Viewer показывает SSE-соединение и опциональное время приёма текста сервером.
- Проверены shell и Ansible с реальным runner, Docker и PostgreSQL 18, догрузка через SSE, маскирование и отмена. Матрица Chromium, локальные результаты и известные инфраструктурные ограничения приведены в [отчёте](artifacts/ui-polish/0.3.2/TEST-RESULTS.md).
- Схема 29, протокол раннера и ABI модулей сохраняются. Следующий шаг — ревью UI и проверка поведения отдельных нативных select в браузерах без поддержки `base-select`.

## Стабилизация 0.3.2

- Полный аудит от `e39adda`. Защищённые Play и Retry требуют `pipeline.run_protected`; право deploy в окружении его не заменяет. Отзыв deploy у инициатора завершает выкладку с `environment_forbidden`. `ansible.playbook` получил `require_hosts: any|all`. Журнал inventory не содержит host variables. Workspace попытки принадлежит пользователю образа и имеет режим `0755`; helper не следует по symlink внутри пути. Подготовка этого каталога оставляет только `CAP_CHOWN`: при полном сбросе capabilities `chown` для непривилегированного `USER` завершается отказом. Файловые helper после этого запускаются от владельца volume.
- Локально прошли `go test ./...`, `go vet ./...`, race для изменённых пакетов, PostgreSQL 16 и схема 29 для очереди, секретов, миграции, storage upgrade и новой матрицы Play/Retry. Frontend typecheck, ESLint, 22 Vitest и production build прошли. Docker, Playwright, soak, обновление с живой 0.3.1 и приёмка Ansible/OpenTofu в этой среде не запускались. [Аудит](artifacts/audit/0.3.2/SUMMARY.md)
- Предпросмотр отражает схемы 0.3.2. Архив портала 0.3.1 собирается из проверенного снимка с контрактами тега. CI проверяет `/0.3.1/`, `/stable/` и `/preview/`.
- Обязательная shell-ошибка останавливает шаг и его зависимые задачи. `finally` сохраняет первичную причину в журнале. Ручной запуск и Retry проверяют собственное право deploy у оператора. Архитектура PostgreSQL-очереди и согласование инфраструктурного плана сохраняются.
- Проверены пустой inventory и отсутствие целей Ansible, локальные plays, SSH с правильным, неизвестным и изменившимся host key, недостающие CLI, а также запись в workspace без checkout от непривилегированного пользователя. Файловые секреты принимают UTF-8-файлы в интерфейсе. В журнале сохраняется общий поток попытки.
- Локально прошли Go test, vet и race, frontend typecheck, lint, Vitest, production build, Playwright, MkDocs strict, Markdownlint, Gitleaks и smoke портала. Проверены PostgreSQL 18 со схемой 29, OpenTofu и Terraform с согласованным планом, локальное хранилище и S3 через TLS на тестовом endpoint Moto.
- Для дальнейшей приёмки нужны домашний Ansible inventory и реальные execution images. Сохраняются схема 29, протокол раннера 2 и Module ABI 3. [Обновление сервера](docs/upgrades/server.md) · [Рецепт Ansible](docs/portal/recipes.md#ansible)

## Unified Storage — 0.3.2

- [PR #18](https://github.com/spektrium/Aproximity-Flow/pull/18) содержит управляемый state, приватную передачу между заданиями, подтверждение неизменяемого плана Terraform/OpenTofu и версионируемые файлы проекта. Local работает по умолчанию. Настроенный S3 обрабатывает запросы через сервер.
- Подтверждены живые Terraform и OpenTofu, PostgreSQL, TLS на SeaweedFS, межраннерная передача, восстановление из локального снимка и Chromium. Проверки и версии компонентов перечислены в аудите.
- Релиз ожидает приёмку на реальном Proxmox и production-образах. Перенос всех классов между backend, настраиваемые политики проекта и часть эксплуатационных критериев открыты. [Аудит и матрица](docs/audit/unified-storage-0.3.2.md)

## Портал документации

- Русский портал для 0.3.1, поиск, темы, рецепты и справочники, извлекаемые из контрактов. Релизный снимок и preview обслуживаются отдельным непривилегированным контейнером.
- Проверены strict MkDocs, полноформатные примеры, ссылки и якоря, содержание артефакта, Chromium, локальный TLS через Traefik, смена образа и откат.
- Схема PostgreSQL и ABI раннера без изменений. Домашний DNS и публикация через Woodpecker/JFrog требуют настройки владельцем и проверки содержимого. [Аудит](docs/audit/documentation-portal-15.md) · [Портал](docs/index.md)

## Подготовка 0.3.1

- Ветка `release/0.3.1` от `6ee3698`. Path Filters используют Git trees двух SHA, сохраняются при rerun и поддерживают ручной запуск с обычными approvals. История показывает resolved inputs. DEB prerelease упорядочивается перед stable.
- PASS: `make check`, CLI и JSON Schema для примеров, Compose config, 16 Chromium, PostgreSQL и Docker для целевых сценариев, backup/restore базы, S3 TLS и multipart, Ed25519-манифест и DEB для amd64/arm64. На Debian 13 подтверждено обновление amd64 с сохранением identity. Soak на трёх раннерах: 20 запусков, 60 попыток, без дублей. OpenTofu с локальным state прошёл с бинарником 1.8.8.
- Production Docker build заблокирован нехваткой места в VFS при распаковке базовых слоёв. Полный интеграционный пакет не прошёл. В v2 checkout первый тест не достиг Git fixture из bridge, повтор не дошёл до маркера запуска. Прогон с приватной registry fixture завершился общим таймаутом. Целевой GitHub/Forgejo webhook, Proxmox и JFrog требуют независимой приёмки.
- Новых миграций и изменений ABI нет. Статус **NOT READY**. Остались проверка production OCI и чистой установки, стенд JFrog/Proxmox и P1 по отдельному одобрению сгенерированного saved plan. [Аудит и приёмка](docs/audit/release-0.3.1-readiness.md) · [Перенос CloudyConnect](docs/pipeline/cloudyconnect-migration.md)

## Pipeline DX follow-up — 2026-12-09

- Основа `576f360`. Миграция 23 добавляет источники выдачи, независимую проверку возможностей раннера и привязку job outputs к попытке и lease. Scope v3 поддерживает env и файлы. Docker staging и spool используют отдельные правила восстановления.
- Проверены локальные сценарии PostgreSQL и Docker, передача outputs OpenTofu, Ansible через SSH, S3 TLS на SeaweedFS и soak 3×8. Проверки редактора и обновлённой формы прошли в Chromium. [Дефекты, проверки и ограничения](docs/audit/pipeline-dx-hardening.md#доработка-после-независимого-ревью)
- Для обновления используйте [порядок миграции](docs/upgrades/server.md). Для проверки на Proxmox и JFrog нужны доступные тестовые endpoints. [Файлы для отдельного acceptance-репозитория](acceptance/infrastructure/README.md)

## Pipeline DX и политика секретов — 2026-12-09

- Основа `f157ebc1c92aba659d55be5ac99dbf18a3317166`. Миграция 22 сохраняет прежний ciphertext и выделяет условия ref, раннера и окружения. Добавлены env/file delivery, многострочные значения, формы политики и поддержка смешанного регистра в именах.
- Новый раннер согласует типизированную выдачу, материализует файлы в tmpfs и маскирует поток до spool. Добавлены диагностика runtime-условий, передача v3 workdir, Ansible collections, OpenTofu destroy plan и фильтрация state outputs.
- Go tests/vet, 22 Vitest, сборки и 5 Chromium-сценариев прошли. Локальные PostgreSQL, Docker, Ansible с SSH и OpenTofu проверены. В общем интеграционном прогоне 37 прошли, сбой Git-фикстуры с конфликтом порта воспроизвести на отдельном повторе не удалось, S3 TLS и soak пропущены.
- Межзадачные outputs, тонкая область выдачи v3, список источников для каждого секрета и приёмка реальных Proxmox, S3 и JFrog остаются открытыми. [Аудит и совместимость](docs/audit/pipeline-dx-hardening.md) · [Миграция](docs/upgrades/server.md)

## Приёмка ADR 0021 — 2026-12-03

Заключение: **BLOCKED**. Автоматические проверки, которые эта среда может выполнить, прошли. Обязательные живые сценарии — reverse proxy с TLS, сервисные контейнеры, S3, обновление пакета раннера и реальное развёртывание — не запускались. `docker` в среде нет. Следующий крупный этап не начат.

`isolated`, `services-only` и `internal` — это Docker `--internal` на сети попытки. Это не доступ к корпоративной или домашней сети. Checkout идёт по `bridge`. `ssh.session` набирает процесс раннера. Сокет Docker, если выдан отдельно, говорит с демоном хоста. `restricted` не применяется. Таблица — [docs/deployment.md](docs/deployment.md).

Проверка `healthcheck_url` больше не ходит на metadata, link-local и loopback, не следует редиректу и не использует прокси процесса. Частный адрес развёртывания по-прежнему запрашивается. `image_digest` и `artifact_refs` не заполняются. Повтор снимка не отменяет внешнее применение. Блокировка при `unknown` не снимается сама. Принудительное снятие пишет `deploy.lock.force_release`. Старый раннер без service ABI 1 не получает задачу с сервисами или профилем `internal`.

| Проверка | Результат |
|---|---|
| `go test ./...` и `go vet ./...` | PASS |
| `go test -race ./...` | PASS, 37s |
| `npm run typecheck`, `lint`, `test`, `build` | PASS. Vitest 15. Предупреждение Vite о чанке больше 500 КБ |
| Интеграция PostgreSQL 16, полный пакет | FAIL пакета: 7 тестов требуют Docker и в этой среде его нет. Остальные тесты пакета не упали |
| `TestMigrationReadinessRollback`, очередь, обычная задача на protocol 1, `-count=1` | PASS, 1.244s |
| GitHub Actions `go`, `web`, `browser` на `ea939c5` | PASS. Push и pull_request, все 6 проверок. На `df4bd3c` pull_request `go` падал: тест симлинка читал журнал раньше, чем finish записал `failed` |
| Сеть попытки, PostgreSQL/Redis service, Nginx/Traefik TLS, живой S3, DEB и Docker update раннера, Ansible, OpenTofu, Artifactory, SSH | NOT RUN |
| Примеры `examples/v3/acceptance-*.yaml` | PASS компиляции. Исполнение NOT RUN |

Примеры используют существующие модули. `ansible-playbook --syntax-check` отдельным модулем нет: в примере `ansible.lint` и `ansible.playbook` с `check: true`. Checksum плана OpenTofu читается только из шага той же задачи, поэтому окружение закрывает и plan, и apply. Pull образа сервиса не получает login реестра.

## Окружения и выполнение — 2026-12-03

Аудит кода, а не документации: защищённые ref и секреты, ручной и плановый доверенный запуск, доверие раннера, очередь PostgreSQL, lease и fencing, журналы с sequence и offset, локальные артефакты и дедупликация webhook и расписаний уже были реализованы. Сеть задачи была частичной (`none`, пока политика раннера не ставит `bridge`). Несколько экземпляров возможны на общей базе, но локальный каталог артефактов не общий, и это не заявка HA. Окружения, согласования, записи развёртывания, блокировки, сервисные контейнеры, профили сети, свой CA, S3 и вычисление path-фильтров отсутствовали.

Сделано в этой ветке: сущность окружения и разрешения `pipeline.run`, `pipeline.run_protected`, `pipeline.retry`, `environment.deploy`, `environment.approve`, `environment.manage`, `secret.manage`, `runner.manage`. Согласование — отдельная строка и не занимает слот раннера. Блокировка окружения не снимается истечением lease. Откат — новый запуск. Сервисные контейнеры принадлежат попытке. Профили `isolated`, `services-only` и `internal` включают Docker `--internal`. `restricted` виден и не принудительно применяется. S3 проверяет checksum повторным чтением. Миграция не удаляет исходный файл.

| Проверка | Результат |
|---|---|
| `go test ./internal/... ./cmd/...` и `go vet ./...` | PASS на коммите этой ветки |
| GitHub Actions `go` на `3760b29` | FAIL: `TestMigrationReadinessRollback` ждал 19 миграций, схема уже 20 |
| GitHub Actions `go` и `web` на `82d77ee` | PASS |
| GitHub Actions `browser` на `82d77ee` | FAIL: `logs.spec.ts` получил 204 на первом `POST /runner/v1/acquire`. Пустой список сервисов сериализовался как JSON `null`, и обычная задача требовала service ABI 1 |
| `AFLOW_TEST_DATABASE_URL=postgres://flow:flow@127.0.0.1:5432/flow?sslmode=disable go test -tags=integration -count=1 -run 'TestMigrationReadinessRollback\|TestOrdinaryJobsStayQueuedWhenDeploymentsAreAttached\|TestEngineQueueAndLeases\|TestLogsAreChunked' ./tests/integration` | PASS, 0.810s, PostgreSQL 16. Обычные alpha и beta берутся раннером с protocol 1 |
| GitHub Actions `go` на `77b49ba` | Один прогон FAIL: `TestConcurrentAcquireTakesDistinctJobs`. `SKIP LOCKED` на строке запуска пропускал второй `acquire`, пока первый держал блокировку. Второй прогон того же коммита и `browser` прошли |
| `go test -tags=integration -count=20 -run 'TestConcurrentAcquireTakesDistinctJobs\|TestEngineQueueAndLeases\|TestOrdinaryJobsStayQueuedWhenDeploymentsAreAttached' ./tests/integration` | PASS, 13.1s, PostgreSQL 16. Свободный запуск берётся через `SKIP LOCKED`; если все подходящие запуски заняты, claim ждёт и берёт соседнюю задачу |
| Интеграция PostgreSQL, Redis, Docker, живой Git, Artifactory, SSH, Ansible, OpenTofu, private network, restart раннера с сервисами, multipart и миграция на живой S3 | NOT RUN в этой среде, если ниже не сказано иное |
| Сценарии 1–28 из задания | NOT RUN, кроме модульных проверок path-фильтров, политики допуска, S3-клиента на httptest и существующих тестов компилятора и очереди |
| Браузерные снимки новых экранов | NOT RUN: сервер с PostgreSQL в этой сессии не поднимался |

Не утверждается, что Flow безопаснее GitLab или Woodpecker.

## Аудит перед `0.2.0` — 2026-12-03

## Подготовка к v0.3.0

- Кандидат #10 синхронизирован с `main` и #11. Описания переменных занимают схему 20, развёртывания — 21. Прогоны PostgreSQL проверили новое развёртывание схемы и обновление с сохранением существующих переменных.
- Защищённые значения окружения выдаются защищённым запускам и маскируются по назначенному окружению попытки. Попытка с живой арендой блокирует ротацию выданного секрета. Политика раннера без внешней сети сохраняется при наличии sidecar-контейнеров.
- Docker-прогон подтвердил PostgreSQL и Redis с проверками готовности и DNS-алиасами, отсутствие внешнего маршрута по флагу сети и очистку после успеха. TLS-загрузка, multipart и перенос с диска прошли на SeaweedFS 4.57. Локальный прогон HTTPS-прокси с запрещённым прямым HTTP для раннера прошёл. Приёмка приватного JFrog, обновления пакета и отказов на целевой инфраструктуре остаётся в [чеклисте приёмки](docs/PR-10-COMPLETION-PLAN.md).

## Полировка интерфейса и навигация CI/CD — 2026-12-08

- Общие размеры кнопок, квадратные действия и стабильные колонки на графе, в инспекторе и истории запусков. Адаптивная сетка редактора конфигурации сохраняет прокрутку внутри графа. Счётчик стадий указывает завершённые и успешные задачи в подсказке.
- В журнале есть группы поиска, отображения и экспорта. Копирование полного доступного текста ограничено 4 МиБ и использует защищённый API выбранной попытки. Инспектор показывает статус, длительность и артефакты этой попытки. Полноэкранный просмотр показывает контекст и восстанавливает прокрутку при выходе.
- «Переменные» и «Секреты» открываются из проектного раздела пайплайнов. Старые адреса перенаправляются. Миграций и изменений API сервера в этом патче нет. [Аудит и маршруты](docs/design/ui-polish.md) · [Снимки до и после](artifacts/screenshots/global-ui-polish/)

| Проверка | Результат |
|---|---|
| Go | `go test ./...` и `go vet ./...` прошли |
| Frontend | TypeScript, ESLint, 22 Vitest, production и preview build прошли |
| Интеграции PostgreSQL и Docker | 4 целевых проверки прошли, включая права, журналы, артефакты и v3 |
| Chromium | 14 сценариев прошли. Проверены 20 маршрутов на шести ширинах в EN/light и RU/dark, повтор и ручной запуск, выбранная попытка, копирование и скачивание журнала |
| Покрытие | Шаги используют метки job, так как отдельной истории шагов по попыткам в API нет. Safari, Firefox и отдельный аудит WCAG не запускались |

## Первый этап редизайна переменных и секретов — 2026-12-08

- Вкладки настроек проекта используют общую таблицу и Drawer. Список поддерживает поиск по имени и описанию, полное значение обычной переменной открывается отдельно, удаление требует подтверждения. Раньше длинное значение растягивало строку, а создание занимало место над списком постоянно. [Скриншоты до и после](artifacts/screenshots/variables-redesign/)
- Для имени и описания есть отдельная операция редактирования, для значения — отдельная операция замены. Секреты возвращают только метаданные. Аудит и изменение записываются вместе. Миграция 00020 добавляет описание, сохраняя значения и действующие ограничения доступа. При откате теряются описания. [Контракт API и миграция](docs/adr/0010-variables.md#первый-этап-редизайна)
- Обычные переменные сохраняют CRLF, LF и завершающие пробелы. Секреты пока однострочные. Файловые значения, отдельные политики и фильтры по поддерживаемым ими областям относятся к следующему этапу. [Руководство и сценарий приёмки Ansible](docs/variables.md)

| Проверка | Результат |
|---|---|
| `go test ./...`, `go vet ./...`, TypeScript, ESLint, 15 Vitest, production build | PASS |
| PostgreSQL и Docker | PASS, целевые тесты миграции, API, прав доступа, защищённых запусков, раннеров v1 и v3 |
| Chromium | PASS, 3 теста проекта `redesign` с зависимостью `identity`. Drawer проверен на 1920, 1440, 1024, 768 и 390 px |
| Полный прогон v2 с checkout и перезапуском | PASS с доступным адресом Git-фикстуры и системным набором доверенных CA в тестовых Docker-контейнерах |
| Ansible с реальным SSH-хостом | NOT RUN |

В v3 ссылки на секреты пока разрешаются через объединённое окружение. Активная защищённая попытка блокирует замену и удаление секрета до завершения, сохраняя значение для маскирования журнала. Изоляция источников и поддержка файлов требуют отдельного изменения протокола.

## Woodpecker bootstrap — 2026-12-04

- Добавлены независимые check, integration и release workflow. Публикация через JFrog закрепляет OCI digest, сверяет DEB и Generic после загрузки и переключает подписанный канал последним. [Подключение и приёмка](docs/ci/woodpecker.md)
- Архивы Compose для сервера и раннера используют готовые образы версии. Архивы, метаданные и SBOM включены в подписанный манифест и список SHA256. [Установка](docs/ci/bootstrap-deployment.md)
- Для проверки на целевой инфраструктуре нужны приватный release-репозиторий, выделенный Docker agent и JFrog с отдельными правами для immutable paths и каналов. [Порядок выпуска](docs/ci/release-process.md)

| Проверка | Результат |
|---|---|
| Go tests, vet, проверка модулей, lockfile, TypeScript, ESLint, 15 Vitest, production build, примеры, shell и Compose | PASS |
| Woodpecker CLI 3.21.0 `lint --strict`, выбор версии для manual/tag и отклонение обычного push | PASS локально |
| Docker и PostgreSQL 18.7, интеграционные тесты | PASS, 32 теста. Опциональный soak — NOT RUN |
| Сборка runner binaries и DEB для amd64/arm64, установка и upgrade amd64 DEB в Debian | PASS локально |
| Production Compose, PostgreSQL TLS, миграции, frontend, Docker runner, задача и скачивание артефакта | PASS на локальных образах аудита `0.2.0` |
| Эталонный OCI archive, Buildx multiarch index, digest, signing, bundles, SHA256 и отказы публикации | PASS на локальном TLS registry и имитации API Generic/DEB |
| Полная сборка новых OCI-образов Flow через Buildx | BLOCKED, хост Docker исчерпал место на native snapshotter |
| Webhook/агенты реального Woodpecker, реальные JFrog permissions, APT GPG и установка на чистых VM | NOT RUN, требуют staging-инфраструктуру |

## Аудит перед `0.2.0` — 2026-12-03

Проверены изменения `e4c9b2b`–`ec73194` и правки аудита. Сервер требует схему 19. Новых миграций аудит не добавляет.

- Свежий grant сохраняет язык, shell, окружение и таймаут `finally` плана v3. Выходы шагов читаются из активного контекста. Стандартный вывод, ошибки и события попадают в журнал попытки. Завершение плана хранится до передачи артефактов. Прерванный план с неопределённым исходом не воспроизводится.
- Обнаружение Git-документов проверяет права до обращения к провайдеру. Запуск сверяет текущий SHA с предпросмотром. Для каталога модулей, документов и диалога запуска исправлены переносы и отступы. Снимки сделаны на 1440 и 320 px. [Скриншоты](artifacts/screenshots/v0.2.0-audit/)
- Production Compose включает TLS встроенной базы. Локальная проверка релиза сверяет бинарники и DEB с подписанным манифестом. Скрипт generic-публикации передаёт артефакты раньше манифеста и обновляет канал последним. [Развёртывание](docs/installation/server-docker.md) · [Сборка](docs/development/local-build.md)

| Проверка | Результат |
|---|---|
| Go | `go test ./...`, `go vet ./...`, `go test -race ./...`, `govulncheck ./...` прошли |
| PostgreSQL 18.7 и Docker | 33 интеграционных теста прошли, включая Gitea, Forgejo, миграции, v2 и v3, восстановление и доверенную сборку с локальным registry. В коротком нагрузочном прогоне 3 раннера выполнили 10 пайплайнов без повторных попыток |
| Клиент | Генерация типов, TypeScript, ESLint, 15 Vitest, production и preview build, 12 Playwright, `npm audit` прошли |
| Вёрстка | 19 экранов при 320, 390, 1366 и 1440 px. Отдельно проверены заполненный каталог модулей и окно запуска на 320 px |
| Пайплайн v3 | Chromium → запуск Docker → выход шага → журнал → артефакт. Принудительный перезапуск раннера посередине другой задачи сохранил одну попытку со статусом `unknown` |
| Production Compose | Локальные образы сервера и раннера `0.2.0` собраны. Сервер healthy с PostgreSQL 18.7 по TLS. Обычный и доверенный раннеры сохранили регистрацию после пересоздания контейнеров |
| Упаковка `0.2.0` | Подписанный манифест `testing` сверил бинарники и DEB amd64 и arm64. Изменённый бинарник отклонён. amd64 установлен в контейнере Debian, удаление и повторная установка сохранили identity и журнал. Локальная HTTP-фикстура подтвердила порядок загрузки и отказ перезаписывать версию |
| Примеры | Все 13 файлов YAML прошли `flow lint` |

Сборка и проверки выполнены локально с временным ключом. Для сетевых фикстур Docker использованы `AFLOW_TEST_DOCKER_HOST` и исключение этого адреса в `NO_PROXY`. Публикация в registry, Artifactory и APT, запуск ARM64 и systemd на чистой VM остаются отдельными проверками. Прямые модули передачи артефактов и внешние плагины ограничены возможностями стандартного раннера. [Известные ограничения](KNOWN_LIMITATIONS.md)

## Упаковка и установка — 2026-12-03

Упаковка новой миграции не добавляет. Вместе с языком версии 3 сервер требует схему 19. Второй CLI и второй каталог состояния не добавлялись: пакет ставит `/usr/bin/aproximity-runner`, identity остаётся `/etc/aflow/runner.json`, журнал — `/var/lib/aflow`.

### Что уже было

| Возможность | Состояние до этой работы |
|---|---|
| Подписанный манифест, каналы stable и beta, прокси скачивания | Implemented |
| `enroll`, `register`, `doctor`, `service`, `update`, `unregister` | Implemented |
| Development Compose со сборкой из исходников | Implemented |
| Production-образ сервера и Compose без `build` | Missing |
| Пакет Debian, APT и указатель канала | Missing |
| Версия, ревизия и канал в одном источнике | Partial: была только версия |

### Что сделано

- `make release` собирает linux/amd64, linux/arm64, оба DEB, SPDX из `go list -m` и npm lock, контрольные суммы и манифест схемы 1. Каталог `releases/<version>/` не перезаписывается. Указатели `stable`, `beta` и `testing` можно сменить. Тег `latest` не публикуется.
- Образы `deploy/server/Dockerfile` и `deploy/runner/Dockerfile` многоступенчатые. Сервер работает от uid 65532. Раннер остаётся root из-за сокета Docker. Rootless не заявляется.
- `deploy/server/compose.yaml` и `deploy/runner/compose.yaml` используют `image`. Сборка из исходников — `deploy/development/compose.yaml` и `deploy/runner/compose.dev.yaml`.
- Пакет зависит от `adduser` и `ca-certificates`. Docker не ставит. `postinst` не регистрирует раннер и не включает службу. Юнит ждёт `/etc/aflow/runner.json`. `apt purge` не удаляет журнал, если есть `execution.json` или spool.
- Повторный `enroll` сохраняет identity. Токен читается из stdin или файла. `drain` и `resume` пишут локальный файл и сообщают его следующим heartbeat. Права администратора они не обходят.
- Мастер показывает APT, DEB, Compose и бинарник только после проверки подписи. Непроверенный релиз команды скачивания не получает.

### Проверки

| Проверка | Результат |
|---|---|
| `gofmt`, `go test ./...`, `go vet ./...` | PASS. Тег integration не входил |
| `VERSION=0.3.0 RELEASE_CHANNEL=stable RELEASE_BASE_URL=https://artifacts.example/artifactory/flow-generic make release` и `make verify-release` | PASS. Подпись ed25519 принята. `sha256sum -c` принял оба бинарника и оба пакета. `aproximity-runner version --json` на linux/amd64: version 0.3.0, revision `307ea4320fb2`, channel stable, protocol 2. ARM64 — ELF aarch64, не запускался |
| `dpkg-deb -I` и `dpkg-deb -c` | PASS. Пакет `aproximity-runner` 0.3.0, amd64 и arm64, Depends `adduser, ca-certificates`, юнит и пример конфигурации на месте. `lintian` в среде нет |
| `go run ./cmd/flow lint examples/release/check.yaml` и `examples/release/artifactory.yaml` | PASS |
| `npm run typecheck`, `npm run lint`, `npm test`, `npm run build` в `web/` | PASS. Node v22.23.5. ESLint без замечаний после правки разметки. Vitest: 8 файлов, 15 тестов |
| Сборка и публикация образов, `docker compose pull`, чистая Debian/Ubuntu, установка пакета, systemd, регистрация на живом сервере, Artifactory, приватный APT, свой CA, обновление занятого раннера, перезапуск во время задачи, закрытая сеть | NOT RUN. `docker` отсутствует |
| Браузер в этой среде | NOT RUN. PostgreSQL и сервер здесь не поднимались |
| GitHub Actions `go`, `web`, `browser` на `06b8800` | PASS. Playwright: 12 тестов |

Собранный DEB не считается установленным. Описанный образ не считается запущенным production.

Сборка и пакет — `c78d1c4`. Интерфейс — `25d5e71`. Ревизия в проверенном бинарнике осталась `307ea4320fb2`: `make release` был запущен до коммита, и `-X` взял тогдашний `HEAD`.

## Язык пайплайна версии 3 и модули — 2026-12-03

Решение — [ADR 0019](docs/adr/0019-pipeline-language-v3.md). Спецификация — [docs/pipeline/v3/specification.md](docs/pipeline/v3/specification.md). Компилятор, очередь и протокол раннера не заменялись. Протокол остаётся 2. Новый сигнал — `module_abi`.

Сделано:

- Документ `version: 3` компилируется тем же снимком. Версии 1 и 2 сохраняют прежние digest. Шаг содержит `run` или `uses`.
- `defaults` и хуки `before`, `after`, `finally`. Пустой список отключает унаследованный хук. `inherit: true` дополняет его. `after` только после успеха основной последовательности. `finally` имеет отдельный timeout и не заменяет прежнюю ошибку.
- Реестр встроенных модулей 1.0.0: SSH, Docker, Compose, Ansible, Terraform, OpenTofu, файлы, HTTP, Git, секреты, артефакты, уведомления. `GET /api/v1/modules` отдаёт этот реестр. Страница Modules читает его.
- Локальный контекст и SSH-контекст. Вложенный SSH отклонён. Потерянная удалённая команда остаётся `unknown` и не повторяется.
- Раннер версии 3 держит контейнер и выполняет шаги по одному. Старый раннер с `module_abi` 0 версию 3 не получает.
- Секрет в плане — ссылка. Файл секрета пишется вне workspace и удаляется при cleanup.

Миграция `00019_module_abi.sql`. Сервер требует схему 19.

### Проверки

| Проверка | Результат |
|---|---|
| `go test ./internal/... ./cmd/...` | PASS |
| `go test ./internal/compiler/ -run TestVersion1DigestStaysPut` | PASS. Digest `c5f34ede8e059cb7ecf5a0ccd5b229ded7ba48c274a487da17bef9fd5564e30d` не изменился |
| Локальные хуки, граница shell, finally при ошибке, отмене и timeout, запрет повтора завершённого и unknown шага | PASS. `go test ./internal/executor/` |
| SSH в процессе: ключ, неверный host key, SFTP upload, вложенный `run`, quoting, обрыв без повтора, секрет вне workspace, symlink | PASS. Настоящий docker, Ansible, Terraform, OpenTofu, Compose и registry в этой среде не запускались |
| Docker, Compose, Ansible, Terraform, OpenTofu, внешний plugin на живом раннере | NOT RUN |
| `go test ./cmd/runner/ -count=1` | PASS после исправления. `TestRecoveryDoesNotReadAMissingGrant` |
| `npx playwright test --project=engine` | PASS. Сохранённый документ открывает окно запуска, Resolve читает снимок без Git ref, Run создаёт Run #1, отмена и повтор проходят. Тот же тест падал в CI на `105965e` и на `main` `307ea43`: окно отправляло ветку для сохранённого документа |
| `go test -tags=integration` | FAIL в CI на `ba00b9a`: `TestRunnerProcessRecoversDockerWithoutRepeatingCommand` падал с nil pointer в `observeAssignment`, потому что восстановление после запуска контейнера не получает grant. Пустой grant больше не входит в план версии 3. Повторный прогон integration в этой среде NOT RUN: docker нет |
| `npm run typecheck`, `npm run lint`, `npm test` в `web/` | PASS. Vitest: 8 файлов, 15 тестов. Страница Modules в браузере не открывалась |
| Редактор YAML с подсказками модулей и дерево шагов в инспекторе | NOT RUN. Каталог модулей добавлен, автодополнение редактора нет |

## Документы пайплайна и окно запуска — 2026-12-03

Решение — [ADR 0018](docs/adr/0018-pipeline-definitions.md). Компилятор языка, протокол раннера и вход не переписывались.

Сделано:

- Таблица `pipeline_definitions`. Источник `git` или `managed`. Пути `.flow.yaml`, `.flow/pipeline.yaml` и один файл непосредственно в `.flow/pipelines/`.
- `GET /api/v1/projects/{id}/definitions`, `POST .../definitions/discover`, `POST .../definitions/{id}` для enabled. Discover разрешает ref, читает файлы этого SHA и не создаёт запуск. Отсутствующий путь становится missing, его расписания выключаются, запуски остаются.
- `POST .../pipelines` принимает `definition_id`. Git-документ без подтверждённого ref не запускается и не подменяет последний снимок. Файл читается с разрешённого SHA.
- `POST .../launch-preview` возвращает commit, trust, inputs, метки раннера, короткое превью и имена защищённых переменных. Значения не возвращаются. Preview запуск не создаёт.
- Push с файлами пайплайна обновляет определения и стартует только те, чей триггер допускает ref. Ошибка чтения не откатывается на последний снимок. Коммит без таких файлов сохраняет прежний один запуск.
- Расписание Git-документа с ref перед минутой читает файл commit. Недоступный файл минуту не резервирует.
- Страница Pipelines показывает документы и окно запуска. Типы inputs: boolean, string, integer, number, choice, multi_choice.

Миграция `00018_pipeline_definitions.sql`. Откат удаляет таблицу и ссылки. Сервер требует схему 18.

### Проверки

| Проверка | Результат |
|---|---|
| `go test ./...` и `go vet ./...` | PASS. Тег integration не входит |
| `AFLOW_TEST_DATABASE_URL=postgres://flow:flow@127.0.0.1:5432/flow?sslmode=disable go test -tags=integration -count=1 -timeout 300s -skip 'TestRunnerEnrollsAndRunsAContainer\|TestGitTalksToLocalGiteaAndForgejo\|TestPipelineV2RunsCheckoutNetworkArtifactsAndRestart\|TestTrustedDockerBuildPushAndRun\|TestServerProcessRestartPreservesRunningDockerAttempt\|TestRunnerProcessRecoversDockerWithoutRepeatingCommand\|TestRunnerSoak'` | PASS на PostgreSQL 16. В том числе `TestGitDefinitionLaunchUsesTheCommit`: два файла обнаружены без запуска, запуск взял YAML commit `01234567…`, а не более новый managed-снимок, inputs записаны, повтор webhook не создал второй запуск, удаление файла пометило документ missing и сохранило историю |
| `TestRunnerEnrollsAndRunsAContainer`, `TestGitTalksToLocalGiteaAndForgejo`, `TestPipelineV2RunsCheckoutNetworkArtifactsAndRestart`, `TestTrustedDockerBuildPushAndRun`, `TestServerProcessRestartPreservesRunningDockerAttempt`, `TestRunnerProcessRecoversDockerWithoutRepeatingCommand`, `TestRunnerSoak` | BLOCKED: `docker` нет в PATH |
| `npm run typecheck`, `npm run lint`, `npm test` в `web/` | PASS. Node 22.23.5. Vitest: 8 файлов, 15 тестов. `npm run build` тоже прошёл |
| Chromium 1440×900 | PASS для этого окна. Светлая тема: список документов, resolve managed-документа без ref (`manual_without_ref`, inputs, метка `linux`, превью), запуск открыл Run #1 со статусом Queued и подписью Protected resources withheld. Тёмная тема: то же окно. Живой Forgejo и чтение YAML из настоящего Git в браузере не выполнялись |
| Живой Forgejo и JFrog | NOT RUN |

## Доверенный ручной запуск и расписание — 2026-12-03

Решение — [ADR 0017](docs/adr/0017-trusted-manual-and-scheduled-runs.md). Аудит — [docs/audit/daily-usage-2026-12-03.md](docs/audit/daily-usage-2026-12-03.md). Компилятор, протокол раннера и вход не переписывались.

Сделано:

- `POST /api/v1/projects/{id}/pipelines` принимает `ref` как ключ поиска. `protected`, `sha` и `repository` по-прежнему отклоняются. SHA записывается только из ответа Git. Неразрешённый ref запуск не создаёт.
- Защита ручного запуска требует администратора, активную интеграцию, совпадение clone URL, доказанный SHA и ref из `protected_refs`. Участник с правом записи получает тот же SHA без секретов. Пустой ref остаётся незащищённым.
- У расписания необязательный `ref`. Доверие записывается, если снимок сохранил администратор, и проверяется снова в минуту запуска. Неудачный запрос к Git не отменяет минуту: запуск есть, секретов нет. Команды берутся из снимка строки, не из файла на commit.
- Повтор сохраняет исходные trigger, ref и SHA. При подключённом Git commit должен оставаться на ref. Текущий пользователь должен иметь право защищать запуск. Pull request не защищается. Снятие ref из политики снимает защиту повтора.
- Аудит `engine.run.trust` и `engine.protected_grant` не содержит значений.

Миграция `00017_trusted_launches.sql`. Откат удаляет колонки доверия. Сервер требует схему 17.

### Проверки

| Проверка | Результат |
|---|---|
| `go test ./...` и `go vet ./...` | PASS. Тег integration не входит |
| `AFLOW_TEST_DATABASE_URL=postgres://flow:flow@127.0.0.1:5432/flow?sslmode=disable go test -tags=integration -count=1 -run 'TestClientCannotGrantProtectedStatus\|TestScheduleOccurrenceSurvivesAFailedInsertAndDST\|TestRerunUsesTheOriginalSnapshot\|TestScheduleIdentityDoesNotFollowAnUnrelatedSnapshot'` | PASS на PostgreSQL 16.15. Ручной запуск `refs/heads/main` администратором защищён, участник с правом записи получил тот же SHA без защиты, подмена SHA и pull ref отклонены |
| Frontend typecheck и браузер | NOT RUN: клиент получил только подпись решения, зависимости `web/` в этом прогоне не ставились |
| Живой Forgejo | NOT RUN |

## Аудит тестового релиза — 2026-12-03

Проверена сборка на базе `a7afdfc`. Исправлены отступы карточек, перенос вкладок настроек проекта и компоновка форм Git, импорта, артефактов и дистрибуции. При быстром переключении проекта или организации ответы предыдущего запроса больше не подменяют текущий список. Мастер подключения передаёт организацию и выбранную интеграцию в импорт.

Раннер отправляет объявленные артефакты до подтверждения успеха. Временный отказ допускает повторную передачу, перезапуск продолжает сохранённую попытку, превышение лимита завершает задачу ошибкой. Обновление бинарника проверяет журнал и ждёт подтверждения завершения. Доверенный Compose объявляет собственный том состояния, а установщик systemd сообщает об ошибках создания пользователя и загрузки юнита.

| Проверка | Результат |
|---|---|
| Go 1.27.4 | `go test ./...`, `go vet ./...`, `go test -race ./...` прошли |
| PostgreSQL 18.7 и Docker 29.9.2 | 31 интеграционный тест прошёл, включая Gitea, Forgejo, миграции, checkout, расписание, отмену, fencing и сборку с отправкой образа в локальный registry |
| Восстановление раннера | После остановки во время задачи и при временном отказе второго артефакта сохранились оба файла и одна попытка. Отказ по лимиту привёл к `failed` |
| Короткая нагрузочная проверка | 3 раннера, 10 пайплайнов, 30 попыток. Повторных попыток и продублированных строк лога не обнаружено |
| Compose | Все три конфигурации валидны. Обычный и доверенный раннеры вышли Online после пересоздания контейнеров с прежними регистрацией и томом |
| Клиент | TypeScript, ESLint, 15 Vitest, production и preview build, 12 Playwright. Проверены 18 экранов в светлой и тёмной темах на 320, 390, 1366 и 1440 px, а также заполненные Git-экраны на 320 и 390 px |
| Git в браузере | Gitea приняла токен. Проверены сохранение, фильтры, импорт одного репозитория в существующий проект и синхронизация |
| Примеры YAML | Все 7 примеров прошли `flow lint` |
| Зависимости | `govulncheck ./...` и `npm audit` завершились без зарегистрированных уязвимостей после обновления `x/crypto` и зависимостей тестового инструментария |

В среде аудита тестовые контейнеры получили CA сетевого прокси и доступный адрес HTTP-фикстур через `AFLOW_TEST_DOCKER_HOST`. Развёртывание systemd на чистой VM, внешний GitHub и Artifactory, перезагрузка хоста и многочасовая нагрузка остаются за пределами этого прогона. [Развёртывание](docs/operations/server-deployment.md) · [Синтаксис](docs/pipeline.md) · [Раннеры](docs/runners/installation.md) · [Скриншоты](artifacts/screenshots/test-release/)

## Git-подключения и дистрибуция раннеров — 2026-12-03

Движок выполнения, протокол раннера, аренды, fencing, попытки и язык пайплайна не переписывались. Новые миграции аддитивные и идут после `00014_trust_and_snapshots.sql`: `00015_git_providers.sql` и `00016_runner_distribution.sql`. Сервер требует схему 16. Откат `00016` удаляет настройки дистрибуции и допуски скачивания. Откат `00015` удаляет регистрации вебхуков и добавленные колонки репозитория.

Сделано:

- Несколько подключений Forgejo, Gitea и GitHub. Токен шифруется и не возвращается. Каталог репозиториев постраничный. Импорт по `integration_id` и внешнему id идемпотентен и пайплайн не запускает. Повторный импорт того же репозитория не создаёт второй проект.
- Вебхук регистрируется на `{AFLOW_PUBLIC_URL}/hooks/{id}`. Пустой публичный адрес не подменяется заголовком Host. Удаление подключения снимает только вебхук, который создал Flow.
- Секрет checkout приватного репозитория передаётся только контейнеру checkout.
- Подписанный манифест релиза, настройка источника на экземпляр и прокси скачивания. Постоянный токен репозитория артефактов в команду не входит.
- Команды `register`, `verify`, `doctor`, `service`, `update`, `unregister` у `aproximity-runner`. Обновление сверяет подпись и SHA-256, не создаёт новую identity и умеет откатить файл. Службу оно само не перезапускает.
- Страницы списка подключений, мастера, карточки, импорта, дистрибуции и команды установки. Реестр `registries` остаётся выключенным.

Не подтверждено этой средой и не считается готовым:

- Живые GitHub, Forgejo, Gitea и JFrog Artifactory. Локальная проверка Git шла через HTTP-заглушку на `127.0.0.1` и через интеграционный тест с поддельным API.
- Установка systemd на чистую виртуальную машину, Docker Compose раннера и обновление образа.
- Интерактивная регистрация на настоящем терминале. Покрыт путь без флагов, когда stdin не терминал.
- Сценарии с Docker из `tests/integration` не запускались: Docker в этой среде нет.

### Проверки

| Проверка | Результат |
|---|---|
| `go test -count=1 ./...` | Прошёл. Тег integration не входит |
| `go vet ./...` | Замечаний нет |
| `go test -race -count=1` для изменённых пакетов runner, server, git, distribution, engine, executor, compiler, identity, server, agent, platform | Прошёл |
| `go test -tags=integration -count=1 -run 'TestGitConnections\|TestIdentity\|TestMigration\|TestCompiler\|TestProtected\|TestEngine\|TestConcurrent\|TestRerun\|TestSchedule\|TestArtifactsStay\|TestLogs\|TestAssignment\|TestHeartbeat\|TestCancel\|TestRunnerEnrollment\|TestUnknown\|TestRunnerQueue'` | Прошёл на PostgreSQL 16. База `AFLOW_TEST_DATABASE_URL` |
| `TestGitTalksToLocalGiteaAndForgejo` и тесты Docker | BLOCKED: `docker` нет в PATH |
| `flow lint examples/release/artifactory.yaml` | Код 0, digest `379a53ff7f485b791092f4b652bdb8bcd4fea743c4c46ea9c3380db7ff50e6b9` |
| Frontend `vue-tsc`, Vitest, `eslint --quiet`, `vite build` | Прошли. Vitest: 8 файлов, 15 тестов |
| CI `browser` на `c0a8b8d` | Упал: `getByLabel('Токен')` совпал и с полем пароля, и с пунктом «Персональный токен». Спека теперь берёт textbox с точным именем |
| Интерфейс в браузере | Светлая и тёмная темы: список подключений, карточка, импорт `lab/flow` без дубля проекта, дистрибуция 1.4.0 и команда с `$AFLOW_DOWNLOAD_TOKEN`. Запись: `aproximity-flow-ui-walkthrough.webm` |

Следующий шаг — прогон тех же сценариев на настоящих Forgejo или Gitea и на generic-репозитории Artifactory, плюс установка раннера на чистую Linux VM. Фазы 10 и 11 не начаты.

Фазы 00–09 и укрепление pipeline v2 остаются ниже. Синтаксис документа версии 1: [docs/pipeline.md](docs/pipeline.md). Версия 2: [docs/pipeline/specification.md](docs/pipeline/specification.md).

## Приёмка runtime — 2026-12-03

Решение — [ADR 0015](docs/adr/0015-runtime-acceptance-trust.md). Компилятор, исполнитель, протокол раннера и модель восстановления не переписывались. Версии языка 1 и 2 сохранены. Этап B (capabilities, приватные registry, BuildKit, сервисы, cache, сеть, новые секреты) не начат.

Сделано:

- Клиент не задаёт `protected`, `sha`, `repository` и `ref`. Ручной HTTP-запуск не защищён и не хранит Git-личность. Webhook берёт clone URL из базы. Защищённый запуск требует активную интеграцию, тот же адрес, точный SHA и ref из `repositories.protected_refs`. Список задаёт владелец или администратор организации. Пустой список не защищает ничего. Расписание и pull request не защищены. Повтор пересчитывает статус по текущей политике.
- Inputs ручного запуска пишут снимок роли `execution`. Активная конфигурация — последний снимок роли `configuration`. Следующий запуск, webhook и расписание берут её.
- Ключ расписания — `schedule:<id>:<минута UTC в RFC3339>`. Пояс нужен для cron и отображения. Резервирование минуты и вставка запуска — одна транзакция. Старый ключ без UTC не переписывается.
- Поток артефакта продлевает срок чтения и записи до `AFLOW_STREAM_TIMEOUT` (по умолчанию 15 минут, не больше часа). `AFLOW_READ_TIMEOUT` и `AFLOW_WRITE_TIMEOUT` остаются на остальных маршрутах. Копирование не держит транзакцию. Отмена, потеря attempt и истёкший lease отклоняют объект до строки.

Миграция `00014_trust_and_snapshots.sql`. Откат удаляет роль снимка и `protected_refs`. Сервер требует схему 14.

API: `POST /api/v1/projects/{id}/pipelines` принимает только `inputs`. `GET` и `PUT /api/v1/projects/{id}/protected-refs` читают и заменяют список. YAML новых ключей не получил.

Безопасность: подмена repository, SHA, ref и protected через API отклоняется. Недоверенный контекст не получает защищённые переменные и сокет. Сокет по-прежнему требует защищённый раннер, метку `trusted-docker` и `AFLOW_TRUSTED_DOCKER`. Exactly-once для внешнего эффекта не заявляется: если исход нельзя установить, остаются `lost` и `unknown`.

### Проверки

| Проверка | Результат |
|---|---|
| `go test ./...` | Прошёл. Тег integration не входит |
| `go vet ./...` | Замечаний нет |
| `go test -race -count=1 ./...` | Прошёл |
| `AFLOW_TEST_DATABASE_URL=postgres://flow:flow@127.0.0.1:5432/flow?sslmode=disable go test -tags=integration -count=1 -timeout 25m ./tests/integration/` | Прошёл за 64.47 с. PostgreSQL 16.15, Docker 29.1.3 |
| `npm run generate:api && npm run typecheck && npm run lint && npm test && npm run build` в `web/` | Типы, lint и production build прошли. Vitest: 15 |
| Playwright, Chrome `/usr/bin/google-chrome`, сервер на `127.0.0.1:3000` | 12 прошли, включая запуск, отмену и повтор без флажка protected |

`TestTrustedDockerBuildPushAndRun` сделал checkout временного репозитория, `docker build`, push в registry этого теста, pull и запуск. Обычный раннер с heartbeat грант не получил. Удалены контейнер registry, его сеть и отправленный тег. `docker system prune` не запускался.

`TestRunnerProcessRecoversDockerWithoutRepeatingCommand` остановил процесс во время команды, оборвал ответы start, log и finish, отклонил один renew и поднял процесс снова. Старт контейнера и побочный вывод остались по одному. `TestServerProcessRestartPreservesRunningDockerAttempt` и `TestPipelineV2RunsCheckoutNetworkArtifactsAndRestart` прошли на том же демоне.

Не запускались отдельным живым процессом: отмена в момент повторного подключения к контейнеру и обрыв посередине байтов артефакта, которые шлёт сам раннер. Обрыв HTTP-клиента, повтор, квота, ошибка диска, порченный checksum и 512 МиБ покрыты `TestArtifactBytesMoveOverHTTP`. Истечение lease с исходом `unknown` покрыто `TestHeartbeatExpiryDoesNotReleaseLeaseAndCancelStaysUncertain` без контейнера. Живой recovery-тест успевает переподключиться до `lost`.

Вердикт этапа A: MERGE READY. Этап B не начат.

## Укрепление pipeline v2 — 2026-12-02

Решение — [ADR 0014](docs/adr/0014-runner-trust-and-artifacts.md). Версия 1 и её digest не менялись. Новый компилятор и версия 3 не заводились.

Подтверждено по коду и исправлено:

- Метка `docker-socket` и переменная `AFLOW_DOCKER_SOCKET` сами по себе отдавали сокет задаче. Теперь сокет требует защищённый раннер с меткой `trusted-docker`, защищённый запуск, явное `AFLOW_TRUSTED_DOCKER=true` и безопасный путь. Pull request и `refs/pull/` сокет не получают. Обычный `deploy/runner/compose.yaml` сокет в задачу не включает. Доверенная сборка — `deploy/runner/compose.trusted.yaml`.
- Выдача задачи не копировала в grant файлы, артефакты и разрешение сокета, поэтому раннер их не получал. Grant теперь их несёт.
- Потребитель выбирал файл по имени задачи без привязки к успешному attempt того же запуска и молча заменял одинаковый путь. Теперь берётся последний успешный attempt успешной задачи того же pipeline и проекта. Одинаковый путь у двух производителей — ошибка `artifact_collision`. Failed и canceled attempt файл не отдают.
- Одного флага `ArtifactsSent` не хватало на несколько файлов. Каждый путь пишется в `ArtifactsDone` после ответа 201. Повтор с тем же checksum не создаёт второй объект. `Finish` со статусом succeeded отклоняется, пока объявленные пути не записаны. Симлинк и отсутствующий файл переводят задачу в failed, а не оставляют attempt висеть.
- JSON-предел 8 МиБ остаётся для маленькой загрузки. Поток `application/octet-stream` по умолчанию до 128 МиБ, квота проекта 1 ГиБ, оба предела настраиваются.
- `env` всех шагов склеивался в одну карту. Окружение теперь принадлежит задаче: берётся первый шаг, `env` у шага версии 2 отклоняется.
- Cron смотрел только последний снимок проекта. Сохранение снимка синхронизирует `pipeline_schedules`. Тик читает активные строки, фиксирует минуту и создаёт запуск с ключом `schedule:<id>:<минута в поясе>` и тем снимком, который расписание хранит. Пропущенные минуты не воспроизводятся.

Миграция `00013_pipeline_schedules.sql`. Откат удаляет таблицу расписаний. Сервер требует схему 13.

### Проверки укрепления

| Проверка | Результат |
|---|---|
| `go test -race -count=1 ./...` | Прошёл до правки отказа симлинка. После неё тот же детектор прошёл для `cmd/runner`, `internal/engine`, `internal/executor` и `internal/compiler`. У `internal/artifacts` своих тестов нет |
| `go test -tags=integration -count=1 ./tests/integration` | Полный прогон после правки счётчика миграций и повторно после отказа симлинка. PostgreSQL 16.15, Docker 29.1.3, образ `alpine:3.22` |
| `TestPipelineV2RunsCheckoutNetworkArtifactsAndRestart` | Прошёл локально за 14.34 с. Checkout SHA, `apk` и HTTP, артефакты, dotenv, skipped, manual, один attempt после рестарта сервера, симлинк `/etc/passwd` получил `failed`. Первый CI на `d5031e5` упал: прогресс `docker pull` попал в общий вывод пробы, хотя тело ответа было `fetched`. Проба читает stdout отдельно |
| `TestArtifactStreamsKeepProvenanceAndLimits` | 1 МиБ, 20 МиБ, 100 МиБ, отказ сверх лимита, повторная загрузка, чужой путь, failed attempt |
| `TestDockerSocketIsNotGrantedFromTheYAMLTag` | Метка, неверный tag и pull request сокет не получили. Доверенный grant отменён без контейнера |
| `TestScheduleIdentityDoesNotFollowAnUnrelatedSnapshot` | Чужой снимок не стреляет. Восемь одновременных тиков дали один запуск |
| Frontend | Не запускался: клиент не менялся |

Сборка образа через сокет на этом хосте не выполнялась. Приватный registry, CA и прокси внутри задачи не добавлялись. Два процесса сервера для расписания не поднимались: гонку закрывает один `UPDATE` и ключ идемпотентности, проверено восемью горутинами в одном процессе.

Следующий шаг — не templates и не компоненты. Оставшиеся границы записаны в [KNOWN_LIMITATIONS.md](KNOWN_LIMITATIONS.md).

## Язык пайплайна, версия 2 — 2026-12-02

Версия 1 не переопределена. Её digest для `examples/pipeline.yaml` остался `c5f34ede8e059cb7ecf5a0ccd5b229ded7ba48c274a487da17bef9fd5564e30d`. Версия 2 собирается тем же пакетом `internal/compiler` в тот же снимок, который очередь уже исполняет. Решение — [ADR 0013](docs/adr/0013-pipeline-language.md).

Сделано и проверяется компилятором:

- Триггеры. План без push, tag, pull request и schedule не стартует от Git push. Доставка webhook записывается один раз и запуск не создаёт. Path-фильтр не считается совпавшим, потому что diff нет. Cron проверяется и ставится в `pipeline_schedules` при сохранении снимка.
- Типизированные inputs, выражение без eval, env отдельно от текста `run`. `default: all` не раскрывается. Булево не становится строкой в плане.
- Условие до очереди даёт задаче статус skipped. `needs.optional` снимает ребро только если зависимости нет или она пропущена условием. Падение запущенной задачи ребро не отменяет.
- Матрица до 16 комбинаций в порядке осей файла. `run` и `steps` вместе запрещены. Секреты, сервисы, блокировки, шаблоны и компоненты в файле отклоняются, а не игнорируются.
- `flow lint` и `flow compile` читают файл и не запускают задачи. Запуск с `inputs` пишет новый неизменяемый снимок. Переменные проекта не затираются env из плана.

Исполнение, добавленное для самостоятельного прогона:

- Задача раннера по умолчанию в сети `bridge`. `AFLOW_JOB_NETWORK=none` оставляет контейнер без сети. Сокет Docker задаче не выдаётся меткой. Условия выдачи — в разделе укрепления выше.
- Объявленные `artifacts.paths` раннер забирает после нулевого кода выхода. Зависимая задача получает файлы в `/workspace`. `dotenv` импортирует `KEY=VALUE` без shell.
- `on.schedule` создаёт запуск в совпавшую минуту. Пропущенная минута не повторяется.

Не сделано: сервисные контейнеры, шаблоны, компоненты, path-фильтры, согласования, блокировки, редактор inputs. Глобальный `docker prune` и пароли в `--build-arg` в примеры не входят. Внешние скрипты Dispatch и CloudyConnect по-прежнему должны лежать в репозитории проекта: Flow их вызывает и не подменяет.

Исходные файлы, которых не было в репозитории, лежат в [docs/pipeline/sources](docs/pipeline/sources). Скрипты, на которые они ссылаются и которых в материалах нет, не восстанавливались.

### Проверки языка

| Проверка | Результат |
|---|---|
| `go test ./...` | Прошёл. Тег integration в эту команду не входит |
| `go vet ./...` | Замечаний нет |
| `flow lint` пяти примеров | Код 0. Dispatch — 4 задачи, CloudyConnect — 14. Повторный прогон после укрепления — через `go test ./internal/compiler/` |
| `go test -tags=integration` | Результаты — в разделе укрепления |
| Frontend typecheck, lint, Vitest, Playwright | Не запускались: клиент не менялся |

Миграция укрепления — `00013_pipeline_schedules.sql`.

Модуль: `aproximity.dev/flow`. Версии и отложенный реестр возможностей зафиксированы в [ADR 0002](docs/adr/0002-bootstrap.md). Изоляция preview — в [ADR 0003](docs/adr/0003-preview-build.md). Локальный вход — в [ADR 0004](docs/adr/0004-local-identity.md). Компилятор — в [ADR 0005](docs/adr/0005-compiler.md). Очередь выполнения — в [ADR 0006](docs/adr/0006-engine.md). Раннер — в [ADR 0007](docs/adr/0007-runner.md). Журналы — в [ADR 0008](docs/adr/0008-logs.md). Git — в [ADR 0009](docs/adr/0009-git.md). Переменные — в [ADR 0010](docs/adr/0010-variables.md). Артефакты — в [ADR 0011](docs/adr/0011-artifacts.md). OpenAPI дополнен путями идентификации; пробы и каталог возможностей сохранили прежний смысл.

## Надёжность раннеров и восстановление — 2026-12-02

Исходный аудит с проблемами, рисками и тестами находится в [docs/testing/runner-reliability-audit.md](docs/testing/runner-reliability-audit.md). Архитектуру и матрицу совместимости описывают [ADR 0012](docs/adr/0012-runner-recovery.md), [протокол](docs/architecture/runner-protocol.md), [переходы состояний](docs/architecture/execution-state-machine.md), [reconciliation](docs/architecture/reconciliation.md) и [матрица версий](docs/testing/compatibility-matrix.md).

| Изменение | Основные файлы |
|---|---|
| Атомарные назначения и неизменяемые результаты, expiry, persistent Cancel, подтверждение `unknown` | `internal/engine/store.go`, `internal/engine/status.go`, `migrations/00011_runner_assignments.sql` |
| Proof регистрации, incarnation, credential rotation и revoke | `internal/engine/runners.go`, `internal/runnerauth`, `migrations/00012_runner_sessions.sql` |
| HTTPS, trusted proxies, maintenance и version handshake | `internal/server/runner_protocol.go`, `cmd/runner/transport.go`, `cmd/server/main.go`, `schemas/openapi.yaml` |
| Durable claim, состояние команды, восстановление Docker и log spool | `cmd/runner/execute.go`, `cmd/runner/spool.go`, `internal/executor/recovery.go`, `internal/logs/store.go` |
| Git push и запуск в одной транзакции | `internal/git/store.go`, `internal/engine/store.go` |
| Мастер регистрации, карточка раннера, причины ожидания, агрегаты, диагностика | `web/src/pages/NewRunnerView.vue`, `web/src/pages/RunnersView.vue`, `web/src/pages/RunnerDetailView.vue`, `internal/engine/diagnostics.go`, `cmd/runner/doctor.go` |

`00011` добавляет durable ключ выдачи, время назначения, время продления lease и защиту от второй активной попытки. `00012` добавляет session, минимальный протокол, состояние Docker, выбранный адрес сервера, архивацию и ID запроса регистрации. Для перехода сначала примените миграции и обновите сервер. Для уже работающего v1 раннера дождитесь окончания его текущего lease, затем обновите бинарник, оставив credential и каталог данных. Подробности в [инструкции обновления сервера](docs/operations/server-upgrade.md).

### Проверки

| Проверка | Результат |
|---|---|
| `go test ./...`, `go vet ./...`, `go test -race ./...` | Прошли. Интеграционные тесты конкурентной выдачи, replay, fencing и диагностики также запущены с `-race` |
| `go test -tags=integration -count=1 -v ./tests/integration` | 21 прошёл на PostgreSQL 18.7 с реальным Docker. Opt-in профиль нагрузки выполнен отдельно |
| Проверки сбоев | Потерянные enrollment, Start, log append и Finish ответы. Смена процесса раннера и отдельно процесса сервера во время выполнения. Подтверждены одна попытка, один старт Docker и единичный вывод |
| Транспорт | Неизвестная CA и redirect отклоняются. Клиент переживает замену leaf-сертификата той же CA с прежним credential |
| Frontend | Lint, typecheck, 15 Vitest, production и preview build прошли. 12 Playwright сценариев прошли на собранном сервере, включая мастер, heartbeat v2, диагностику, revoke и архивирование |
| Развёртывание | Собраны Linux сервер и раннер и Windows CLI. Обе Compose конфигурации проверены. Миграции и откат проверены на отдельной PostgreSQL базе |

Короткая проверка нагрузки на PostgreSQL и Docker запустила по два пайплайна в каждом профиле. В каждом профиле было шесть фактических попыток, без повторных попыток, повторных маркеров и самовольного запуска ручного шага. Цифры относятся к этому стенду и короткому прогону.

| Раннеры | Время обработки | p95 от создания job до выдачи | p95 доставки тестового маркера | Пик соединений пула | Пик локального spool по выборкам |
|---|---:|---:|---:|---:|---:|
| 1 | 14,66 с | 12,84 с | 0,53 с | 2 | 8214 байт |
| 3 | 5,92 с | 3,52 с | 0,48 с | 3 | 16435 байт |
| 10 | 6,94 с | 2,25 с | 0,17 с | 6 | 16428 байт |

Порядок воспроизведения, fault-инъекции и измерения описаны в [docs/testing/fault-injection.md](docs/testing/fault-injection.md). Скриншоты интерфейса хранятся в [artifacts/screenshots/runner-reliability/](artifacts/screenshots/runner-reliability/). Отдельно зафиксированы [границы реализации и незавершённая эксплуатационная приёмка](KNOWN_LIMITATIONS.md).

## Визуальная полировка — 2026-12-02

Перед изменениями снята рабочая сборка в Chromium. Кадры сверены с оригиналами и новыми high-fidelity референсами Aproximity Flow. Этот этап охватывает App Shell, Sidebar и детали запуска. По сравнению с исходной сборкой светлая тема разделяет фон, навигацию, белые панели и вложенные поверхности. Группы навигации имеют вложенные ссылки, линии и сохранённое состояние. Активный маршрут раскрывает родительские группы, а проект получает контекстные ссылки из видимых пользователю данных. Навигация в компактном режиме использует иконки Lucide с подсказками.

- Шапка запуска показывает статус, длительность, источник, инициатора и Git-метаданные при наличии. SHA можно скопировать. Повтор всего запуска использует исходный снимок, точный SHA и режим защиты, проверяет состояние и права и создаёт новый запуск. Повтор упавших задач использует существующие действия и сообщает, сколько задач удалось поставить в очередь.
- DAG получил режим «Стадии», масштаб, подгонку и полноэкранный режим. При выборе задачи выделяются её реальные зависимости. В панели задач работают поиск, фильтр состояния, контекстное меню и регулировка ширины мышью или клавиатурой.
- Инспектор показывает выбранную попытку, раннер и её длительность. Вкладки содержат журнал, именованные шаги из снимка, детали и артефакты задачи. Журнал поддерживает переносы, поиск с учётом регистра, переходы по совпадениям, полноэкранный режим и сворачивание секций по маркерам в выводе.
- Исправлена передача живого журнала через HTTP middleware. Раннер отправляет полные строки во время выполнения задачи и сохраняет незавершённый фрагмент до следующей записи. Выполнение шагов по-прежнему использует текущий протокол.

Миграция `00010_pipeline_context.sql` добавляет источник запуска, Git ref и инициатора webhook. Для старых запусков с известной доставкой восстанавливается тип Git push. Ветка и инициатор новых webhook сохраняются, когда провайдер передаёт эти поля. Откат миграции на тестовой базе проверен. `POST /api/v1/pipelines/{id}/rerun` добавлен отдельно от прежних маршрутов.

Визуальные отличия от референсов связаны с доступными данными. Фильтры бокового меню показывают состояния, счётчики видны в списке задач и фильтрах на данных запуска. Таймкоды отдельных строк и границы выполнения шагов отсутствуют в API. Инспектор показывает определения шагов и сворачивает секции с явными маркерами в выводе. Поиск использует текст с опциональным учётом регистра.

Финальные снимки в [artifacts/screenshots/visual-polish/](artifacts/screenshots/visual-polish/) получены в Chromium на PostgreSQL с запусками от Docker-раннера. Десять кадров охватывают обе темы при 1440×900 и 1920×1080, выполняющийся и упавший запуск, ручную задачу, свёрнутую навигацию, открытое меню запуска и полноэкранный журнал. Снимки предыдущей версии доступны в [artifacts/screenshots/release-preview/](artifacts/screenshots/release-preview/).

### Проверки полировки

| Проверка | Результат |
|---|---|
| `go test ./...`, `go vet ./...`, `go test -race ./...` и сборка | Прошли |
| Интеграционные тесты PostgreSQL 18.7 | 13 прошли, включая метаданные подписанного webhook, повтор исходного снимка с сохранённой защитой и откат миграции |
| Typecheck, lint, Vitest и обе веб-сборки | Прошли, включая 15 тестов Vitest |
| Playwright на чистом PostgreSQL | 12 прошли, включая приход новой строки во время выполнения задачи, полноэкранный журнал, поиск и фильтрацию, смену режима DAG, изменение ширины панелей и повтор завершённого запуска |
| `npm audit --omit=dev` | 0 известных уязвимостей в зависимостях приложения |

## Кандидат в тестовый релиз — 2026-12-02

Сверены четыре оригинала из `references/`, `docs/internal/agents/UI-REDESIGN.md`, `docs/design/ui-contract.md` и каталог экранов. Для общей оболочки, сетки дашборда и панели регистрации использован четвёртый оригинал. Для графа и инспектора взяты общие элементы всех четырёх вариантов. Исторические кадры из `artifacts/screenshots/redesign/` служат сравнением до изменений.

| Экран | Источник данных | Работающие действия и права |
|---|---|---|
| `/` | Видимые проекты, сводка запусков за период, раннеры организации и `/readyz` | Смена рабочей области и периода, переход к запуску или проекту. Создание проекта доступно владельцам и администраторам организации |
| `/pipelines` | Запуски выбранного проекта | Поиск по номеру, имени и SHA, фильтр состояния в URL. Запуск снимка требует записи в проект |
| `/pipelines/:id`, `/jobs/:id` | Снимок запуска, реальные зависимости, попытки, журналы и артефакты | Масштаб, выбор задачи и вкладки в URL, поиск и скачивание журнала. Ручной запуск, повтор и отмена учитывают права и состояние |
| `/runners`, `/runners/new` | Раннеры рабочей области, одноразовая регистрация, подтверждённый heartbeat | Поиск, фильтры, копирование команд, проверка связи. Регистрация и управление доступны владельцам и администраторам организации |
| `/projects`, `/configuration`, `/system` | Проекты, снимок YAML и диагностика | Переход к созданию проекта, проверка и сохранение YAML с защитой от сброса изменений. Диагностика по-прежнему доступна до входа |
| Поиск в верхней панели | Доступные страницы и видимые проекты рабочей области | Открытие по Ctrl/Cmd+K, фильтрация и переход клавиатурой |

В журнале исправлены переключение попыток, многострочный вывод, прокрутка и поиск. Повторный запрос запуска с тем же ключом возвращает один запуск при конкурентном обращении. Для панели запуска API отдаёт имя и порядок стадий из снимка, SHA при наличии, имя раннера и время попытки. В списках дашборда используются сводные ответы без задач и попыток. Для проверки регистрации требуется heartbeat после выдачи учётных данных. Ошибки действий сохраняются при автообновлении.

Кандидат использует текущую схему базы данных. Compose создаёт каталог для работы от UID 65532 и сохраняет файлы в томе `flow-artifacts`. Compose раннера разрешает пути к Dockerfile и конфигурации от корня репозитория. При заданном `AFLOW_PUBLIC_URL` мастер подставляет этот адрес в команду регистрации.

Снимки текущей сборки находятся в `artifacts/screenshots/release-preview/`. Снимки получены в Chromium на PostgreSQL с запусками, выполненными Docker-раннером. Мастер снят на этапе настройки до выдачи токена. Визуальные отличия от эталона связаны с доступными данными и действиями. Например, показаны фактические запуски, слоты и статусы базы. Ветка и автор отсутствуют в текущем API, темы и размеры сохранены.

### Проверки кандидата в Linux

| Проверка | Результат |
|---|---|
| `go test ./...`, `go vet ./...`, сборка сервера и раннера | Прошли |
| `go test -race ./...` с cgo | Прошёл |
| `go test -tags=integration -count=1 ./tests/integration` | 12 тестов прошли на PostgreSQL 18.7, включая Docker-раннер, Gitea/Forgejo, журналы, защищённые переменные, артефакты и конкурентный запуск с одним ключом |
| Frontend typecheck, lint, Vitest и обе сборки | Прошли, 15 тестов Vitest. Маркер фикстур присутствует только в preview |
| Playwright на новом экземпляре | 12 тестов прошли, включая bootstrap, доступ, YAML, отмену, переключение и скачивание журналов, heartbeat, поиск и раскладку 390/1366/1440/1920 px |
| Docker Compose | Сервер стартовал на пустом PostgreSQL от UID 65532. Файл в томе артефактов сохранился после пересоздания контейнера |
| Образ раннера | Контейнер зарегистрировался, отправил heartbeat, выполнил Docker-задачу и передал её журнал серверу |
| `npm audit --omit=dev` | 0 известных уязвимостей в зависимостях приложения |

При проверке сборок в облачной среде сертификат её прокси передавался через секрет BuildKit во временных копиях Dockerfile. Сертификат использовался на этапе загрузки зависимостей.

Расписания, окружения, отдельная очередь, GitHub и автоматический сбор объявленных файлов из контейнера задачи остаются открытыми задачами. Загрузка и скачивание артефактов через существующий протокол проверены.

## 00 — реализовано

- Сервер: конфигурация из окружения, пул PostgreSQL в UTC, Goose-миграции, graceful shutdown с переводом проб в draining, Chi, request ID, envelope ошибок, заголовки безопасности.
- `GET /healthz`, `GET /readyz`, `GET /api/v1/features`, `GET /api/v1/openapi.yaml`. Готовность требует доступную базу и строку `platform_meta`. Ответ не содержит учётных данных и install id.
- Миграция `migrations/00001_platform_meta.sql`. Down удаляет только эту таблицу.
- Runner собирается отдельно и в этой сборке ограничивается `--help` / `--version`. Протокол выполнения не имитируется.
- Vue 3: состояние системы, RU/EN, светлая и тёмная темы, каталог возможностей с сервера. Нереализованные разделы не показывают действий. Прямой URL такого раздела объясняет, что возможности нет.
- Compose, Dockerfile (цели `server` и `runner`), Makefile, `.github/workflows/ci.yml`.

## Проверки

Команды запускались 2026-12-02 на Windows.

| Команда | Результат |
|---|---|
| `go test ./...` | pass |
| `go vet ./...` | pass, замечаний нет |
| `go test -race ./...` | не запускался: локальный Go сообщает, что `-race` требует cgo |
| `go test -tags=integration -count=1 ./tests/integration` | pass, `TestMigrationReadinessRollback` 0.34s |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm run test` | pass, 2 файла, 6 тестов |
| `npm run build` | pass |
| Playwright `e2e/status.spec.ts` | pass, 1 тест |
| `aproximity-runner --help` | exit 0 |
| `GET /healthz` | 200, `live: true` |
| `GET /readyz` | 200, database up, schema phase `00` |
| `GET /api/v1/projects` | 404, envelope `not_found` |
| `POST /healthz` | 405, envelope `method_not_allowed` |
| `docker compose build server` | образ `aproximity-flow-server` собран |
| `docker build --target runner` | образ `aproximity-flow-runner` собран |
| `docker run --rm` обоих образов с `--help` | exit 0 |

Интеграционный тест на PostgreSQL 18.7: до миграции схема `down` и readiness 503; после `up` phase `00` и readiness 200; повторный `up` идемпотентен; `down` снова делает схему `down`; следующий `up` восстанавливает phase `00`.

Контраст пар токенов, которые использует экран, посчитан локально: все перечисленные пары не ниже 4.5:1. Симлинк-проверку статики Windows не выполнил: создание ссылки отклонено без привилегии. Раздача ограничена `os.Root`.

Скриншоты: `artifacts/screenshots/phase-00/status-light-1440.png`, `status-dark-1440.png`, `status-dark-1366.png`, `status-dark-ru-1366.png`.

## Миграции

`00001_platform_meta` создаёт singleton и записывает phase `00`. Откат: `aproximity-server migrate down --yes` или Down-секция Goose. Откат проверен тестом. Данных арендаторов в таблице нет.

PostgreSQL 18 хранит данные в `/var/lib/postgresql`, не в прежнем `/var/lib/postgresql/data`. Первый запуск Compose с прежним путём падал; путь в Compose исправлен, контейнер после этого стал healthy.

## Риски

- Входа ещё нет. Пробы и каталог публичны и не заменяют RBAC. Секретов в них нет.
- Каталог возможностей хранится в памяти процесса. Таблица и переключатели фазы 11 ещё не созданы.
- `go test -race` здесь недоступен.
- Пароль Compose и `sslmode=disable` только для локальной сети Docker. Production отклоняет такой URL.
- TLS завершает обратный прокси. HSTS сервер ставит только при `AFLOW_ENV=production`.
- `npm audit` при установке фронтенда сообщил о 5 moderate в инструментах сборки. В образ сервера попадает собранный `dist`, не `node_modules`. Аудит не исправлялся принудительным обновлением.

## 01 — реализовано

- Общая оболочка: sidebar, header, breadcrumbs, кнопки, таблицы, вкладки, статусы, modal, drawer, формы, toasts, skeleton, empty/error, feature gate. Токены фазы 00 не менялись.
- Production-сборка по-прежнему содержит только состояние системы внутри оболочки. Каталог экранов живёт в `web/preview.html` и собирается в `web/dist-preview`. В `web/dist` нет маркера `aflow-preview-fixture`.
- Эталон preview — деталь пайплайна: граф, задачи, журнал как текст, retry/cancel/manual с правами, pending и подтверждением отмены. Остальные экраны каталога открываются из preview и работают на фикстурах. Переключатели реестра возможностей выключены.
- Миграций нет.

## Проверки фазы 01

Команды запускались 2026-12-02 на Windows.

| Команда | Результат |
|---|---|
| `go test ./...` | pass |
| `go vet ./...` | pass |
| `go test -race ./...` | не запускался: `-race` требует cgo |
| `go test -tags=integration` | не запускался: схема не менялась |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm run test` | pass, 6 файлов, 11 тестов |
| `npm run build` | pass; в `dist` нет `aflow-preview-fixture` |
| `npm run build:preview` | pass; маркер есть в `dist-preview` |
| Playwright `e2e/preview.spec.ts` | pass, 3 теста: 1440/1920/1366 × light/dark, клавиатура, роль, отмена, каталог, форма входа |
| Playwright `e2e/status.spec.ts` | не запускался: сервер на `:8080` не поднимался |

Скриншоты: `artifacts/screenshots/phase-01/pipeline-light-1440.png`, `pipeline-dark-1440.png`, `pipeline-light-1920.png`, `pipeline-dark-1920.png`, `pipeline-light-1366.png`, `pipeline-dark-1366.png`. Горизонтального overflow страницы на этих размерах не было. Журнал и таблицы прокручиваются внутри своих областей.

## Миграции

Новых миграций нет. `00001_platform_meta` не менялась.

## Риски

- Preview меняет только память браузера. Это не выполнение пайплайнов и не RBAC.
- Граф в preview — фиксированная раскладка фикстуры. Vue Flow не подключался.
- Вход, приглашения и токен раннера в preview не создают учётных данных. Показанный токен — строка `preview-token-not-a-secret`.
- Реестр возможностей по-прежнему не хранится в базе. Переключатель на экране features выключен.
- `go test -race` здесь недоступен.

## 02 — реализовано

- Миграция `migrations/00002_identity.sql`: пользователи, сессии, bootstrap, организации, членство, проекты, права проекта, аудит. `platform_meta` и phase `00` не меняются.
- Argon2id, cookie-сессия, CSRF, одноразовый bootstrap, общий ответ на неверный вход, ограничение попыток в процессе, запрет отключения последнего администратора и последнего владельца.
- Платформенный администратор не видит чужие организации. Объект вне области доступа возвращает 404.
- `aproximity-server recover --username NAME --yes` печатает новый пароль один раз и пишет аудит.
- Экраны входа, первого запуска без Git, профиля, пользователей, организаций и настроек проекта. Разделы Git, переменных, секретов, раннеров, триггеров, вебхуков и хранения остаются недоступными. Пайплайны по-прежнему выключены.

## Проверки фазы 02

Команды запускались 2026-12-02 на Windows. Сервер для браузерной проверки слушал `:8080` с `AFLOW_AUTO_MIGRATE=true` и локальным `AFLOW_BOOTSTRAP_TOKEN`.

| Команда | Результат |
|---|---|
| `go test ./...` | pass |
| `go vet ./...` | pass, замечаний нет |
| `go test -race ./...` | не запускался: `-race` требует cgo |
| `go test -tags=integration -count=1 ./tests/integration` | pass, включая параллельный bootstrap, CSRF, общий отказ входа, истечение и отзыв сессии, IDOR, последнего администратора и восстановление пароля |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm run test` | pass, 7 файлов, 13 тестов |
| `npm run build` | pass; в `dist` нет `aflow-preview-fixture` |
| Playwright `e2e/identity.spec.ts` | pass: первый запуск, организация, проект, пользователь, обе темы, RU, узкий viewport, общий отказ входа, прямой URL `/pipelines` |

Скриншоты: `artifacts/screenshots/phase-02/setup-light-1440.png`, `organization-light-1440.png`, `users-light-1440.png`, `users-dark-1440.png`, `users-dark-ru-1366.png`, `login-light-1440.png`. Снимок первого запуска показывает уже закрытую форму: администратор был создан предыдущим проходом того же сценария.

## Миграции

`00002_identity` добавляет таблицы идентификации и не трогает `platform_meta`. Один `down` удаляет идентичность и оставляет готовность на phase `00`. Второй `down` удаляет `platform_meta`. Это проверено `TestMigrationReadinessRollback`.

На локальной базе Compose созданы администратор `ada`, пользователь `hopper`, организация Platform и проект flow. Это данные проверки, не учётные данные поставки.

## Риски

- Ограничение входа живёт в памяти одного процесса и не учитывает адрес за прокси.
- Аудит пишется в таблицу, экран аудита не реализован.
- Запросы идентификации написаны в хранилище, а не сгенерированы sqlc. Форма таблиц есть в `db/schema.sql`.
- `go test -race` здесь недоступен.
- Пароль Compose и `sslmode=disable` только для локальной базы.

## 03 — реализовано

- Компилятор версии 1: строгий YAML, `version: 1`, defaults, stages, jobs, needs, steps, manual, optional manual, allow_failure, timeout, runner tags, явные artifact paths.
- Неявные `needs` — все задачи предыдущей стадии. `needs: []` убирает эти рёбра. Циклы, дубли ключей, лишние aliases и зависимость обязательной задачи от optional manual отклоняются. `allow_failure` оставляет предупреждение.
- Снимок неизменяем. Digest покрывает байты исходника и канонический граф. Повторное сохранение того же digest возвращает прежнюю строку.
- `POST /api/v1/projects/{id}/pipeline/lint` и `POST /api/v1/projects/{id}/pipeline`. Чтение — в области проекта, запись — у владельца организации или project write/admin. Чужой проект — 404.
- Экран `/configuration`: проверка и сохранение, граф по стадиям, RU/EN, обе темы. Запуск пайплайна не добавлен.

## Проверки фазы 03

Команды запускались 2026-12-02 на Windows.

| Команда | Результат |
|---|---|
| `go test ./...` | pass |
| `go vet ./...` | pass, замечаний нет |
| `go test -race ./...` | не запускался: `-race` требует cgo |
| `go test -tags=integration -count=1 ./tests/integration` | pass: готовность при трёх миграциях, идентификация, снимок и IDOR |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm run test` | pass, 7 файлов, 13 тестов |
| `npm run build` | pass; в `dist` нет `aflow-preview-fixture` |
| Playwright `e2e/compiler.spec.ts` | pass: проверка, сохранение, светлая и тёмная темы, RU, 1366, прямой URL `/pipelines` остаётся недоступным |

Скриншоты: `artifacts/screenshots/phase-03/configuration-light-1440.png`, `configuration-dark-1440.png`, `configuration-dark-ru-1366.png`.

## Миграции

`00003_pipeline_snapshots` создаёт таблицу снимков. Один `down` удаляет её и оставляет идентичность и phase `00`. Дальше откат совпадает с фазой 02. Проверено `TestMigrationReadinessRollback`.

## Риски

- Снимок не ставится в очередь. Capability `pipelines` выключена.
- Rules и expressions не принимаются.
- Лимит aliases — 8 узлов. Это ограничение документа, не песочница выполнения.
- `go test -race` здесь недоступен.

## 04 — реализовано

- Состояния пайплайна и задач с зафиксированным приоритетом: выполнение, очередь, отмена, unknown, обязательный провал, блокирующий manual, успех. Optional manual и `allow_failure` не валят пайплайн.
- Очередь в транзакции: аренда, fencing epoch, подтверждение старта, продление, идемпотентное завершение. Просроченная аренда становится `lost`/`unknown` и сама в очередь не возвращается.
- Ручная задача не занимает слот, пока её не запустят. Отмена сразу закрывает неначатые задачи и только запрашивает остановку арендованной.
- Раннер этой фазы — потребитель очереди организации с одноразовым токеном. Контейнер он не запускает. Экран раннеров остаётся недоступным.
- События пишутся в `event_outbox` и никуда не публикуются.

## Проверки фазы 04

Команды запускались 2026-12-02 на Windows.

| Команда | Результат |
|---|---|
| `go test ./...` | pass |
| `go vet ./...` | pass, замечаний нет |
| `go test -race ./...` | не запускался: `-race` требует cgo |
| `go test -tags=integration -count=1 ./tests/integration -run TestEngine\|TestConcurrent\|TestMigration` | pass: параллельный acquire, просроченный finish, восстановление аренды, ручная задача без слота, гонка отмены, откат четырёх миграций |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm run test` | pass, 7 файлов, 13 тестов |
| `npm run build` | pass |
| Playwright `e2e/engine.spec.ts` | pass: запуск снимка, очередь, отмена, светлая и тёмная темы, RU, 1366 |

Скриншоты: `artifacts/screenshots/phase-04/pipeline-light-1440.png`, `pipeline-dark-1440.png`, `pipeline-dark-ru-1366.png`.

## Миграции

`00004_engine` создаёт очередь, попытки, аренды, раннеры-потребители и outbox. Один `down` удаляет эти таблицы и оставляет снимки. Phase схемы остаётся `00`. Проверено `TestMigrationReadinessRollback`.

## Риски

- Нет исполнителя контейнеров и доставки логов. Задача в очереди ждёт аренды.
- Потерянная аренда не запускается повторно сама. Нужен явный retry.
- `event_outbox` не читает отдельный процесс.
- `go test -race` здесь недоступен.

## 05 — реализовано

- Одноразовая регистрация на 15 минут. Повторное предъявление токена отклоняется. Учётные данные продлеваются пульсом и отзываются отдельно.
- Раннер сам подключается к серверу, долго ждёт аренду и согласует протокол версии 1. Метки, организация и флаг protected решают, какую задачу он получит.
- Пропущенный пульс переводит раннер в offline и помечает его аренды как unknown. Pause, resume и drain меняют приём новых задач.
- Docker запускает задачу без сети, без монтирования хоста и без привилегий. Точный SHA снимается отдельным контейнером только для http(s) репозитория. Отмена и выход удаляют контейнер и том.
- Команды `aproximity-runner enroll` и `aproximity-runner run`. Установка: `deploy/runner` (systemd, Compose, Dockerfile). Экран `/runners`.

## Проверки фазы 05

Команды запускались 2026-12-02 на Windows. Docker 29.10.1.

| Команда | Результат |
|---|---|
| `go test ./...` | pass |
| `go vet ./...` | pass, замечаний нет |
| `go test -race ./...` | не запускался: `-race` требует cgo |
| `go test -tags=integration -count=1 ./tests/integration -run TestRunner\|TestMigration` | pass, 8.3s: контейнер `echo`, отмена `sleep` с очисткой, чужие метки, protected, повтор токена, отзыв, откат пяти миграций |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm run test` | pass, 7 файлов, 13 тестов |
| `npm run build` | pass |
| Playwright `e2e/runner.spec.ts` | pass: токен, команды установки, отзыв, светлая и тёмная темы, RU, 1366 |

Скриншоты: `artifacts/screenshots/phase-05/runner-light-1440.png`, `runner-dark-1440.png`, `runner-dark-ru-1366.png`.

## Миграции

`00005_runner_agent` добавляет регистрацию, пульс, protected и поля исполнения. Один `down` снимает их и оставляет очередь. Phase схемы остаётся `00`.

## Риски

- Логи выполнения не сохраняются.
- Checkout SHA реализован для http(s), но приёмочный контейнерный прогон шёл без репозитория.
- Образ `golang` для сборки раннера не используется: Dockerfile копирует уже собранный бинарник.
- `go test -race` здесь недоступен.

## 06 — реализовано

- Куски журнала с номером и смещением. Повтор тех же байтов подтверждается, другие байты того же номера отклоняются. Пропуск номера возвращается как разрыв.
- Катушка одной попытки ограничена 8 МиБ. Чтение требует область проекта; чужой пользователь получает 404.
- SSE продолжает журнал с последнего номера, поэтому повторное подключение не дописывает уже показанный кусок.
- Просмотр рисует текст. ANSI оставляет только цвет и жирность. Поиск, сворачивание, следование и скачивание работают с этим текстом. Граф обновляется, пока запуск не завершён.

## Проверки фазы 06

Команды запускались 2026-12-02 на Windows.

| Команда | Результат |
|---|---|
| `go test ./...` | pass |
| `go vet ./...` | pass, замечаний нет |
| `go test -race ./...` | не запускался: `-race` требует cgo |
| `go test -tags=integration -count=1 ./tests/integration -run TestLogs\|TestMigration` | pass, 2.0s: дедупликация, разрыв, повтор без дубля, 100 кусков по 32 КиБ, чужой доступ 404, откат шести миграций |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm run test` | pass, 8 файлов, 15 тестов, включая XSS как текст |
| `npm run build` | pass |
| Playwright `e2e/logs.spec.ts` | pass: текст `<script>` остаётся текстом, разрыв виден, светлая и тёмная темы, RU, 1366 |

Скриншоты: `artifacts/screenshots/phase-06/logs-light-1440.png`, `logs-dark-1440.png`, `logs-dark-ru-1366.png`.

## Миграции

`00006_log_chunks` хранит куски. Один `down` удаляет их и оставляет попытки. Phase схемы остаётся `00`.

## Риски

- Катушка лежит в PostgreSQL, отдельного хранилища нет.
- Поток SSE держится около 25 секунд, затем клиент видит остановку и может обновить страницу.
- `go test -race` здесь недоступен.

## 07 — реализовано

- Подключение Gitea или Forgejo хранит токен и секрет вебхука в AES-GCM. Ключ задаётся `AFLOW_CREDENTIAL_KEY` и не попадает в базу. Секрет показывается один раз.
- Два подключения могут импортировать репозитории с одинаковым именем. Проект связан с одним репозиторием.
- Адрес проверяется при соединении. Метаданные и link-local отклоняются. HTTP и частные адреса разрешены только из `AFLOW_GIT_ALLOWLIST`.
- Вебхук сверяет HMAC сырого тела. Повтор той же доставки не создаёт второй запуск. Запуск хранит точный SHA. Отключение удаляет токен.
- Состояние запуска отправляется как статус коммита `aproximity/pipeline`. GitHub не подключён.

## Проверки фазы 07

Команды запускались 2026-12-02 на Windows.

| Команда | Результат |
|---|---|
| `go test ./...` | pass |
| `go vet ./...` | pass, замечаний нет |
| `go test -race ./...` | не запускался: `-race` требует cgo |
| `go test -tags=integration -count=1 ./tests/integration -run TestGit\|TestMigration` | pass, 1.2s: изоляция имён, один запуск на доставку, чужая подпись 401, отозванный токен, откат семи миграций |
| `go test -tags=integration -count=1 ./tests/integration -run TestGitTalksToLocalGiteaAndForgejo` | pass, 16.2s: локальные контейнеры Gitea 1.22 и Forgejo 7, токен, репозиторий, статус коммита |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm run test` | pass, 8 файлов, 15 тестов |
| `npm run build` | pass |
| Playwright `e2e/git.spec.ts` | pass: пустой список, тёмная тема, RU, поле токена скрыто |

Скриншоты: `artifacts/screenshots/phase-07/git-light-1440.png`, `git-dark-1440.png`, `git-dark-ru-1366.png`.

## Миграции

`00007_git` хранит подключения, учётные данные, репозитории и доставки. Один `down` удаляет их и оставляет запуски. Phase схемы остаётся `00`.

## Риски

- Неудачная отправка статуса коммита не останавливает пайплайн и не повторяется.
- OpenAPI не дополнен путями Git.
- `go test -race` здесь недоступен.

## Интерфейс

Оболочка и страница запуска переведены на эталонные изображения из `references/`. Старые wireframes не используются как визуальный эталон. API и действия не менялись.

- Постоянная оболочка: группы Workspace, CI/CD, Infrastructure, Administration. Недоступные разделы отключены с подсказкой «В разработке» и не открывают пустые страницы. Поиска и уведомлений нет: для них нет API.
- Страница запуска: стадии в порядке зависимостей из `needs`, связи только по этим зависимостям, вкладки Overview / Jobs / Logs, Artifacts отключена. Отмена, ручной запуск и повтор используют те же вызовы. Имя проекта берётся из списка проектов. SHA, ветка и автор не показываются: их нет в ответе запуска.
- Списки запусков и раннеров используют общие поверхности и статусы. Текст про отсутствие логов и контейнеров убран: эти возможности уже есть.

Проверки после переноса, 2026-12-02, Windows:

| Команда | Результат |
|---|---|
| `npm run typecheck` | pass, внутри `npm run build` |
| `npm run lint` | pass |
| `npm run test` | pass, 8 файлов, 15 тестов |
| `npm run build` | pass |
| Playwright `e2e/redesign.spec.ts` | pass, 1.5s: реальный запуск, светлая и тёмная темы, RU |

Скриншоты 1440×900: `artifacts/screenshots/redesign/pipeline-light-1440.png`, `pipeline-dark-1440.png`, `pipeline-dark-ru-1440.png`, `pipelines-light-1440.png`, `pipelines-dark-1440.png`, `runners-light-1440.png`, `runners-dark-1440.png`, `overview-light-1440.png`, `overview-dark-1440.png`, `projects-dark-1440.png`, `configuration-dark-1440.png`, `integrations-dark-1440.png`.

Ограничение: длительность отдельной задачи не показывается, потому что API попытки не отдаёт её время. Ручной запуск на карточке остаётся недоступен, пока задача не перешла в `manual`.

## 08 — реализовано

- Переменные проекта: обычное значение хранится текстом и попадает в каждую задачу. Защищённое значение шифруется тем же ключом, что и Git-токен, API его не возвращает.
- Защищённый секрет получает только защищённый запуск на защищённом раннере. Вебхук push не помечает запуск защищённым.
- Журнал заменяет секрет на `***` до записи и перед показом.
- Создание и удаление требуют право записи в проект и пишут аудит без значения. Читатель получает 403, чужой проект — 404.
- Настройки проекта: вкладки Variables и Secrets. В списке запусков есть переключатель защищённого запуска.

Проверки, 2026-12-02, Windows:

| Команда | Результат |
|---|---|
| `go test ./...` | pass |
| `go vet ./...` | pass |
| `go test -race ./...` | не запускался: `-race` требует cgo |
| `go test -tags=integration -count=1 ./tests/integration -run TestProtectedVariables\|TestMigration` | pass, 1.4s: секрет не попадает в обычный запуск и в ответ API, читатель получает 403, журнал скрывает значение, откат восьми миграций |
| `npm run lint` | pass |
| `npm run test` | pass, 8 файлов, 15 тестов |
| `npm run build` | pass |
| Playwright `e2e/redesign.spec.ts` | pass, 1.8s: вкладки переменных и секретов |

Скриншоты 1440×900: `artifacts/screenshots/phase-08/variables-light-1440.png`, `secrets-dark-1440.png`.

## Миграции

`00008_variables` хранит переменные проекта. Один `down` удаляет только эту таблицу. Phase схемы остаётся `00`.

## Риски

- Секрет, который уже попал в журнал до включения подстановки, остаётся в старых байтах, если его больше нет среди текущих секретов.
- Неудачная расшифровка скрывает grant: задача остаётся в аренде до истечения срока.
- `go test -race` здесь недоступен.

## 09 — реализовано

- Артефакты и кэш лежат в `AFLOW_ARTIFACT_DIR` (по умолчанию `data/artifacts`) внутри `os.Root`. Имя файла — id строки. Путь пользователя должен совпасть с объявленным в снимке.
- Файл до 8 МиБ, проект до 64 МиБ, хранение 14 дней. `..`, абсолютный путь и обратный слэш отклоняются. Zip с выходом за каталог, больше 64 записей или несжатым размером свыше 32 МиБ не принимается и не распаковывается.
- Повтор того же sha256 идемпотентен, другой sha256 — конфликт. Скачивание требует видимый проект, удаление — запись и аудит без байтов. Чужой пользователь и другой проект получают 404. Кэш с тем же именем в другом проекте — другой объект.
- Загрузка: `POST /runner/v1/artifacts` с bearer раннера и fencing epoch. Потерянная попытка отклоняется.
- `include` принимает digest снимка этого проекта. Ветка и чужой digest отклоняются. `matrix` раскрывается по отсортированным осям, не больше 16 комбинаций, digest стабилен.
- Экран `/artifacts`: проект, пустое состояние, светлая и тёмная темы, RU/EN. Вкладка Artifacts на запуске ведёт на этот экран. Возможность `artifacts` включена. Schedules, deployments, queue, audit и analytics остаются выключенными.

Проверки, 2026-12-02, Windows:

| Команда | Результат |
|---|---|
| `go test ./...` | pass |
| `go vet ./...` | pass, замечаний нет |
| `go test -race ./...` | не запускался: `-race` требует cgo |
| `go test -tags=integration -count=1 ./tests/integration` | pass, 25.4s: roundtrip и checksum, чужой пользователь 404, `../secret` и zip с `../` отклонены, просроченный файл скрыт sweep, кэш другого проекта 404, include по digest, ветка и чужой digest отклонены, откат девяти миграций оставляет phase `00` |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm run test` | pass, 8 файлов, 15 тестов |
| `npm run build` | pass |
| Playwright `e2e/artifacts.spec.ts` | pass, 7.5s: пустой список, светлая, тёмная и RU |

Скриншоты 1440×900: `artifacts/screenshots/phase-09/artifacts-light-1440.png`, `artifacts-dark-1440.png`, `artifacts-dark-ru-1440.png`.

## Миграции

`00009_artifacts` создаёт `artifacts` и `caches`. Один `down` удаляет обе таблицы и не трогает `platform_meta`. Phase схемы остаётся `00`. На общую локальную базу миграция уже применена запуском сервера. Откат этой базы не выполнялся.

## Риски

- S3 нет. Копирование объявленных файлов из контейнера задачи нет: байты приходят протоколом раннера.
- `go test -race` здесь недоступен.
- OpenAPI по-прежнему не описывает артефакты, журналы, раннер, Git и переменные.

## Дальше

Фаза 10: deployments. GitHub App в неё не входит.

| Фаза | Статус | Проверки |
|---|---|---|
| 00 | done | см. таблицу фазы 00 |
| 01 | done | см. таблицу фазы 01 |
| 02 | done | см. таблицу фазы 02 |
| 03 | done | см. таблицу фазы 03 |
| 04 | done | см. таблицу фазы 04 |
| 05 | done | см. таблицу фазы 05 |
| 06 | done | см. таблицу фазы 06 |
| 07 | done | см. таблицу фазы 07 |
| 08 | done | см. таблицу фазы 08 |
| 09 | done | см. таблицу фазы 09 |
| 10 | planned | не запускались |
| 11 | planned | не запускались |
