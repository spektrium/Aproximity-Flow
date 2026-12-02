# Конфигурация раннера

Флаги имеют приоритет над переменными окружения, затем читаются значения из `runner.json`. `--config` можно задать через `AFLOW_RUNNER_CONFIG`. Опции `--data-dir`, `--ca-file`, `--allow-insecure-http` соответствуют `AFLOW_RUNNER_DATA_DIR`, `AFLOW_RUNNER_CA_FILE`, `AFLOW_RUNNER_ALLOW_HTTP`. Каталог данных по умолчанию находится рядом с файлом конфигурации с суффиксом `.data`. `AFLOW_RUNNER_SERVER` и `AFLOW_RUNNER_ENROLLMENT_TOKEN` применяются при регистрации. Предпочтительный ввод токена — `--token-stdin`.

Сервер настраивает интервалы через `AFLOW_RUNNER_HEARTBEAT_INTERVAL`, `AFLOW_RUNNER_HEARTBEAT_TTL` и `AFLOW_RUNNER_LEASE_TTL`. Значения по умолчанию 10s, 45s и 120s. TTL heartbeat покрывает минимум три интервала, lease TTL больше TTL heartbeat. HTTP требуется отдельно разрешить в настройках обеих сторон. Один экземпляр протокола 2 принимает одну задачу одновременно. Для параллельной работы поднимайте отдельные экземпляры с отдельными identity и каталогами.
