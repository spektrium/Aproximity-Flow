# Состояние

Фазы 00–07 выполнены. Фазы 08–11 не начаты.

Модуль: `aproximity.dev/flow`. Версии и отложенный реестр возможностей зафиксированы в [ADR 0002](docs/adr/0002-bootstrap.md). Изоляция preview — в [ADR 0003](docs/adr/0003-preview-build.md). Локальный вход — в [ADR 0004](docs/adr/0004-local-identity.md). Компилятор — в [ADR 0005](docs/adr/0005-compiler.md). Очередь выполнения — в [ADR 0006](docs/adr/0006-engine.md). Раннер — в [ADR 0007](docs/adr/0007-runner.md). Журналы — в [ADR 0008](docs/adr/0008-logs.md). Git — в [ADR 0009](docs/adr/0009-git.md). OpenAPI дополнен путями идентификации; пробы и каталог возможностей сохранили прежний смысл.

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

## 01 — реализовано

- Общая оболочка: sidebar, header, breadcrumbs, кнопки, таблицы, вкладки, статусы, modal, drawer, формы, toasts, skeleton, empty/error, feature gate. Токены фазы 00 не менялись.
- Production-сборка по-прежнему содержит только состояние системы внутри оболочки. Каталог экранов живёт в `web/preview.html` и собирается в `web/dist-preview`. В `web/dist` нет маркера `aflow-preview-fixture`.
- Эталон preview — деталь пайплайна: граф, задачи, журнал как текст, retry/cancel/manual с правами, pending и подтверждением отмены. Остальные экраны каталога открываются из preview и работают на фикстурах. Переключатели реестра возможностей выключены.
- Миграций нет.

## Проверки фазы 01

Команды запускались 2026-12-02 на Windows.

| Команда | Результат |
|---|---|
| `go test ./...` | pass |
| `go vet ./...` | pass |
| `go test -race ./...` | не запускался: `-race` требует cgo |
| `go test -tags=integration` | не запускался: схема не менялась |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm run test` | pass, 6 файлов, 11 тестов |
| `npm run build` | pass; в `dist` нет `aflow-preview-fixture` |
| `npm run build:preview` | pass; маркер есть в `dist-preview` |
| Playwright `e2e/preview.spec.ts` | pass, 3 теста: 1440/1920/1366 × light/dark, клавиатура, роль, отмена, каталог, форма входа |
| Playwright `e2e/status.spec.ts` | не запускался: сервер на `:8080` не поднимался |

Скриншоты: `artifacts/screenshots/phase-01/pipeline-light-1440.png`, `pipeline-dark-1440.png`, `pipeline-light-1920.png`, `pipeline-dark-1920.png`, `pipeline-light-1366.png`, `pipeline-dark-1366.png`. Горизонтального overflow страницы на этих размерах не было. Журнал и таблицы прокручиваются внутри своих областей.

## Миграции

Новых миграций нет. `00001_platform_meta` не менялась.

## Риски

- Preview меняет только память браузера. Это не выполнение пайплайнов и не RBAC.
- Граф в preview — фиксированная раскладка фикстуры. Vue Flow не подключался.
- Вход, приглашения и токен раннера в preview не создают учётных данных. Показанный токен — строка `preview-token-not-a-secret`.
- Реестр возможностей по-прежнему не хранится в базе. Переключатель на экране features выключен.
- `go test -race` здесь недоступен.

## 02 — реализовано

- Миграция `migrations/00002_identity.sql`: пользователи, сессии, bootstrap, организации, членство, проекты, права проекта, аудит. `platform_meta` и phase `00` не меняются.
- Argon2id, cookie-сессия, CSRF, одноразовый bootstrap, общий ответ на неверный вход, ограничение попыток в процессе, запрет отключения последнего администратора и последнего владельца.
- Платформенный администратор не видит чужие организации. Объект вне области доступа возвращает 404.
- `aproximity-server recover --username NAME --yes` печатает новый пароль один раз и пишет аудит.
- Экраны входа, первого запуска без Git, профиля, пользователей, организаций и настроек проекта. Разделы Git, переменных, секретов, раннеров, триггеров, вебхуков и хранения остаются недоступными. Пайплайны по-прежнему выключены.

## Проверки фазы 02

Команды запускались 2026-12-02 на Windows. Сервер для браузерной проверки слушал `:8080` с `AFLOW_AUTO_MIGRATE=true` и локальным `AFLOW_BOOTSTRAP_TOKEN`.

| Команда | Результат |
|---|---|
| `go test ./...` | pass |
| `go vet ./...` | pass, замечаний нет |
| `go test -race ./...` | не запускался: `-race` требует cgo |
| `go test -tags=integration -count=1 ./tests/integration` | pass, включая параллельный bootstrap, CSRF, общий отказ входа, истечение и отзыв сессии, IDOR, последнего администратора и восстановление пароля |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm run test` | pass, 7 файлов, 13 тестов |
| `npm run build` | pass; в `dist` нет `aflow-preview-fixture` |
| Playwright `e2e/identity.spec.ts` | pass: первый запуск, организация, проект, пользователь, обе темы, RU, узкий viewport, общий отказ входа, прямой URL `/pipelines` |

