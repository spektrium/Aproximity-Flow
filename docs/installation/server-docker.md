# Сервер в Docker

Исходный код на сервере не нужен. Нужны Docker и опубликованный образ.

## Подготовка

1. Скопируйте `deploy/server/.env.example` в `deploy/server/.env` и выставьте права `0600`.
2. Задайте образ, версию, пароль базы и `AFLOW_DATABASE_URL`.
3. В `AFLOW_ENV=production` адрес базы принимает только `sslmode=require`, `verify-ca` или `verify-full`. Образ `postgres:18.7` сам TLS не включает. Для базы без TLS используйте внешний сервер с сертификатами либо смонтируйте сертификаты в PostgreSQL до запуска.
4. Ключ `AFLOW_CREDENTIAL_KEY` — base64 ровно 32 байт: `openssl rand -base64 32`.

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

Пример — `deploy/server/Caddyfile`. Прокси обращается к `server:8080`. Публичный адрес запишите в `AFLOW_PUBLIC_URL`. Для доверия к адресу клиента задайте `AFLOW_TRUSTED_PROXIES` списком CIDR.

Свой CA для исходящих запросов дистрибуции — файл `AFLOW_RUNNER_DISTRIBUTION_CA_FILE`, смонтированный в контейнер. Проверка TLS не отключается.

## Если сервер не стал healthy

`docker compose logs server` покажет отказ конфигурации. Частая причина — `sslmode=disable` в production или пустой `AFLOW_DATABASE_URL`.
