# Конфигурация раннера

Файл `/etc/aflow/runner.json`, режим `0600`:

```json
{
  "server": "https://flow.example",
  "token": "persistent-runner-credential",
  "runner_id": "00000000-0000-0000-0000-000000000000",
  "allow_insecure_http": false,
  "ca_file": "/etc/aflow/ca.pem",
  "data_dir": "/var/lib/aflow"
}
```

`token` здесь — постоянные учётные данные после регистрации, не токен регистрации и не токен репозитория артефактов. В Compose identity хранится в томе `runner-config`, состояние — в `runner-state`. Не кладите файл в репозиторий и не пишите постоянный токен в файл Compose.

Переменные процесса раннера:

| Переменная | Смысл |
|---|---|
| `AFLOW_RUNNER_CONFIG` | Путь к `runner.json`, если нет `--config` |
| `AFLOW_RUNNER_DATA_DIR` | Каталог состояния. Флаг `--data-dir` имеет приоритет; каталог должен иметь режим `0700` |
| `AFLOW_RUNNER_CA_FILE` | Дополнительный CA для HTTPS-соединения раннера с Flow |
| `AFLOW_RUNNER_SERVER` | Адрес сервера для первой регистрации контейнера |
| `AFLOW_RUNNER_TOKEN_FILE` | Файл с токеном регистрации. Используется только если identity ещё нет |
| `AFLOW_RUNNER_ALLOW_HTTP` | Явное разрешение cleartext HTTP |
| `AFLOW_RUNNER_LOG_LEVEL` | Уровень журнала процесса: debug, info, warn, error |
| `AFLOW_JOB_NETWORK` | `bridge` по умолчанию, `none` отключает сеть задачи |
| `AFLOW_JOB_CPUS`, `AFLOW_JOB_MEMORY`, `AFLOW_JOB_PIDS` | Обычные лимиты: 2 CPU, `1g`, 512 процессов |
| `AFLOW_JOB_BUILD_MEMORY` | Лимит памяти для задачи, которой выдан сокет Docker: `2g` по умолчанию |
| `AFLOW_DOCKER_SOCKET` | Путь сокета, который можно смонтировать в защищённую задачу |
| `AFLOW_TRUSTED_DOCKER` | Разрешает выдать сокет задаче только вместе с остальными условиями доверия |

Перезагрузка конфигурации — перезапуск службы. Отдельного сигнала SIGHUP цикл выполнения не обрабатывает: так recovery не получает второй путь чтения файла.

Несколько раннеров на одном хосте — разные файлы конфигурации, разные `data_dir` и разные identity. Общий каталог состояния не используется.

Используйте фактический каталог процесса для `doctor`, `update` и запуска. У systemd это `/var/lib/aflow`, у Compose — `/var/lib/aflow/state` внутри контейнера. Если оператор не указал каталог и путь отсутствует в конфигурации, CLI использует `<путь-конфигурации>.data`. Протокол 2 обслуживает один активный Docker job на процесс.

Пример Compose без токена в файле: [`deploy/runner/compose.yaml`](../../deploy/runner/compose.yaml). Образ должен быть закреплён версией или digest из манифеста, а не тегом `latest` как единственным источником версии.
