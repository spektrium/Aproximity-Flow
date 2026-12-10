# Переменные окружения

Defaults сервера прочитаны из Go. Compose может задавать другие значения. Смотрите [шаблоны сервера](../../deploy/server/) и [раннера](../../deploy/runner/). Для интервалов используйте значения Go duration, например `30s`.

## Сервер

| Переменная | Тип | По умолчанию | Назначение |
|---|---|---|---|
| `AFLOW_ARTIFACT_DIR` | Строка | `data/artifacts` | См. параметры сервера |
| `AFLOW_ARTIFACT_MAX_BYTES` | Целое | `0` | Лимит одного потокового артефакта, ноль оставляет лимит хранилища |
| `AFLOW_ARTIFACT_QUOTA` | Целое | `0` | Квота проекта, ноль оставляет лимит хранилища |
| `AFLOW_AUTO_MIGRATE` | Boolean | `false` | Применяет миграции при запуске |
| `AFLOW_BOOTSTRAP_TOKEN` | Строка | `Не задан` | Одноразовый стартовый секрет администратора |
| `AFLOW_CREDENTIAL_KEY` | Строка | `Не задан` | Base64 для 32 байт ключа, храните отдельно от БД |
| `AFLOW_DATABASE_URL` | Строка | `Не задан` | DSN PostgreSQL, обязательна для запуска рабочего сервера |
| `AFLOW_ENV` | Строка | `development` | См. параметры сервера |
| `AFLOW_GIT_ALLOWLIST` | Строка | `Не задан` | Список разрешённых приватных Git-хостов через запятую |
| `AFLOW_HTTP_ADDR` | Строка | `:8080` | См. параметры сервера |
| `AFLOW_IDLE_TIMEOUT` | Интервал Go | `60s` | См. параметры сервера |
| `AFLOW_LOG_LEVEL` | Строка | `info` | См. параметры сервера |
| `AFLOW_MIGRATIONS_DIR` | Строка | `Не задан` | Каталог внешних миграций, иначе встроенные |
| `AFLOW_PUBLIC_URL` | Строка | `Не задан` | Внешний HTTPS-адрес сервера |
| `AFLOW_READY_TIMEOUT` | Интервал Go | `2s` | См. параметры сервера |
| `AFLOW_READ_HEADER_TIMEOUT` | Интервал Go | `5s` | См. параметры сервера |
| `AFLOW_READ_TIMEOUT` | Интервал Go | `15s` | См. параметры сервера |
| `AFLOW_REMEMBER_TTL` | Интервал Go | `336h` | См. параметры сервера |
| `AFLOW_REQUEST_TIMEOUT` | Интервал Go | `10s` | См. параметры сервера |
| `AFLOW_RUNNER_ALLOW_HTTP` | Boolean | `false` | Допускает HTTP у протокола раннеров |
| `AFLOW_RUNNER_APT_COMPONENT` | Строка | `Не задан` | Настройка дистрибуции или аренды раннеров |
| `AFLOW_RUNNER_APT_DISTRIBUTION` | Строка | `Не задан` | Настройка дистрибуции или аренды раннеров |
| `AFLOW_RUNNER_APT_KEY_FINGERPRINT` | Строка | `Не задан` | Настройка дистрибуции или аренды раннеров |
| `AFLOW_RUNNER_APT_KEY_URL` | Строка | `Не задан` | Настройка дистрибуции или аренды раннеров |
| `AFLOW_RUNNER_APT_PACKAGE` | Строка | `Не задан` | Настройка дистрибуции или аренды раннеров |
| `AFLOW_RUNNER_APT_URL` | Строка | `Не задан` | Настройка дистрибуции или аренды раннеров |
| `AFLOW_RUNNER_DISTRIBUTION_CA_FILE` | Строка | `Не задан` | Настройка дистрибуции или аренды раннеров |
| `AFLOW_RUNNER_DISTRIBUTION_INSECURE` | Boolean | `Не задан` | Политика HTTP дистрибуции, если явно задана |
| `AFLOW_RUNNER_DISTRIBUTION_TOKEN` | Строка | `Не задан` | Настройка дистрибуции или аренды раннеров |
| `AFLOW_RUNNER_DISTRIBUTION_URL` | Строка | `Не задан` | Настройка дистрибуции или аренды раннеров |
| `AFLOW_RUNNER_HEARTBEAT_INTERVAL` | Интервал Go | `10s` | Настройка дистрибуции или аренды раннеров |
| `AFLOW_RUNNER_HEARTBEAT_TTL` | Интервал Go | `45s` | Настройка дистрибуции или аренды раннеров |
| `AFLOW_RUNNER_IMAGE` | Строка | `Не задан` | Настройка дистрибуции или аренды раннеров |
| `AFLOW_RUNNER_LEASE_TTL` | Интервал Go | `120s` | Настройка дистрибуции или аренды раннеров |
| `AFLOW_RUNNER_MAINTENANCE` | Boolean | `false` | Останавливает выдачу новых задач |
| `AFLOW_RUNNER_MANIFEST_URL` | Строка | `Не задан` | Настройка дистрибуции или аренды раннеров |
| `AFLOW_RUNNER_REGISTRY` | Строка | `Не задан` | Настройка дистрибуции или аренды раннеров |
| `AFLOW_RUNNER_RELEASE_CHANNEL` | Строка | `Не задан` | Настройка дистрибуции или аренды раннеров |
| `AFLOW_RUNNER_SIGNING_PUBLIC_KEY_FILE` | Строка | `Не задан` | Настройка дистрибуции или аренды раннеров |
| `AFLOW_SESSION_TTL` | Интервал Go | `12h` | См. параметры сервера |
| `AFLOW_SHUTDOWN_TIMEOUT` | Интервал Go | `15s` | См. параметры сервера |
| `AFLOW_STORAGE_BACKEND` | Строка | `local` | local или s3 |
| `AFLOW_STREAM_TIMEOUT` | Интервал Go | `15m` | См. параметры сервера |
| `AFLOW_TRUSTED_PROXIES` | Список CIDR | `Не задан` | CIDR доверенных прокси через запятую |
| `AFLOW_WEB_DIR` | Строка | `Не задан` | Путь к собранному интерфейсу |
| `AFLOW_WRITE_TIMEOUT` | Интервал Go | `30s` | См. параметры сервера |

