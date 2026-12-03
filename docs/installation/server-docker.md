# Сервер в Docker

Исходный код на сервере не нужен. Нужны Docker и опубликованный образ.

## Подготовка

1. Скопируйте `deploy/server/.env.example` в `deploy/server/.env` и выставьте права `0600`.
2. Задайте образ, версию, пароль базы и `AFLOW_DATABASE_URL`.
3. Для встроенной базы укажите `AFLOW_POSTGRES_TLS_DIR` с файлами `server.crt` и `server.key`. Compose монтирует каталог только для чтения и включает TLS. Имя `postgres` должно быть в SAN, если DSN использует `sslmode=verify-full` и хост `postgres`.
4. Ключ `AFLOW_CREDENTIAL_KEY` — base64 ровно 32 байт: `openssl rand -base64 32`.

PostgreSQL должен читать каталог и сертификат. Закрытый ключ передайте владельцу процесса PostgreSQL с режимом `0600` либо `root` с группой процесса и режимом `0640`. Группу для образа можно посмотреть командой `docker run --rm --entrypoint id postgres:18.7 postgres`. Для `sslmode=verify-full` подключите CA к контейнеру сервера и укажите `sslrootcert` в DSN. `sslmode=require` проверяет наличие шифрования, а `verify-full` также проверяет доверие и имя хоста.

## Запуск

Из каталога `deploy/server`:

```sh
docker compose pull
docker compose up -d
docker compose ps
```

Ожидаемый результат: сервис `server` healthy, HTTP отвечает на `127.0.0.1:8080`. Порт PostgreSQL наружу не публикуется.

Внешняя база: `docker compose -f compose.external-db.yaml up -d`. В этом файле сервиса PostgreSQL нет.

## Обратный прокси

Пример — `deploy/server/Caddyfile`. Прокси в сети сервиса обращается к `server:8080`. Для прокси на хосте укажите `127.0.0.1:8080` в upstream. Публичный адрес запишите в `AFLOW_PUBLIC_URL`. Доверенные CIDR непосредственного прокси задаются через `AFLOW_TRUSTED_PROXIES`. [Настройки reverse proxy](../operations/reverse-proxy.md)

Свой CA для исходящих запросов дистрибуции — файл `AFLOW_RUNNER_DISTRIBUTION_CA_FILE`, смонтированный в контейнер. Проверка TLS не отключается.

## Если сервер не стал healthy

Проверьте `docker compose logs postgres server`. Если база не стартовала, сверяйте расположение сертификата и права на ключ. Если база healthy, проверьте DSN, TLS и версию схемы. Для этой сборки нужна схема 20.
