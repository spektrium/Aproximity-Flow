# Конфигурация раннера

Флаги имеют приоритет над переменными окружения, затем читаются значения из `runner.json`. `--config` можно задать через `AFLOW_RUNNER_CONFIG`. Опции `--data-dir`, `--ca-file`, `--allow-insecure-http` соответствуют `AFLOW_RUNNER_DATA_DIR`, `AFLOW_RUNNER_CA_FILE`, `AFLOW_RUNNER_ALLOW_HTTP`. Каталог данных по умолчанию находится рядом с файлом конфигурации с суффиксом `.data`. `AFLOW_RUNNER_SERVER` и `AFLOW_RUNNER_ENROLLMENT_TOKEN` применяются при регистрации. Предпочтительный ввод токена — `--token-stdin`.

Сервер настраивает интервалы через `AFLOW_RUNNER_HEARTBEAT_INTERVAL`, `AFLOW_RUNNER_HEARTBEAT_TTL` и `AFLOW_RUNNER_LEASE_TTL`. Значения по умолчанию 10s, 45s и 120s. TTL heartbeat покрывает минимум три интервала, lease TTL больше TTL heartbeat. HTTP требуется отдельно разрешить в настройках обеих сторон. Один экземпляр протокола 2 принимает одну задачу одновременно. Для параллельной работы поднимайте отдельные экземпляры с отдельными identity и каталогами.

Задача по умолчанию выходит в сеть `bridge`. `AFLOW_JOB_NETWORK=none` отключает её сеть. Память, CPU и число процессов задают `AFLOW_JOB_MEMORY` (по умолчанию `1g`), `AFLOW_JOB_CPUS` (`2`) и `AFLOW_JOB_PIDS` (`512`). Сборка с меткой `docker-socket` использует `AFLOW_JOB_BUILD_MEMORY` (`2g`) и 1024 процесса.

`AFLOW_DOCKER_SOCKET` — абсолютный путь сокета, обычно `/var/run/docker.sock`. Он монтируется только в задачу с меткой `docker-socket`. Раннер регистрируют с метками `docker` и `docker-socket`, если он должен и запускать обычные задачи с меткой `docker`, и собирать образы. Compose раннера уже пробрасывает сокет демону и задаёт эти переменные. Сам факт монтирования сокета в контейнер раннера ещё не отдаёт его задаче.
