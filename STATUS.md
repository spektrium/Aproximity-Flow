# Состояние

Фаза 00 выполнена. Фазы 01–11 не начаты.

Модуль: `aproximity.dev/flow`. Версии и отложенный реестр возможностей зафиксированы в [ADR 0002](docs/adr/0002-bootstrap.md). Публичный контракт API не менялся: добавлены пробы развёртывания и чтение каталога `/api/v1/features`.

## 00 — реализовано

- Сервер: конфигурация из окружения, пул PostgreSQL в UTC, Goose-миграции, graceful shutdown с переводом проб в draining, Chi, request ID, envelope ошибок, заголовки безопасности.
- `GET /healthz`, `GET /readyz`, `GET /api/v1/features`, `GET /api/v1/openapi.yaml`. Готовность требует доступную базу и строку `platform_meta`. Ответ не содержит учётных данных и install id.
- Миграция `migrations/00001_platform_meta.sql`. Down удаляет только эту таблицу.
- Runner собирается отдельно и в этой сборке ограничивается `--help` / `--version`. Протокол выполнения не имитируется.
- Vue 3: состояние системы, RU/EN, светлая и тёмная темы, каталог возможностей с сервера. Нереализованные разделы не показывают действий. Прямой URL такого раздела объясняет, что возможности нет.
- Compose, Dockerfile (цели `server` и `runner`), Makefile, `.github/workflows/ci.yml`.

## Проверки

Команды запускались 2026-12-02 на Windows.

| Команда | Результат |
|---|---|
| `go test ./...` | pass |
| `go vet ./...` | pass, замечаний нет |
| `go test -race ./...` | не запускался: локальный Go сообщает, что `-race` требует cgo |
| `go test -tags=integration -count=1 ./tests/integration` | pass, `TestMigrationReadinessRollback` 0.34s |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm run test` | pass, 2 файла, 6 тестов |
| `npm run build` | pass |
| Playwright `e2e/status.spec.ts` | pass, 1 тест |
| `aproximity-runner --help` | exit 0 |
| `GET /healthz` | 200, `live: true` |
| `GET /readyz` | 200, database up, schema phase `00` |
| `GET /api/v1/projects` | 404, envelope `not_found` |
| `POST /healthz` | 405, envelope `method_not_allowed` |
| `docker compose build server` | образ `aproximity-flow-server` собран |
| `docker build --target runner` | образ `aproximity-flow-runner` собран |
| `docker run --rm` обоих образов с `--help` | exit 0 |

Интеграционный тест на PostgreSQL 18.7: до миграции схема `down` и readiness 503; после `up` phase `00` и readiness 200; повторный `up` идемпотентен; `down` снова делает схему `down`; следующий `up` восстанавливает phase `00`.

Контраст пар токенов, которые использует экран, посчитан локально: все перечисленные пары не ниже 4.5:1. Симлинк-проверку статики Windows не выполнил: создание ссылки отклонено без привилегии. Раздача ограничена `os.Root`.

Скриншоты: `artifacts/screenshots/phase-00/status-light-1440.png`, `status-dark-1440.png`, `status-dark-1366.png`, `status-dark-ru-1366.png`.

## Миграции

`00001_platform_meta` создаёт singleton и записывает phase `00`. Откат: `aproximity-server migrate down --yes` или Down-секция Goose. Откат проверен тестом. Данных арендаторов в таблице нет.

PostgreSQL 18 хранит данные в `/var/lib/postgresql`, не в прежнем `/var/lib/postgresql/data`. Первый запуск Compose с прежним путём падал; путь в Compose исправлен, контейнер после этого стал healthy.

## Риски

- Входа ещё нет. Пробы и каталог публичны и не заменяют RBAC. Секретов в них нет.
- Каталог возможностей хранится в памяти процесса. Таблица и переключатели фазы 11 ещё не созданы.
- `go test -race` здесь недоступен.
- Пароль Compose и `sslmode=disable` только для локальной сети Docker. Production отклоняет такой URL.
- TLS завершает обратный прокси. HSTS сервер ставит только при `AFLOW_ENV=production`.
- `npm audit` при установке фронтенда сообщил о 5 moderate в инструментах сборки. В образ сервера попадает собранный `dist`, не `node_modules`. Аудит не исправлялся принудительным обновлением.

## Дальше

Фаза 01: токены и дизайн-система. Её экраны не входят в эту сборку.

| Фаза | Статус | Проверки |
|---|---|---|
| 00 | done | см. таблицу выше |
| 01 | planned | не запускались |
| 02 | planned | не запускались |
| 03 | planned | не запускались |
| 04 | planned | не запускались |
| 05 | planned | не запускались |
| 06 | planned | не запускались |
| 07 | planned | не запускались |
| 08 | planned | не запускались |
| 09 | planned | не запускались |
| 10 | planned | не запускались |
| 11 | planned | не запускались |
