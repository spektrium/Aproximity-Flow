# Чеклист выпуска

| Шаг | Статус |
|---|---|
| Схема 30, протокол 2, ABI не повышены | да |
| Репетиция миграций тега v0.3.1 | да, один тест PostgreSQL |
| `pg_restore` базы | да |
| Чужой ключ не отдаёт plaintext | да, `OpenBox` |
| DEB amd64: установка, обновление с 0.3.1, remove, purge | да |
| DEB arm64 исполнен | нет |
| Подписанный манифест раннера и SBOM | да, одноразовый ключ, не ключ выпуска |
| OCI server, runner, docs | нет |
| JFrog | нет |
| Чистая установка Compose | нет |
| systemd enrollment | нет |
| Стенд Proxmox / Forgejo / TLS | нет |
| Обязательные checks PR | ждут прогон после push |
| `/stable/` не переключён | да |
| Тег и GitHub Release | не создавались |

Инструкция ruleset, без изменения настроек: `docs/ci/release-process.md`.
