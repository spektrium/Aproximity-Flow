# Результаты проверок

Среда: Linux, Go 1.27.5, Node 22.24.0, PostgreSQL 16.16 на `127.0.0.1`. Docker в среде нет. Секреты и адреса внешней инфраструктуры не использовались.

## Выполнено

| Проверка | Результат |
|---|---|
| `go test ./...` | pass, пакеты без build tag `integration` |
| `go vet ./...` | pass |
| `go test -race` для `internal/engine`, `internal/compiler`, `internal/sysenv`, `internal/deploy`, `internal/executor`, `internal/variables`, `internal/git`, `cmd/runner` | pass |
| `go build -trimpath -o /tmp/aproximity-server ./cmd/server` | pass |
| `go build -trimpath -o /tmp/aproximity-runner ./cmd/runner` | pass |
| `go test -tags integration -run 'TestQueueReasonsFollowRunnerStateWithoutNamingRunners\|TestWaitingStatesNameTheGate\|TestRunnerQueueReasonsAndMetrics'` | pass |
| Интеграционный пакет PostgreSQL с исключением тестов, которым нужен Docker, S3, Ansible image, OpenTofu CLI или soak | pass, кроме `TestProjectStorageBetweenPipelineRuns` |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm test` | 32 passed |
| `npm run build` | pass |

`TestQueueReasonsFollowRunnerStateWithoutNamingRunners` проходит цепочку: несовпадение меток, все подходящие offline, пустая причина при свободном слоте, подмена `AFLOW_*` в steps, занятый единственный слот, отзыв всех раннеров. `TestWaitingStatesNameTheGate` проверяет manual, dependencies, concurrency lock, environment lock и `lock_unknown`.

## Остановлено окружением

`TestProjectStorageBetweenPipelineRuns` ждал 45 с и завершился с `condition did not become true`. Журнал раннера: Docker недоступен, назначение не запрашивалось. Это не отдельный дефект очереди.

Не запускались, потому что нет Docker или внешнего стенда:

- полный integration suite с контейнерами, включая workspace USER, file secret, Ansible, OpenTofu, matrix runner и restart;
- soak (`AFLOW_SOAK_RUNNERS` не задан; короткий прогон soak-ом не назывался);
- production OCI;
- Playwright и проверка экранов в браузере;
- strict documentation build: MkDocs в среде не вызывался;
- S3 TLS (`AFLOW_TEST_S3_ENDPOINT` пуст).

Реализация причин очереди: `d0ba4c58f1ba89a17c8b08913e395f6544463263`. GitHub Actions ветки `fix/runtime-integrity-0.3.2` стартуют после push.