Скриншоты: `artifacts/screenshots/phase-02/setup-light-1440.png`, `organization-light-1440.png`, `users-light-1440.png`, `users-dark-1440.png`, `users-dark-ru-1366.png`, `login-light-1440.png`. Снимок первого запуска показывает уже закрытую форму: администратор был создан предыдущим проходом того же сценария.

## Миграции

`00002_identity` добавляет таблицы идентификации и не трогает `platform_meta`. Один `down` удаляет идентичность и оставляет готовность на phase `00`. Второй `down` удаляет `platform_meta`. Это проверено `TestMigrationReadinessRollback`.

На локальной базе Compose созданы администратор `ada`, пользователь `hopper`, организация Platform и проект flow. Это данные проверки, не учётные данные поставки.

## Риски

- Ограничение входа живёт в памяти одного процесса и не учитывает адрес за прокси.
- Аудит пишется в таблицу, экран аудита не реализован.
- Запросы идентификации написаны в хранилище, а не сгенерированы sqlc. Форма таблиц есть в `db/schema.sql`.
- `go test -race` здесь недоступен.
- Пароль Compose и `sslmode=disable` только для локальной базы.

## 03 — реализовано

- Компилятор версии 1: строгий YAML, `version: 1`, defaults, stages, jobs, needs, steps, manual, optional manual, allow_failure, timeout, runner tags, явные artifact paths.
- Неявные `needs` — все задачи предыдущей стадии. `needs: []` убирает эти рёбра. Циклы, дубли ключей, лишние aliases и зависимость обязательной задачи от optional manual отклоняются. `allow_failure` оставляет предупреждение.
- Снимок неизменяем. Digest покрывает байты исходника и канонический граф. Повторное сохранение того же digest возвращает прежнюю строку.
- `POST /api/v1/projects/{id}/pipeline/lint` и `POST /api/v1/projects/{id}/pipeline`. Чтение — в области проекта, запись — у владельца организации или project write/admin. Чужой проект — 404.
- Экран `/configuration`: проверка и сохранение, граф по стадиям, RU/EN, обе темы. Запуск пайплайна не добавлен.

## Проверки фазы 03

Команды запускались 2026-12-02 на Windows.

