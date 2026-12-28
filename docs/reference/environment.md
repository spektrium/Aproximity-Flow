# Переменные окружения

Defaults сервера прочитаны из Go. Compose может задавать другие значения. Смотрите [шаблоны сервера](../../deploy/server/) и [раннера](../../deploy/runner/). Интервалы используют формат Go duration, например `30s` или `168h` (семь суток). Единица `d` не поддерживается. Для сроков хранения отсутствие значения, пустая строка, ноль и отрицательные интервалы оставляют стандартный срок.

## Сервер

| Переменная | Тип | По умолчанию | Назначение |
|---|---|---|---|
| `AFLOW_ARTIFACT_DIR` | Строка | `data/artifacts` | Постоянный локальный каталог обычных артефактов и кеша |
| `AFLOW_ARTIFACT_MAX_BYTES` | Целое | `0` | Лимит одного потокового артефакта, ноль оставляет лимит хранилища |
| `AFLOW_ARTIFACT_QUOTA` | Целое | `0` | Квота проекта, ноль оставляет лимит хранилища |
| `AFLOW_AUTO_MIGRATE` | Boolean | `false` | Применяет миграции при запуске |
| `AFLOW_BOOTSTRAP_TOKEN` | Строка | `Не задан` | Одноразовый стартовый секрет администратора |
| `AFLOW_CACHE_RETENTION` | Интервал Go | `168h` | Срок жизни записей кеша |
| `AFLOW_CREDENTIAL_KEY` | Строка | `Не задан` | Base64 для 32 байт ключа, храните отдельно от БД |
| `AFLOW_DATABASE_URL` | Строка | `Не задан` | DSN PostgreSQL, обязательна для запуска рабочего сервера |
| `AFLOW_ENV` | Строка | `development` | development или production. Влияет на требования TLS и защиту сессии |
| `AFLOW_GIT_ALLOWLIST` | Строка | `Не задан` | Список разрешённых приватных Git-хостов через запятую |
| `AFLOW_HTTP_ADDR` | Строка | `:8080` | Адрес прослушивания HTTP |
| `AFLOW_IDLE_TIMEOUT` | Интервал Go | `60s` | Срок простаивания HTTP-соединения |
| `AFLOW_LOG_LEVEL` | Строка | `info` | Уровень журнала процесса |
| `AFLOW_MIGRATIONS_DIR` | Строка | `Не задан` | Каталог внешних миграций, иначе встроенные |
| `AFLOW_PRIVATE_DATA_RETENTION` | Интервал Go | `336h` | Срок хранения закрытых данных задания |
| `AFLOW_PROJECT_STORAGE_RETENTION` | Интервал Go | `2160h` | Срок хранения прежних версий объектов проекта |
| `AFLOW_PUBLIC_RUNNER_CATALOG` | Строка | `Не задан` | Разрешает каталог официальных релизов GitHub, если частный источник не настроен. off отключает внешние запросы |
| `AFLOW_PUBLIC_URL` | Строка | `Не задан` | Внешний HTTPS-адрес сервера |
| `AFLOW_READY_TIMEOUT` | Интервал Go | `2s` | Лимит подготовки ответа readiness |
| `AFLOW_READ_HEADER_TIMEOUT` | Интервал Go | `5s` | Таймаут чтения HTTP-заголовков |
| `AFLOW_READ_TIMEOUT` | Интервал Go | `15s` | Таймаут чтения запроса |
| `AFLOW_REMEMBER_TTL` | Интервал Go | `336h` | Срок запомненной браузерной сессии |
| `AFLOW_REQUEST_TIMEOUT` | Интервал Go | `10s` | Бюджет обычного запроса |
| `AFLOW_RUNNER_ALLOW_HTTP` | Boolean | `false` | Допускает HTTP у протокола раннеров |
| `AFLOW_RUNNER_APT_COMPONENT` | Строка | `Не задан` | Компонент APT |
| `AFLOW_RUNNER_APT_DISTRIBUTION` | Строка | `Не задан` | Дистрибутив APT |
| `AFLOW_RUNNER_APT_KEY_FINGERPRINT` | Строка | `Не задан` | Ожидаемый отпечаток ключа APT |
| `AFLOW_RUNNER_APT_KEY_URL` | Строка | `Не задан` | Адрес открытого ключа APT |
| `AFLOW_RUNNER_APT_PACKAGE` | Строка | `Не задан` | Имя пакета раннера |
| `AFLOW_RUNNER_APT_URL` | Строка | `Не задан` | Адрес APT-репозитория |
| `AFLOW_RUNNER_DISTRIBUTION_CA_FILE` | Строка | `Не задан` | Корневой CA для дистрибуции |
| `AFLOW_RUNNER_DISTRIBUTION_INSECURE` | Boolean | `Не задан` | Политика HTTP дистрибуции, если явно задана |
| `AFLOW_RUNNER_DISTRIBUTION_TOKEN` | Строка | `Не задан` | Токен чтения приватной дистрибуции, хранится на сервере |
| `AFLOW_RUNNER_DISTRIBUTION_URL` | Строка | `Не задан` | Базовый адрес дистрибуции |
| `AFLOW_RUNNER_HEARTBEAT_INTERVAL` | Интервал Go | `10s` | Интервал heartbeat, назначаемый сервером |
| `AFLOW_RUNNER_HEARTBEAT_TTL` | Интервал Go | `45s` | Время актуальности heartbeat |
| `AFLOW_RUNNER_IMAGE` | Строка | `Не задан` | Образ раннера в инструкциях установки |
| `AFLOW_RUNNER_LEASE_TTL` | Интервал Go | `120s` | Срок аренды задания |
| `AFLOW_RUNNER_MAINTENANCE` | Boolean | `false` | Останавливает выдачу новых задач |
| `AFLOW_RUNNER_MANIFEST_URL` | Строка | `Не задан` | Адрес манифеста выпуска |
| `AFLOW_RUNNER_REGISTRY` | Строка | `Не задан` | Registry образа раннера |
| `AFLOW_RUNNER_RELEASE_CHANNEL` | Строка | `Не задан` | Канал выпусков раннера |
| `AFLOW_RUNNER_SIGNING_PUBLIC_KEY_FILE` | Строка | `Не задан` | Файл открытого ключа подписи манифеста |
| `AFLOW_S3_ACCESS_KEY` | Строка | `Не задан` | Серверный идентификатор ключа, обязателен для s3 |
| `AFLOW_S3_ALLOW_HTTP` | Boolean | `false` | Исключение из правила HTTPS |
| `AFLOW_S3_BUCKET` | Строка | `Не задан` | Бакет, обязателен для s3 |
| `AFLOW_S3_CA_FILE` | Строка | `Не задан` | Файл корневого CA для endpoint S3 |
| `AFLOW_S3_ENDPOINT` | Строка | `Не задан` | HTTPS origin, обязателен для s3 |
| `AFLOW_S3_PATH_STYLE` | Boolean | `true` | Адресация бакета в пути URL |
| `AFLOW_S3_PREFIX` | Строка | `Не задан` | Ключевой префикс объектов бакета |
| `AFLOW_S3_REGION` | Строка | `us-east-1` | Регион подписи S3-запросов |
| `AFLOW_S3_SECRET_KEY` | Строка | `Не задан` | Серверный секрет, обязателен для s3 |
| `AFLOW_SESSION_TTL` | Интервал Go | `12h` | Срок обычной браузерной сессии |
| `AFLOW_SHUTDOWN_TIMEOUT` | Интервал Go | `15s` | Время штатного завершения сервера |
| `AFLOW_SOURCE_URL` | Строка | `Не задан` | HTTPS-адрес соответствующего исходного кода этой версии. Пустое значение оставляет адрес, записанный в бинарник при сборке. Изменённая сетевая версия должна указывать на исходники именно этой версии |
| `AFLOW_STATE_ENCRYPTION_KEY` | Строка | `Не задан` | Base64 для 32 байт ключа шифрования state. Если не задан, используется ключ credentials |
| `AFLOW_STATE_HISTORY_RETENTION` | Интервал Go | `2160h` | Срок хранения истории управляемого состояния Terraform/OpenTofu |
| `AFLOW_STATE_PREVIOUS_KEYS` | Список Base64 | `Не задан` | До 16 прежних ключей Base64 по 32 байта, через запятую. Используются для чтения ранее зашифрованных данных |
| `AFLOW_STORAGE_BACKEND` | Строка | `local` | local или s3 |
| `AFLOW_STREAM_TIMEOUT` | Интервал Go | `15m` | Бюджет потоковой передачи |
| `AFLOW_TRUSTED_PROXIES` | Список CIDR | `Не задан` | CIDR доверенных прокси через запятую |
| `AFLOW_WEB_DIR` | Строка | `Не задан` | Путь к собранному интерфейсу |
| `AFLOW_WRITE_TIMEOUT` | Интервал Go | `30s` | Таймаут записи ответа |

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
| `AFLOW_RUNNER_ASCII` | Строка | `Не задан` | Принудительный ASCII-вывод CLI |
| `AFLOW_RUNNER_CA_FILE` | Путь | `Не задан` | CA для TLS до сервера, параметр --ca-file |
| `AFLOW_RUNNER_CONFIG` | Путь | `См. CLI` | Файл конфигурации, параметр --config |
| `AFLOW_RUNNER_DATA_DIR` | Путь | `См. CLI` | Каталог identity и локального журнала, параметр --data-dir |
| `AFLOW_RUNNER_ENROLLMENT_TOKEN` | Строка | `Не задан` | Одноразовый токен, параметр --token |
| `AFLOW_RUNNER_LOG_LEVEL` | Строка | `info` | Уровень журнала процесса: debug, info, warn, error |
| `AFLOW_RUNNER_NO_COLOR` | Строка | `Не задан` | Отключает цвет CLI вместе с NO_COLOR |
| `AFLOW_RUNNER_SERVER` | URL | `Не задан` | Адрес при регистрации, параметр --server |
| `AFLOW_RUNNER_SIGNING_PUBLIC_KEY_FILE` | Путь | `Не задан` | Ключ проверки обновления, параметр --public-key |
| `AFLOW_RUNNER_TOKEN_FILE` | Путь | `Не задан` | Файл одноразового токена, параметр --token-file |
| `AFLOW_TRUSTED_DOCKER` | Boolean | `false` | Учитывать отдельный серверный grant на сокет |

[Файл конфигурации раннера](../runners/configuration.md)
