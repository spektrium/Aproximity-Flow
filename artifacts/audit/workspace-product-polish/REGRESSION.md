# Регрессия

Команды запускались в этой среде. Непройденное указано отдельно и не считается зелёным.

| Проверка | Результат |
| --- | --- |
| `go test ./...` | PASS |
| `go vet ./...` | PASS |
| `go test -race -count=1 ./internal/identity/ ./internal/deploy/ ./internal/engine/` | PASS, около 1.0–1.2 с на пакет |
| Иерархия: `TestHierarchyUpgrade`, `TestScopedAccessChanges`, `TestStartRechecksRevokedInitiator`, `TestDisableLastOrganizationOwner`, `TestQueuedAccessRevocation`, `TestConcurrentOwnerDemotions`, `TestConcurrentAdminDisable` | PASS, PostgreSQL 16.16, 1.869 с |
| `TestClientCannotGrantProtectedStatus`, `TestArtifactsStayInProjectAndIncludesStayPinned`, `TestCompilerSnapshotIsScoped`, `TestProtectedPlayAndRetryRequireTheSamePermission`, `TestEngineQueueAndLeases`, `TestIdentityBootstrapSessionAndScope`, `TestLogsAreChunkedScopedAndReplayable`, `TestMigrationReadinessRollback`, `TestProtectedVariablesStayOffUnprotectedJobs` | PASS, 3.782 с |
| `npm run typecheck` | PASS |
| `npm run lint` | PASS для изменённых Vue и маршрутов. В AuditView после правки отступов предупреждений нет |
| `npm test` (Vitest) | PASS, 13 файлов, 53 теста |
| `npm run build` | PASS. Основной chunk 471.92 kB, gzip 152.68 kB |
| Playwright `workspace-polish.spec.ts` | PASS, 19.2 с, Chromium `/usr/bin/google-chrome`, сервер на `127.0.0.1:8080`, схема Goose 31 |
| `go test ./schemas` | PASS в составе `go test ./...` |
| Полный `go test -tags=integration ./tests/integration` | Не запускался. Нет Docker, а часть тестов требует контейнеры |
| `go test -race ./...` | Не запускался целиком. Гонка прогнана для трёх изменённых пакетов |
| Остальные проекты Playwright | Не перезапускались |
| `scripts/docs/check.sh` | Не запускался: в среде нет модуля `mkdocs` |
| Сборка образов, Trivy, Compose | Не запускались: Docker недоступен |
| Светлая тема, 6 ширин на каждой странице, онлайн-раннер, артефакты в UI, state UI, YAML v2/v3 раннером | Не проверялись в браузере |

Новая установка: сервер с `AFLOW_AUTO_MIGRATE=true` на пустой базе `flow_ui` применил миграции до 31 и открыл `/setup`. Обновление с предыдущей версии и восстановление дампа в этом прогоне не повторялись. `TestMigrationReadinessRollback` прошёл на отдельной тестовой базе.

Повторный запуск приложения и сохранность секретов на `flow_ui` отдельно не измерялись. Иерархия в URL сервера не включалась.