## Раннер

| Переменная | Тип | По умолчанию | Назначение |
|---|---|---|---|
| `AFLOW_CHECKOUT_IMAGE` | Образ | `alpine:3.22` | Образ helper для checkout и workspace |
| `AFLOW_DOCKER_SOCKET` | Путь | `См. конфигурацию` | Локальный сокет доверенного Docker |
| `AFLOW_JOB_BUILD_MEMORY` | Размер Docker | `2g` | Лимит памяти для разрешённой сборки |
| `AFLOW_JOB_CPUS` | Число | `2` | Лимит CPU Docker |
| `AFLOW_JOB_MEMORY` | Размер Docker | `1g` | Лимит памяти задачи |
| `AFLOW_JOB_NETWORK` | Строка | `bridge` | Профиль Docker раннера: bridge или none |
| `AFLOW_JOB_PIDS` | Целое | `512` | Лимит PID задачи |
| `AFLOW_RUNNER_ALLOW_HTTP` | Boolean | `См. конфигурацию` | Допускает HTTP при разрешении сервера |
| `AFLOW_RUNNER_CA_FILE` | Путь | `Не задан` | CA для TLS до сервера, параметр --ca-file |
| `AFLOW_RUNNER_CONFIG` | Путь | `См. CLI` | Файл конфигурации, параметр --config |
| `AFLOW_RUNNER_DATA_DIR` | Путь | `См. CLI` | Каталог identity и локального журнала, параметр --data-dir |
| `AFLOW_RUNNER_ENROLLMENT_TOKEN` | Строка | `Не задан` | Одноразовый токен, параметр --token |
| `AFLOW_RUNNER_SERVER` | URL | `Не задан` | Адрес при регистрации, параметр --server |
| `AFLOW_RUNNER_SIGNING_PUBLIC_KEY_FILE` | Путь | `Не задан` | Ключ проверки обновления, параметр --public-key |
| `AFLOW_TRUSTED_DOCKER` | Boolean | `false` | Учитывать отдельный серверный grant на сокет |

[Файл конфигурации раннера](../runners/configuration.md)