| Команда | Результат |
|---|---|
| `go test ./...` | pass |
| `go vet ./...` | pass, замечаний нет |
| `go test -race ./...` | не запускался: `-race` требует cgo |
| `go test -tags=integration -count=1 ./tests/integration` | pass: готовность при трёх миграциях, идентификация, снимок и IDOR |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm run test` | pass, 7 файлов, 13 тестов |
| `npm run build` | pass; в `dist` нет `aflow-preview-fixture` |
| Playwright `e2e/compiler.spec.ts` | pass: проверка, сохранение, светлая и тёмная темы, RU, 1366, прямой URL `/pipelines` остаётся недоступным |

Скриншоты: `artifacts/screenshots/phase-03/configuration-light-1440.png`, `configuration-dark-1440.png`, `configuration-dark-ru-1366.png`.

## Миграции

`00003_pipeline_snapshots` создаёт таблицу снимков. Один `down` удаляет её и оставляет идентичность и phase `00`. Дальше откат совпадает с фазой 02. Проверено `TestMigrationReadinessRollback`.

## Риски

- Снимок не ставится в очередь. Capability `pipelines` выключена.
- Rules и expressions не принимаются.
- Лимит aliases — 8 узлов. Это ограничение документа, не песочница выполнения.
- `go test -race` здесь недоступен.

## 04 — реализовано

- Состояния пайплайна и задач с зафиксированным приоритетом: выполнение, очередь, отмена, unknown, обязательный провал, блокирующий manual, успех. Optional manual и `allow_failure` не валят пайплайн.
- Очередь в транзакции: аренда, fencing epoch, подтверждение старта, продление, идемпотентное завершение. Просроченная аренда становится `lost`/`unknown` и сама в очередь не возвращается.
- Ручная задача не занимает слот, пока её не запустят. Отмена сразу закрывает неначатые задачи и только запрашивает остановку арендованной.
- Раннер этой фазы — потребитель очереди организации с одноразовым токеном. Контейнер он не запускает. Экран раннеров остаётся недоступным.
- События пишутся в `event_outbox` и никуда не публикуются.

## Проверки фазы 04

Команды запускались 2026-12-02 на Windows.

| Команда | Результат |
|---|---|
| `go test ./...` | pass |
| `go vet ./...` | pass, замечаний нет |
| `go test -race ./...` | не запускался: `-race` требует cgo |
| `go test -tags=integration -count=1 ./tests/integration -run TestEngine\|TestConcurrent\|TestMigration` | pass: параллельный acquire, просроченный finish, восстановление аренды, ручная задача без слота, гонка отмены, откат четырёх миграций |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm run test` | pass, 7 файлов, 13 тестов |
| `npm run build` | pass |
| Playwright `e2e/engine.spec.ts` | pass: запуск снимка, очередь, отмена, светлая и тёмная темы, RU, 1366 |

Скриншоты: `artifacts/screenshots/phase-04/pipeline-light-1440.png`, `pipeline-dark-1440.png`, `pipeline-dark-ru-1366.png`.

## Миграции

`00004_engine` создаёт очередь, попытки, аренды, раннеры-потребители и outbox. Один `down` удаляет эти таблицы и оставляет снимки. Phase схемы остаётся `00`. Проверено `TestMigrationReadinessRollback`.

## Риски

- Нет исполнителя контейнеров и доставки логов. Задача в очереди ждёт аренды.
- Потерянная аренда не запускается повторно сама. Нужен явный retry.
- `event_outbox` не читает отдельный процесс.
- `go test -race` здесь недоступен.

## 05 — реализовано

- Одноразовая регистрация на 15 минут. Повторное предъявление токена отклоняется. Учётные данные продлеваются пульсом и отзываются отдельно.
- Раннер сам подключается к серверу, долго ждёт аренду и согласует протокол версии 1. Метки, организация и флаг protected решают, какую задачу он получит.
- Пропущенный пульс переводит раннер в offline и помечает его аренды как unknown. Pause, resume и drain меняют приём новых задач.
- Docker запускает задачу без сети, без монтирования хоста и без привилегий. Точный SHA снимается отдельным контейнером только для http(s) репозитория. Отмена и выход удаляют контейнер и том.
- Команды `aproximity-runner enroll` и `aproximity-runner run`. Установка: `deploy/runner` (systemd, Compose, Dockerfile). Экран `/runners`.

## Проверки фазы 05

Команды запускались 2026-12-02 на Windows. Docker 29.10.1.

