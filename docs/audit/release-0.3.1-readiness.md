# Готовность Aproximity Flow 0.3.1

**NOT READY.** Локальные проверки подтверждают исправления Path Filters, очереди, S3 и релизной упаковки. Для полной приёмки нужны подтверждение сборки и smoke production OCI, закрытие оставшихся P1 и целевой стенд. Результаты отдельных тестов приведены ниже.

- База — `6ee3698421eb4c99ac13779b7672496e4516ef5b` из `origin/main`. Коммиты `576f360` и `ea10852` входят в историю. На старте GitHub API не показал открытых PR.
- Рабочая ветка — `release/0.3.1`. Код Path Filters и диагностики — `aacf7f9`. Упаковка DEB — `c1b3fca`. Коммиты ветки перечисляет `git log --oneline origin/main..release/0.3.1`.
- Требуемая схема PostgreSQL — 23. Типизированная выдача credentials требует протокол раннера 2. Совместимость встроенных модулей — Module ABI 1, сервисных контейнеров — service ABI 1. Новых миграций и изменений ABI в ветке нет. Stable tag и каналы не обновлялись.

## Первоначальные фазы и последующие решения

| Фаза | Фактическое состояние | Реализация и проверка | Решение для 0.3.1 |
|---|---|---|---|
| 00 — bootstrap | Implemented | [Server](../../cmd/server/main.go), [Compose](../../deploy/server/compose.yaml), [readiness и миграции](../../tests/integration/ready_test.go) | Включить, отдельно прогнать production Compose и чистую VM |
| 01 — UI | Implemented | [UI contract](../design/ui-contract.md), [Playwright](../../web/e2e/preview.spec.ts), [адаптивность, RU/EN](../../web/e2e/redesign.spec.ts) | Включить, добавлены причины Path Filters и resolved inputs |
| 02 — identity/RBAC | Implemented | [Identity](../../internal/identity/), [сессии и scope](../../tests/integration/identity_test.go) | Включить |
| 03 — компилятор | Implemented | [Компилятор](../../internal/compiler/), [schema и реальные примеры](../../schemas/pipeline_test.go), [v1/v2/v3](../pipeline/capability-matrix.md) | Включить, расширены проверки схем путей |
| 04 — engine | Implemented | [Очередь](../../internal/engine/), [аренда, fencing и идемпотентность](../../tests/integration/engine_test.go) | Включить. Повтор `unknown` требует подтверждения |
| 05 — runner | Implemented | [Раннер](../../cmd/runner/), [жизненный цикл](../../tests/integration/runner_cli_recovery_test.go), [ABI и credentials](../../tests/integration/scoped_secrets_test.go) | Включить. Протокол 2 обслуживает один активный Docker job на процесс |
| 06 — журналы | Implemented | [Хранилище](../../internal/logs/), [изоляция и replay](../../tests/integration/logs_test.go), [браузер](../../web/e2e/logs.spec.ts) | Включить. Проверка длительных и тяжёлых нагрузок остаётся |
| 07 — Git | Partial | [Адаптеры](../../internal/git/), [доставка и дедупликация](../../tests/integration/git_test.go), [Gitea/Forgejo](../../tests/integration/git_provider_test.go) | Включить PAT/webhook и checkout SHA, провести внешнюю приёмку. GitHub App, OAuth2 и SSH checkout отложены |
| 08 — MVP | Partial | [Связанные API/UI сценарии](../../web/e2e/engine.spec.ts), [Docker recovery](../../tests/integration/server_runner_restart_test.go) | Нужен свежий прогон полного маршрута на чистом production Compose |
| 09 — artifacts | Partial | [Сервер](../../internal/artifacts/), [поток и provenance](../../tests/integration/artifact_stream_test.go), [S3](../../tests/integration/deploy_storage_test.go) | Local/S3 включить. Прямые `artifact.upload/download` для стандартного раннера остаются вне рабочего runtime |
| 10 — deployments | Partial | [ADR 0021](../adr/0021-deployments-and-execution.md), [политики и блокировки](../../tests/integration/deploy_queue_test.go), [Path Filters](../../tests/integration/path_filters_test.go) | Включить approvals, locks, историю и ручной повтор снимка. Нужен прогон отказов и применение уже проверенного межзадачного плана |
| 11 — hardening | Partial | [Security](../security.md), [soak](../../tests/integration/runner_soak_test.go), [подпись](../../internal/distribution/manifest_test.go), [fault injection](../testing/fault-injection.md) | Включить подтверждённые механизмы. Нужны эксплуатационные прогоны, проверка полного обновления и внешний release gate |

