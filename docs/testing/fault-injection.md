# Проверки сбоев раннера

Подготовьте PostgreSQL с правом создавать тестовые базы, доступ к выделенному Docker daemon и Go из `go.mod`. Интеграционные тесты создают отдельные базы. Они запускают реальные процессы сервера и раннера и контейнеры с образами, использованными в тестах.

```sh
export AFLOW_TEST_DATABASE_URL='postgres://flow:flow@127.0.0.1:5432/flow?sslmode=disable'
go test -tags=integration -count=1 -v ./tests/integration
go test -race -tags=integration -count=1 -run 'TestConcurrentAcquire|TestAssignmentReplay|TestRunnerEnrollmentReplay' ./tests/integration
```

| Инъекция | Автоматическая проверка |
|---|---|
| Потеря HTTP-ответов после записи enrollment, Start, log append и Finish | `TestRunnerProcessRecoversDockerWithoutRepeatingCommand` обрывает соединение после успешного ответа обработчика и проверяет replay |
| Рестарт процесса раннера во время Docker job | Тот же тест убивает процесс раннера, затем новый процесс подхватывает контейнер. Проверяются один Docker `start`, одна попытка и единичные маркеры вывода |
| Недоступность процесса сервера во время выполнения | `TestServerProcessRestartPreservesRunningDockerAttempt` останавливает бинарник на три секунды и запускает снова с той же базой. Проверяются прежний ID контейнера и попытки и вывод по обе стороны разрыва |
| Тайм-аут heartbeat, истечение lease, Cancel и повтор | `TestHeartbeatExpiryDoesNotReleaseLeaseAndCancelStaysUncertain`, `TestCancelBeforeStartClosesAssignment`, `TestUnknownRequiresExplicitRetryConfirmation` |
| Конкурентный claim, ключ выдачи и старый процесс | `TestConcurrentAcquireTakesDistinctJobs`, `TestAssignmentReplaySurvivesServerReplacement`, `TestRunnerEnrollmentReplayAndSessionFencing` |
| Протокол 1, enrolment scope, отмена и protected routing | `TestRunnerEnrollsAndRunsAContainer`, `TestProtectedVariablesStayOffUnprotectedJobs` |
| Custom CA, ротация TLS, HTTPS, redirects и доверенные прокси | `go test ./cmd/runner ./internal/server` |
| Дублирование логов и gaps | `TestLogsAreChunkedScopedAndReplayable` и браузерный `logs.spec.ts` |
| Дубликат подписанного webhook и база | `TestGitConnectionsIsolateNamesAndStartOnce`, `TestMigrationReadinessRollback` |

## Профили нагрузки

`TestRunnerSoak` запускает отдельные реальные процессы с `AFLOW_SOAK_RUNNERS=1`, `3` или `10`. Установите `AFLOW_SOAK_RUNS` от 2 до 10000 и задайте timeout на выделенном стенде. Пайплайны выполняют подготовку, параллельные jobs с паузой и логами и оставляют ручной барьер без запуска. Проверяются количество попыток, отсутствие повторных маркеров и появление логов каждой задачи.

```sh
AFLOW_SOAK_RUNNERS=1 AFLOW_SOAK_RUNS=200 go test -tags=integration -run '^TestRunnerSoak$' -count=1 -timeout 2h -v ./tests/integration
AFLOW_SOAK_RUNNERS=3 AFLOW_SOAK_RUNS=200 go test -tags=integration -run '^TestRunnerSoak$' -count=1 -timeout 2h -v ./tests/integration
AFLOW_SOAK_RUNNERS=10 AFLOW_SOAK_RUNS=200 go test -tags=integration -run '^TestRunnerSoak$' -count=1 -timeout 2h -v ./tests/integration
```

Отчёт выдаёт задержку от создания до выдачи job, задержку маркера лога с дискретностью в секунду, выборочный пик spool, пул PostgreSQL, goroutines тестового сервера, число дубликатов и срез RSS и CPU процессов. Перезапуски, отмена и повторы проверяются отдельными fault-тестами. Для операторских сценариев с отключением PostgreSQL, Docker daemon, переполнением диска или перезагрузкой хоста используйте выделенный стенд и проверьте `KNOWN_LIMITATIONS.md`.

На выделенном стенде для расширенной приёмки запустите job с внешним счётчиком срабатываний. Для каждого эксперимента сохраните ID pipeline, attempt и Docker container, последовательности логов и снимок счётчика. Остановите PostgreSQL или Docker на известный интервал, перезагрузите хост или ограничьте отдельный том spool. После восстановления сравните идентификаторы и число фактических срабатываний. При неопределённом исходе Flow должен показать `unknown` и дождаться решения оператора.