| Команда | Результат |
|---|---|
| `go test ./...` | pass |
| `go vet ./...` | pass, замечаний нет |
| `go test -race ./...` | не запускался: `-race` требует cgo |
| `go test -tags=integration -count=1 ./tests/integration -run TestRunner\|TestMigration` | pass, 8.3s: контейнер `echo`, отмена `sleep` с очисткой, чужие метки, protected, повтор токена, отзыв, откат пяти миграций |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm run test` | pass, 7 файлов, 13 тестов |
| `npm run build` | pass |
| Playwright `e2e/runner.spec.ts` | pass: токен, команды установки, отзыв, светлая и тёмная темы, RU, 1366 |

Скриншоты: `artifacts/screenshots/phase-05/runner-light-1440.png`, `runner-dark-1440.png`, `runner-dark-ru-1366.png`.

## Миграции

`00005_runner_agent` добавляет регистрацию, пульс, protected и поля исполнения. Один `down` снимает их и оставляет очередь. Phase схемы остаётся `00`.

## Риски

- Логи выполнения не сохраняются.
- Checkout SHA реализован для http(s), но приёмочный контейнерный прогон шёл без репозитория.
- Образ `golang` для сборки раннера не используется: Dockerfile копирует уже собранный бинарник.
- `go test -race` здесь недоступен.

## 06 — реализовано

- Куски журнала с номером и смещением. Повтор тех же байтов подтверждается, другие байты того же номера отклоняются. Пропуск номера возвращается как разрыв.
- Катушка одной попытки ограничена 8 МиБ. Чтение требует область проекта; чужой пользователь получает 404.
- SSE продолжает журнал с последнего номера, поэтому повторное подключение не дописывает уже показанный кусок.
- Просмотр рисует текст. ANSI оставляет только цвет и жирность. Поиск, сворачивание, следование и скачивание работают с этим текстом. Граф обновляется, пока запуск не завершён.

## Проверки фазы 06

Команды запускались 2026-12-02 на Windows.

| Команда | Результат |
|---|---|
| `go test ./...` | pass |
| `go vet ./...` | pass, замечаний нет |
| `go test -race ./...` | не запускался: `-race` требует cgo |
| `go test -tags=integration -count=1 ./tests/integration -run TestLogs\|TestMigration` | pass, 2.0s: дедупликация, разрыв, повтор без дубля, 100 кусков по 32 КиБ, чужой доступ 404, откат шести миграций |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm run test` | pass, 8 файлов, 15 тестов, включая XSS как текст |
| `npm run build` | pass |
| Playwright `e2e/logs.spec.ts` | pass: текст `<script>` остаётся текстом, разрыв виден, светлая и тёмная темы, RU, 1366 |

Скриншоты: `artifacts/screenshots/phase-06/logs-light-1440.png`, `logs-dark-1440.png`, `logs-dark-ru-1366.png`.

## Миграции

`00006_log_chunks` хранит куски. Один `down` удаляет их и оставляет попытки. Phase схемы остаётся `00`.

## Риски

- Катушка лежит в PostgreSQL, отдельного хранилища нет.
- Поток SSE держится около 25 секунд, затем клиент видит остановку и может обновить страницу.
- `go test -race` здесь недоступен.

## 07 — реализовано

- Подключение Gitea или Forgejo хранит токен и секрет вебхука в AES-GCM. Ключ задаётся `AFLOW_CREDENTIAL_KEY` и не попадает в базу. Секрет показывается один раз.
- Два подключения могут импортировать репозитории с одинаковым именем. Проект связан с одним репозиторием.
- Адрес проверяется при соединении. Метаданные и link-local отклоняются. HTTP и частные адреса разрешены только из `AFLOW_GIT_ALLOWLIST`.
- Вебхук сверяет HMAC сырого тела. Повтор той же доставки не создаёт второй запуск. Запуск хранит точный SHA. Отключение удаляет токен.
- Состояние запуска отправляется как статус коммита `aproximity/pipeline`. GitHub не подключён.

## Проверки фазы 07

Команды запускались 2026-12-02 на Windows.