Предыдущие ограничения и результаты привязаны к своей версии в [истории](../../STATUS.md), [предыдущем аудите](pipeline-dx-hardening.md) и [ADR](../adr/). Документы архитектурных решений сохраняют исторические данные. Текущий контракт фильтрации описан отдельно. [Path Filters](../pipeline/path-filters.md)

## Дефекты и решение

| Приоритет | До изменений | После изменений и остаток |
|---|---|---|
| P0, привязка CI/CD | Дополнительные Git-документы не проходили тот же транзакционный контроль привязки репозитория, что основной. Чтение строки определения после сохранения могло вернуть снимок другого commit при конкурентных событиях. | Все запускаемые документы используют проверку активной привязки, снимок берётся из результата сохранения YAML конкретного SHA. При отсутствии Git-файлов доступен активный управляемый `.flow.yaml`, старый Git-снимок в fallback не выбирается. |
| P1, источник diff | Усечённый Forgejo/Gitea compare без поля `files` мог стать «известным» пустым diff. GitHub compare мог сравнить относительно merge base. | Сравниваются деревья `before` и `after`. Forgejo/Gitea проверяются по общему числу путей, а усечённый GitHub diff считается неизвестным. Проверка настоящих signed push целевых GitHub/Forgejo нужна на стенде. |
| P1, зависимость и повтор | Пропуск по пути мог оставить потребителя в pending. Старый повтор пайплайна терял diff. Ручной запуск с `changes` пытался использовать push diff. | Проверка зависимостей выполняется при постановке. `needs.optional` сохраняется в новом снимке и снимает ребро для пропуска по путям. Retry и rerun используют diff исходного запуска. Manual обходит path filter, сохраняя разрешения и approvals. |
| P1, DEB | `0.3.1-rc.1` сортировался после stable `0.3.1` по правилам Debian. | Внутри пакета и в APT индексе — `0.3.1~rc.1`. В имени файла, в OCI и манифесте — `0.3.1-rc.1`. |
| P2, диагностика | Webhook мог сохранять `manual_only` при несовпавшем path filter. Пользователь не видел resolved inputs текущего запуска. | В доставке фиксируются причины фильтрации. Run API и UI показывают предупреждение о diff, причину пропуска и публичные параметры конкретного снимка. Обновлены схемы редактора. |

Многодокументные запуски по-прежнему создаются последовательно. Журнал доставки связывает первый run. Приёмка частичного отказа между документами нужна отдельно. UI ещё не показывает причины пропуска от фильтров конкретного дочернего узла, если сам узел пропущен через обязательную зависимость.

## Остаток по сценариям

