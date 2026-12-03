# Сервер

`compose.yaml` поднимает сервер и PostgreSQL из готовых образов. `compose.external-db.yaml` поднимает только сервер.

Скопируйте `.env.example` в `.env`. Реальных паролей в примере нет. Права файла — `0600`.

```sh
docker compose pull
docker compose up -d
```

Порт базы наружу не публикуется. Сервер доступен на `127.0.0.1:8080`. Проверка — `aproximity-server ready` внутри контейнера.

Образ `postgres:18.7` не включает TLS. Production отклоняет `sslmode=disable`. Для базы без сертификатов используйте внешний сервер, который уже говорит TLS, и `compose.external-db.yaml`.

Обратный прокси — `Caddyfile`. Копии и обновление: [backup](../../docs/administration/backup-restore.md), [обновление сервера](../../docs/upgrades/server.md). Разработка собирает исходники через `../development/compose.yaml`.