| Команда | Результат |
|---|---|
| `go test ./...` | pass |
| `go vet ./...` | pass, замечаний нет |
| `go test -race ./...` | не запускался: `-race` требует cgo |
| `go test -tags=integration -count=1 ./tests/integration -run TestGit\|TestMigration` | pass, 1.2s: изоляция имён, один запуск на доставку, чужая подпись 401, отозванный токен, откат семи миграций |
| `go test -tags=integration -count=1 ./tests/integration -run TestGitTalksToLocalGiteaAndForgejo` | pass, 16.2s: локальные контейнеры Gitea 1.22 и Forgejo 7, токен, репозиторий, статус коммита |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm run test` | pass, 8 файлов, 15 тестов |
| `npm run build` | pass |
| Playwright `e2e/git.spec.ts` | pass: пустой список, тёмная тема, RU, поле токена скрыто |

Скриншоты: `artifacts/screenshots/phase-07/git-light-1440.png`, `git-dark-1440.png`, `git-dark-ru-1366.png`.

## Миграции

`00007_git` хранит подключения, учётные данные, репозитории и доставки. Один `down` удаляет их и оставляет запуски. Phase схемы остаётся `00`.

## Риски

- Неудачная отправка статуса коммита не останавливает пайплайн и не повторяется.
- OpenAPI не дополнен путями Git.
- `go test -race` здесь недоступен.

## Интерфейс

Оболочка и страница запуска переведены на эталонные изображения из `references/`. Старые wireframes не используются как визуальный эталон. API и действия не менялись.

- Постоянная оболочка: группы Workspace, CI/CD, Infrastructure, Administration. Недоступные разделы отключены с подсказкой «В разработке» и не открывают пустые страницы. Поиска и уведомлений нет: для них нет API.
- Страница запуска: стадии в порядке зависимостей из `needs`, связи только по этим зависимостям, вкладки Overview / Jobs / Logs, Artifacts отключена. Отмена, ручной запуск и повтор используют те же вызовы. Имя проекта берётся из списка проектов. SHA, ветка и автор не показываются: их нет в ответе запуска.
- Списки запусков и раннеров используют общие поверхности и статусы. Текст про отсутствие логов и контейнеров убран: эти возможности уже есть.

Проверки после переноса, 2026-12-02, Windows:

| Команда | Результат |
|---|---|
| `npm run typecheck` | pass, внутри `npm run build` |
| `npm run lint` | pass |
| `npm run test` | pass, 8 файлов, 15 тестов |
| `npm run build` | pass |
| Playwright `e2e/redesign.spec.ts` | pass, 1.5s: реальный запуск, светлая и тёмная темы, RU |

Скриншоты 1440×900: `artifacts/screenshots/redesign/pipeline-light-1440.png`, `pipeline-dark-1440.png`, `pipeline-dark-ru-1440.png`, `pipelines-light-1440.png`, `pipelines-dark-1440.png`, `runners-light-1440.png`, `runners-dark-1440.png`, `overview-light-1440.png`, `overview-dark-1440.png`, `projects-dark-1440.png`, `configuration-dark-1440.png`, `integrations-dark-1440.png`.

Ограничение: длительность отдельной задачи не показывается, потому что API попытки не отдаёт её время. Ручной запуск на карточке остаётся недоступен, пока задача не перешла в `manual`.

## Дальше

Фаза 08: сквозной MVP. GitHub App в неё не входит.

| Фаза | Статус | Проверки |
|---|---|---|
| 00 | done | см. таблицу фазы 00 |
| 01 | done | см. таблицу фазы 01 |
| 02 | done | см. таблицу фазы 02 |
| 03 | done | см. таблицу фазы 03 |
| 04 | done | см. таблицу фазы 04 |
| 05 | done | см. таблицу фазы 05 |
| 06 | done | см. таблицу фазы 06 |
| 07 | done | см. таблицу фазы 07 |
| 08 | planned | не запускались |
| 09 | planned | не запускались |
| 10 | planned | не запускались |
| 11 | planned | не запускались |