- **Security.** Существующие варианты обычного и защищённого ref, protected runner, policy выдачи, typed credentials, file secret и byte preservation покрыты тестами. Sidecars, журналы и Docker socket имеют отдельные тесты. Остались полный прогон матрицы источников manual/webhook/schedule/retry/rollback, ротация во время активной попытки на целевом стенде и длительный отказ. Хост раннера и администратор Docker входят в доверенную границу. [Модель](../security.md) · [Secrets](../variables.md) · [Ограничения](../../KNOWN_LIMITATIONS.md)
- **Native modules.** Локальный Ansible прогоняет SSH с файловым ключом, known_hosts и повтором. Artifactory для приватной коллекции — external acceptance. Сохранённый OpenTofu plan проверяется по checksum внутри задачи. Approval окружения предшествует всей задаче; проверка и отдельное одобрение конкретного saved plan между задачами остаются P1. До закрытия используйте документированный workflow в отдельном стенде с одобрением до запуска. [Руководство](../pipeline/v3/specification.md#saved-opentofu-plans) · [Фикстура](../../acceptance/infrastructure/README.md)
- **Artifacts и outputs.** В интеграциях проверены round-trip, project scope, provenance, v3 outputs и восстановление передачи. Произвольные преобразования секретов не детектируются. Перенос бинарного OpenTofu plan через общие артефакты не используется.
- **Deployments и concurrency.** PostgreSQL тестирует ожидание одобрения без захвата раннера и сериализацию окружения. Истечение lease оставляет исход `unknown`. Полная приёмка external health, rollback на стенде и длительных отказов открыта.
- **CloudyConnect.** Проверен исходный pipeline из commit `64d78e2499cfa16c057f7343a8780b9fb749642d`. Нужны разделение сборки и публикации, перенос общего workspace в явные артефакты и outputs, замена передачи секретов подписания Android. Сборку Linux, Windows и Android в Flow не запускали. [План переноса](../pipeline/cloudyconnect-migration.md) · [Схема pipeline](../../examples/cloudyconnect/release.yml)
- **P3.** Внешние провайдеры секретов, Job Groups, динамическая матрица, autoscaling и расширенные операции развёртывания отнесены в [roadmap](../../ROADMAP.md).

## Проверки

| Проверка | Результат |
|---|---|
| `make check` | PASS. Go unit tests, go vet, TypeScript, ESLint, 22 Vitest, production build. Vite предупреждает об основном чанке свыше 500 КБ. |
| Схемы и CLI | PASS. Все YAML в `examples/` и `acceptance/**/pipeline*.yaml` компилируются и проходят JSON Schema. Невалидная форма списка и пустые path-фильтры отклоняются. |
| Compose config | PASS. Development и production конфигурации, external DB и overlays. |
| PostgreSQL / Git | PASS. Миграции и readiness, PATH filters c optional needs, сохранение inputs, commit-bound запуск и дедупликация, точный SHA Git tree на локальном Gitea 1.22. Подписанный webhook с усечённым списком коммитов проверен через HTTP-фикстуру. |
| Docker / раннер | PASS для сценариев v3, файловых секретов и отмены staging, Ansible через SSH, изоляции сети сервисов, recovery раннера и сервера. Полный интеграционный пакет не зелёный, см. отдельные строки. |
| Soak | PASS, 3 процесса и 20 запусков за 63 с. 60 попыток, 0 дубликатов, p95 от создания до выдачи 55,05 с в пакетном прогоне, p95 до журнала 1,05 с. Пик пула 4 соединения, spool 16 435 байт в выборке, RSS около 16–17 МиБ на раннер после прогона. Это короткий прогон. |
| S3 TLS | PASS отдельно. SeaweedFS 4.57 с локальным TLS и доверенным CA, multipart, проверка байтов и повтор переноса с диска. |
| Браузер | PASS, 16 Playwright на Chromium с реальной БД и production UI. Включены resolved inputs, RU/EN, обе темы и узкие экраны. Снимки в `web/test-results/`. |
| Release без OCI | PASS. Сборка Go, DEB amd64/arm64, порядок версий, SPDX, локальная подпись Ed25519 тестовым ключом, SHA256 и проверка манифеста. В контейнере Debian 13 проверены установка и обновление amd64 с сохранением identity и прав 0600. Systemd и arm64 runtime требуют отдельной VM. |
| GitHub/Forgejo | Публичный GitHub API принял точный commit SHA при запросе дерева. Пагинация Forgejo проверена на HTTP-фикстуре. Загрузка образа Forgejo из Codeberg заблокировала локальный прогон. Приватные PAT/webhook и живой стенд нужны отдельно. |
| Production OCI, release smoke, JFrog | BLOCKED. Две попытки production Docker build завершились `no space left on device` в VFS Docker при распаковке базовых слоёв. Compose config прошёл, startup smoke для собранных production образов и signed OCI bundles не выполнен. Публикация Docker, Debian и Generic требует staging JFrog. |
| v2 checkout, OpenTofu, trusted Docker registry | OpenTofu с локальным state PASS после повторного запуска с локальным образом и проверенным бинарником 1.8.8. v2 checkout FAIL: стандартный Docker bridge не дошёл до fixture, повтор с адресом Cloud-хоста не дошёл до маркера запуска в отведённое время. Trusted Docker registry не завершился в общем тестовом пакете, таймаут на запуске registry. Приватный registry и OpenTofu Proxmox требуют стенда. |
| PostgreSQL backup/restore | Локальная проверка dump/restore проверяет схему 23 и контрольные данные. Полная совместная проверка восстановления blobs, ключа и сервера на чистой VM остаётся открытой. |

## План приёмки и решение

1. Прогнать [сценарии A–I](../../acceptance/README.md), зафиксировать логи, SHA, версию сервера и протокол раннера. Для JFrog, Proxmox, S3 state и GitHub/Forgejo применять отдельные тестовые namespace, bucket, VM ID и project.
2. Выполнить [upgrade guide](../upgrades/server.md) с резервной копией базы, blobs и ключа. Проверить восстановление копии и совместимость раннеров перед выходом из maintenance.
3. Выполнить [release process](../ci/release-process.md) на утверждённом SHA. После проверки Docker, DEB, Generic, подписи и OCI digest подтвердить staging publication. Затем выполнить большой прогон, включая длительный pipeline CloudyConnect и recovery.
4. Рекомендация о merge — ветка пригодна для ревью исправлений, утверждение release-ветки зависит от оставшихся P1 и результата проверок. Рекомендация по выпуску 0.3.1 — **NOT READY** до закрытия открытых gates. Stable выпускает владелец после приёмки.
