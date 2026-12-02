# Aproximity Flow — комплект разработки
Рабочее название, можно заменить. Самостоятельная CI/CD платформа, не форк и не совместимый клон. Этот репозиторий — архитектурный каркас и задания, не готовый сервер.

## Старт
1. Распакуйте архив в новый Git-репозиторий. Старый форк сохраните отдельно.
2. Передайте агенту `AGENTS.md`, `docs/architecture.md`, `docs/execution.md`, `docs/design/ui-contract.md`, `docs/design/screens.md` и `prompts/00-bootstrap.md`.
3. Выполняйте задания из `prompts/` по порядку, отдельными сессиями. После каждого этапа проверяйте acceptance criteria, коммитьте результат и обновляйте STATUS.md.
4. Не запускайте все задания одновременно. Независимые UI-компоненты можно разрабатывать параллельно после фиксации контрактов.
5. Откройте `docs/design/references/` — четыре исходных концепта. `docs/design/wireframes/` — дополнительные точные схемы экранов, не скриншоты работающего приложения.

MVP: локальный вход → Forgejo/Gitea → регистрация Docker runner → push → DAG → живые логи → manual/retry/cancel. PostgreSQL, Go, Vue 3. GitHub следующим этапом. Все будущие разделы в изолированном preview; production показывает только реализованные функции.

Никаких готовых бинарников, зависимостей или проверенного runtime в этом комплекте нет. Примеры YAML и API являются проектными контрактами. Версии библиотек выбирает агент после проверки совместимости и фиксирует lockfiles.

## Фаза 00 — локальный запуск

Нужны Go 1.27.4, Node.js 24 и Docker. Пароль в Compose и `.env.example` только для локальной базы. В production `AFLOW_DATABASE_URL` обязан использовать `sslmode=require`, `verify-ca` или `verify-full`.

```text
docker compose -f deployments/compose/compose.yaml up --build
```

Сервер слушает `:8080`. Compose включает `AFLOW_AUTO_MIGRATE=true` и применяет миграции. Проверки: `GET /healthz`, `GET /readyz`. Каталог возможностей: `GET /api/v1/features`. Контракт: `GET /api/v1/openapi.yaml`.

Без Compose, из корня репозитория:

```text
go test ./...
go vet ./...
go build -o bin/aproximity-server.exe ./cmd/server
go build -o bin/aproximity-runner.exe ./cmd/runner
bin\aproximity-runner.exe --help
```

Миграции вручную: `aproximity-server migrate up`, `migrate status`, `migrate down --yes`. `down` откатывает ровно одну миграцию.

Клиент:

```text
cd web
npm ci
npm run typecheck
npm run lint
npm run test
npm run build
```

Интеграционные тесты требуют пустую базу суперпользователя:

```text
go test -tags=integration ./tests/integration
```

Переменная `AFLOW_TEST_DATABASE_URL` указывает на служебную базу, из которой тест создаёт и удаляет временную. Runner в этой сборке печатает справку и не подключается к серверу.

## Фаза 01 — preview дизайн-системы

`npm run build` собирает только экран состояния. Каталог экранов и фикстуры собираются отдельно и не попадают в образ сервера:

```text
cd web
npm run build:preview
npm run preview:serve
```

Preview открывается на `http://127.0.0.1:4174/preview.html`. Это не продукт: действия меняют только пример в памяти браузера.

## Фаза 02 — локальный вход

`AFLOW_BOOTSTRAP_TOKEN` включает одноразовый `POST /api/v1/auth/bootstrap`. Пустое значение оставляет этот вызов 404. После создания администратора повторный вызов закрыт. Сессия — cookie `aflow_session`. Изменяющие запросы требуют `X-CSRF-Token`.

Восстановление пароля, с аудитом и без передачи пароля аргументом:

```text
aproximity-server recover --username NAME --yes
```

Команда печатает новый пароль один раз. Git в первый запуск не входит. Организации и проекты доступны только участникам; администратор платформы не обходит эту границу.

## Фаза 03 — компилятор

Проверка документа без запуска: `POST /api/v1/projects/{id}/pipeline/lint`. Сохранение снимка: `POST /api/v1/projects/{id}/pipeline`. Экран — `/configuration`.

## Фаза 04 — очередь

`POST /api/v1/projects/{id}/pipelines` ставит последний снимок в очередь. Экран — `/pipelines`. Отмена, повтор и ручной запуск меняют состояние на сервере.

## Фаза 05 — раннер

Одноразовый токен регистрации живёт 15 минут. Раннер обменивает его на учётные данные и сам подключается к серверу. Команды: `aproximity-runner enroll` и `aproximity-runner run`. Экран — `/runners`. Задача выполняется в контейнере без монтирования хоста.

## Фаза 06 — журналы

Вывод задачи хранится кусками с номером и смещением. Повтор того же куска не дублируется, пропуск номера виден в просмотре. Живое обновление идёт через SSE. Текст журнала не становится HTML. Экран запуска показывает журнал выбранной задачи.
