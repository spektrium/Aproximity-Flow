# Aproximity Flow

Самостоятельная CI/CD платформа. Сервер на Go принимает документы пайплайнов, ставит задачи в очередь и отдаёт их отдельному раннеру. Раннер выполняет задачу в контейнере Docker. Интерфейс — Vue 3, данные — PostgreSQL.

Начните с [документации Flow](docs/index.md). В ней есть первый запуск, рецепты пайплайнов, установка и эксплуатация. [Развёртывание отдельного портала](docs/portal/hosting.md)


Подготовка 0.3.1 · [аудит и статус выпуска](docs/audit/release-0.3.1-readiness.md) · [сценарии приёмки](acceptance/README.md) · [обновление](docs/upgrades/server.md)

## Как это выглядит

Снимки актуальной сборки в Chromium, 1440×900. Дашборд, граф и журналы используют данные локальных запусков Docker. Остальные экраны собраны в [галерее тестового релиза](artifacts/screenshots/test-release/).

![Дашборд](artifacts/screenshots/test-release/dashboard-light.png)

![Граф зависимостей, список задач и лог выполнения](artifacts/screenshots/test-release/pipeline-dark.png)

![Список раннеров и мастер регистрации](artifacts/screenshots/test-release/runner-registration-dark.png)

[Список запусков](artifacts/screenshots/test-release/pipelines-light.png) · [Раннеры](artifacts/screenshots/test-release/runners-light.png) · [Git-подключения](artifacts/screenshots/test-release/git-connections-light.png) · [Импорт проекта](artifacts/screenshots/test-release/git-import-light.png) · [Дистрибуция](artifacts/screenshots/test-release/distribution-light.png) · [Настройки проекта](artifacts/screenshots/test-release/settings-light.png) · [Артефакты](artifacts/screenshots/test-release/artifacts-light.png)

[Дашборд на 390 px, русский интерфейс](artifacts/screenshots/test-release/dashboard-light-ru-390.png) · [Мастер раннера на 320 px](artifacts/screenshots/test-release/runner-wizard-dark-en-320.png)

Скриншоты обновлённых экранов `0.2.0` сняты с реального пайплайна v3. [Документы и запуски](artifacts/screenshots/v0.2.0-audit/pipelines-light.png) · [Окно запуска](artifacts/screenshots/v0.2.0-audit/launch-light.png) · [Окно запуска на 320 px](artifacts/screenshots/v0.2.0-audit/launch-dark-320.png) · [Модули](artifacts/screenshots/v0.2.0-audit/modules-light.png) · [Выполненный пайплайн](artifacts/screenshots/v0.2.0-audit/pipeline-v3-dark.png)

## Что уже работает

- Локальный вход, организации, проекты и роли. Сессия в cookie `aflow_session`, изменения требуют заголовок `X-CSRF-Token`.
- Светлая и тёмная темы, русский и английский интерфейс.
- Строгий документ пайплайна версии 1: стадии, зависимости, ручные задачи, матрица и включение снимка по digest. Синтаксис — в [docs/pipeline.md](docs/pipeline.md). Пример — [`examples/pipeline.yaml`](examples/pipeline.yaml).
- Документ версии 2: ручной запуск без старта от push, типизированные inputs, условия, матрица, dotenv и `flow lint`. Спецификация — в [docs/pipeline/specification.md](docs/pipeline/specification.md). Примеры Dispatch, CloudyConnect, OpenTofu и Ansible описывают реальные команды.
- Документ версии 3 добавляет хуки, выходы шагов, встроенные модули и SSH-контекст. Для выполнения нужен раннер с ABI модулей 1. Версии 1 и 2 поддерживаются прежним протоколом. [Спецификация v3](docs/pipeline/v3/specification.md) · [Примеры](examples/v3/)
- Очередь запусков, отмена, повтор упавшей задачи, ручной запуск и расписание из `on.schedule`. Пропущенная минута не догоняется. Inputs одного запуска не заменяют сохранённую конфигурацию. Проект может хранить несколько документов. Кнопка запуска открывает окно: документ, ветка или тег, inputs и решение о доверии. Пустой ref не делает запуск защищённым.
- Раннер: одноразовая регистрация, аренда задачи, журнал кусками. По умолчанию у задачи есть сеть. `AFLOW_JOB_NETWORK=none` возвращает контейнер без сети. Сокет Docker в задачу не попадает из обычной установки. Его даёт только доверенный раннер: защищённая регистрация с меткой `trusted-docker`, `AFLOW_TRUSTED_DOCKER=true` и путь в `AFLOW_DOCKER_SOCKET`. Метка `docker-socket` в YAML — заявка, не разрешение. Pull request сокет не получает. Хост целиком не монтируется.
- Forgejo, Gitea и GitHub: несколько подключений, зашифрованный токен и импорт по внешнему id. Вебхук запускает каждый подходящий документ на точном SHA. Повтор доставки не создаёт дубликатов. Токен подключения используется отдельным контейнером checkout.
- Переменные проекта. Защищённый секрет уходит только в защищённый запуск на защищённом раннере и в журнале заменяется на `***`. Сервер сам решает защиту: активная интеграция, сохранённый адрес, SHA, который подтвердил Git, и ref из списка владельца или администратора. Ручной запуск с `refs/heads/main` защищён только если этот ref в списке, SHA получен от Git, а запускает администратор. Расписание защищено, когда в нём указан такой ref и его сохранил администратор, который всё ещё имеет это право. Pull request секрет не получает. [Управление переменными и секретами](docs/variables.md)
- Артефакты и кэш в каталоге проекта. Чужой проект их не читает. Путь с `..` и небезопасный zip отклоняются. После успешной задачи раннер сам забирает объявленные пути и кладёт их в рабочий каталог задач, которые от них зависят. `dotenv` читает `KEY=VALUE` и не исполняет файл как shell. `AFLOW_STORAGE_BACKEND=s3` пишет новые объекты в бакет через сервер. Раннер постоянный ключ бакета не получает.
- Управляемый Terraform/OpenTofu state с шифрованием, историей, блокировками и временными CLI credentials. Задание v3 может получить доступ к state через `state.name`. [Настройка состояния](docs/infrastructure-state.md)
- Unified Storage v3 поддерживает приватную передачу между заданиями, подтверждение конкретного Terraform/OpenTofu плана и постоянные версионируемые файлы проекта. Эти сценарии используют Module ABI 3. [Хранилище и примеры](docs/unified-storage.md)
- Окружения проекта, согласование перед выполнением, история развёртывания и блокировка окружения. Имя в YAML — заявка. Сервер хранит защиту отдельно от типа окружения. Пример — [`examples/v3/deploy-production.yaml`](examples/v3/deploy-production.yaml). [Развёртывание](docs/deployment.md).

Пункты меню «В разработке» не ведут на пустые готовые страницы. Прямой адрес такой возможности объясняет, что её нет в сборке.

## Чего в этой сборке нет

- OAuth, GitHub App и SSH deploy key. SSH URL можно сохранить, исполнитель его не клонирует.
- Отдельные экраны очереди, аудита и аналитики. [Матрица возможностей](docs/pipeline/capability-matrix.md)

Для установки и миграций сверяйте версию контракта и [состояние проверок](STATUS.md).
- Отдельные экраны очереди, аудита и аналитики.
- Свой CA и HTTP-прокси внутри контейнера задачи. Раннер проверяет TLS до сервера. Проверка сертификата не отключается.

Состояние проверок и ограничения выпуска описаны отдельно. [STATUS.md](STATUS.md)

## Требования

- Go 1.27.4 и Node.js 24, если сервер и клиент собираются из исходников.
- Docker, если сервер поднимается Compose или раннер выполняет задачи.
- PostgreSQL 18. Образ в Compose — `postgres:18.7`.

Пароль `flow` и `sslmode=disable` в Compose только для локальной базы. В `AFLOW_ENV=production` адрес базы принимает только `sslmode=require`, `verify-ca` или `verify-full`.

## Установка сервера без исходников

На машине, где уже есть опубликованный образ, заполните `.env` по образцу и подготовьте сертификат и ключ PostgreSQL. [Настройка TLS для PostgreSQL](docs/installation/server-docker.md)

```sh
cd deploy/server
cp .env.example .env
chmod 0600 .env
docker compose pull
docker compose up -d
```

Сервер по умолчанию доступен на `127.0.0.1:8080`. Compose включает TLS для PostgreSQL и оставляет его порт во внутренней сети. Для внешней базы с TLS используйте `compose.external-db.yaml`. Для локальной базы без TLS предусмотрен отдельный development Compose. [Установка сервера](docs/installation/server-docker.md)

Сервер и раннер можно установить из скачанных Compose-архивов, а раннер также из APT или DEB. [Развёртывание без исходников](docs/ci/bootstrap-deployment.md)

## Выпуск через Woodpecker и JFrog

Woodpecker независимо собирает Flow, прогоняет проверки и публикует контейнеры, DEB-пакеты и подписанные deployment bundles. Обычный push и PR проходят check. Ручной выпуск публикуется в `testing`, защищённый тег `vX.Y.Z` — в `stable`. [Подключение Woodpecker](docs/ci/woodpecker.md) · [Настройка JFrog](docs/ci/jfrog-setup.md) · [Порядок выпуска](docs/ci/release-process.md)

Для разработки доступны [локальные команды сборки](docs/development/local-build.md). Результаты приёмки записаны в [STATUS.md](STATUS.md).

## Установка для разработки

Из корня репозитория:

```text
docker compose -f deploy/development/compose.yaml up --build
```

Прежний файл `deployments/compose/compose.yaml` тоже собирает сервер из исходников. Локальный адрес сервера — `http://127.0.0.1:8080`. Этот Compose публикует порты 8080 и 5432 на интерфейсах хоста, включает тестовые учётные данные и сам применяет миграции. Держите эту установку в тестовой сети. Для развёртывания с HTTPS, отдельной базой и резервными копиями используйте [инструкцию по развёртыванию](docs/operations/server-deployment.md).

Этот Compose не задаёт ключ шифрования и список Git-хостов. Без них вход и пайплайны работают, а сохранение Git-токена и защищённого секрета — нет. Для Git и секретов задайте переменные из раздела ниже в окружении Compose или в файле `.env`.

Compose хранит артефакты и кэш в томе `flow-artifacts`, смонтированном в `/app/data/artifacts`.

## Установка из исходников

Поднять только базу:

```text
docker compose -f deployments/compose/compose.yaml up postgres
```

Собрать клиент и сервер:

```text
cd web
npm ci
npm run build
cd ..
go build -o bin/aproximity-server.exe ./cmd/server
go build -o bin/aproximity-runner.exe ./cmd/runner
```

На Linux и macOS уберите суффикс `.exe`. Запуск сервера из корня, с уже собранным `web/dist`:

```text
set AFLOW_DATABASE_URL=postgres://flow:flow@127.0.0.1:5432/flow?sslmode=disable
set AFLOW_AUTO_MIGRATE=true
set AFLOW_WEB_DIR=web/dist
set AFLOW_BOOTSTRAP_TOKEN=local-bootstrap-token
bin\aproximity-server.exe
```

В PowerShell те же значения задаются через `$env:AFLOW_DATABASE_URL = '...'`. Образец имён без секретов — [`.env.example`](.env.example). Файл `.env` в репозиторий не входит.

Миграции отдельно:

```text
aproximity-server migrate up
aproximity-server migrate status
aproximity-server migrate down --yes
```

`down` откатывает ровно одну миграцию и требует `--yes`.

## Настройка

Все имена имеют префикс `AFLOW_`. Пустое значение заменяется значением по умолчанию.

| Переменная | По умолчанию | Зачем |
|---|---|---|
| `AFLOW_HTTP_ADDR` | `:8080` | Адрес HTTP |
| `AFLOW_DATABASE_URL` | обязательна | Адрес PostgreSQL. В ошибках пароль из него убирается |
| `AFLOW_AUTO_MIGRATE` | `false` | В Compose включено. Применяет миграции при старте |
| `AFLOW_ENV` | `development` | `production` включает HSTS и запрещает `sslmode=disable` |
| `AFLOW_WEB_DIR` | пусто | Каталог собранного клиента. В Compose это `/app/web` |
| `AFLOW_BOOTSTRAP_TOKEN` | пусто | Пустое значение оставляет `POST /api/v1/auth/bootstrap` ответом 404 |
| `AFLOW_CREDENTIAL_KEY` | пусто | Стандартный base64 ровно 32 байт. Нужен для Git-токена и защищённого секрета. В базу не пишется |
| `AFLOW_GIT_ALLOWLIST` | пусто | Хосты через запятую, которым разрешены HTTP и частный адрес |
| `AFLOW_PUBLIC_URL` | пусто | Внешний адрес для ссылок Git и подсказки мастера раннера |
| `AFLOW_RUNNER_ALLOW_HTTP` | `false` | Разрешить HTTP для раннеров. Локальный Compose задаёт `true` |
| `AFLOW_TRUSTED_PROXIES` | пусто | CIDR непосредственных reverse proxy, которым доверяет runner gateway |
| `AFLOW_RUNNER_MAINTENANCE` | `false` | При запуске блокирует новые назначения и переводит readiness в unavailable |
| `AFLOW_RUNNER_HEARTBEAT_INTERVAL`, `AFLOW_RUNNER_HEARTBEAT_TTL`, `AFLOW_RUNNER_LEASE_TTL` | `10s`, `45s`, `120s` | Серверные интервалы heartbeat, offline и lease |
| `AFLOW_ARTIFACT_DIR` | `data/artifacts` | Каталог байтов артефактов и кэша, режим `0700` |
| `AFLOW_LOG_LEVEL` | `info` | Уровень журнала сервера |
| `AFLOW_SESSION_TTL` | `12h` | Срок обычной сессии |
| `AFLOW_REMEMBER_TTL` | `336h` | Срок сессии с «запомнить меня» |

Ключ на 32 байта можно получить так: `openssl rand -base64 32`. В репозиторий его не кладите.

Восстановление пароля печатает новый пароль один раз и отзывает сессии этого пользователя:

```text
aproximity-server recover --username NAME --yes
```

## Первый вход

1. Откройте `http://127.0.0.1:8080`. Пока администратора нет, сервер предложит первичную настройку.
2. Введите токен из `AFLOW_BOOTSTRAP_TOKEN`, имя пользователя и пароль. Повторный вызов после этого закрыт.
3. Создайте организацию и проект. Участник другой организации этот проект не видит. Администратор платформы эту границу не обходит.

Язык EN/RU и светлая, тёмная или системная тема доступны в меню аватара. После входа открывается обзор выбранной рабочей области. Диагностика доступна по адресу `/system`.

## Как прогнать пайплайн

1. Откройте проект и экран **Configuration**. Вставьте документ, например [`examples/pipeline.yaml`](examples/pipeline.yaml). **Validate** проверяет его и ничего не ставит в очередь. **Save** сохраняет неизменяемый снимок.
2. Откройте **Pipelines**, выберите проект и нажмите **Run**. Для Git-документа укажите ветку или тег и нажмите **Resolve**. Если ref изменился после предпросмотра, Flow попросит проверить новый коммит перед запуском. Защищённые секреты доступны проверенному запуску на защищённом раннере. Для этого задайте `protected_refs`.
3. После запуска откроется его страница. Порядок стадий берётся из снимка, а связи на графе строятся по `needs`. Журнал выбранной задачи обновляется во время выполнения.
4. **Re-run pipeline** создаёт новый запуск из исходного снимка завершённого пайплайна. **Cancel** останавливает ещё не начатые задачи и просит остановку уже выполняемых. **Retry** снова ставит в очередь только выбранную упавшую, отменённую или неизвестную задачу. Кнопка ручного запуска на карточке работает, когда задача уже в состоянии `manual`.

Без онлайн-раннера запуск остаётся в очереди. Раннер забирает задачу сам.

Раннер протокола 2 запускает указанный в документе образ в сети `bridge`, снимает capabilities и включает `no-new-privileges`. Обычные лимиты — 2 CPU, 1 ГиБ и 512 процессов. `/workspace` выделяется отдельной попытке. Checkout использует отдельный контейнер `alpine:3.22`, доступ до Git и точный SHA из 40 шестнадцатеричных символов. Сеть и лимиты меняет оператор раннера. [Конфигурация раннера](docs/runners/configuration.md)

Проверить YAML локально из корня репозитория можно командой `go run ./cmd/flow lint examples/v3/module-outputs.yaml`. `flow compile <файл>` печатает план. Справочник связывает спецификации версий 1, 2 и 3 с примерами. [Справочник пайплайнов](docs/pipeline.md)

## Раннер

На странице **Runners** откройте **New runner**. Укажите имя, метки, scope и адрес сервера. Мастер выдаёт одноразовый токен на 15 минут, показывает команды установки и проверяет первый heartbeat.

```sh
aproximity-runner enroll --server https://ci.example.com --token-stdin --config runner.json
aproximity-runner run --config runner.json
aproximity-runner doctor --config runner.json --json
```

Передайте токен через stdin и закройте ввод. CLI сохраняет `runner.json` с правами `0600`. Для локального HTTP установите `AFLOW_RUNNER_ALLOW_HTTP=true` на сервере и передайте `--allow-insecure-http` при регистрации. Для собственной CA задайте `--ca-file`. Для рабочего раннера держите один и тот же приватный `--data-dir` при регистрации, запуске, диагностике и обновлении.

Раннеру нужен Docker. Production-файл [`deploy/runner/compose.yaml`](deploy/runner/compose.yaml) берёт готовый образ из `AFLOW_RUNNER_IMAGE`. Токен в этот файл не записывается: регистрация — отдельная команда `compose run`. Перезапуск использует том `runner-config` и новую identity не создаёт.

```sh
docker compose -f deploy/runner/compose.yaml up -d
```

Сборка из исходников — `deploy/runner/compose.dev.yaml`. Сокет хоста есть у процесса раннера. В задачу он попадает только через `compose.trusted.yaml` и грант сервера. Пакет Debian ставит `/usr/bin/aproximity-runner` и не регистрирует службу до появления `/etc/aflow/runner.json`.

См. [APT](docs/installation/runner-apt.md), [Docker](docs/installation/runner-docker.md), [регистрацию](docs/installation/runner-registration.md), [конфигурацию](docs/runners/configuration.md), [обновление](docs/upgrades/runner.md) и [HTTPS и proxy](docs/operations/reverse-proxy.md).

## Как проверить связь с Git

Нужны `AFLOW_CREDENTIAL_KEY`, а для локального HTTP или частного адреса ещё и `AFLOW_GIT_ALLOWLIST`. Для ссылки на запуск в статусе коммита задайте `AFLOW_PUBLIC_URL`, например `http://127.0.0.1:8080`.

1. Войдите как владелец или администратор организации.
2. Откройте **Git** и создайте подключение. Укажите корневой URL Gitea или Forgejo либо API URL GitHub, например `https://api.github.com`. URL должен быть без пользователя, пароля, query и fragment.
3. **Test** проверяет токен и ничего не сохраняет. **Save** сохраняет токен в зашифрованном виде.
4. Импортируйте репозиторий в проект. Flow ищет файл пайплайна и регистрирует вебхук, когда настроен `AFLOW_PUBLIC_URL` и у токена хватает прав. Статус регистрации виден в карточке подключения.
5. Сделайте push в ветку, разрешённую документом. Сервер сверяет подпись доставки и ставит запуск каждого подходящего документа на точный SHA. Повтор доставки, удаление ref и push в документ с одними ручными триггерами не создают запуск. Защита зависит от `protected_refs` и подтверждённого источника.
6. Проверьте доставку в Flow и статус `aproximity/pipeline` у коммита. При ручной настройке вебхука используйте выданный один раз секрет подключения. [Настройка Git и вебхуков](docs/integrations/git.md)

Отключение подключения удаляет токен. После этого проверка этого подключения отвечает отказом. Одинаковые имена репозиториев на разных подключениях не смешиваются. Адрес metadata и переход на другой хост отклоняются.

Локальная проверка в интеграционных тестах использует `gitea/gitea:1.22` и `codeberg.org/forgejo/forgejo:7`.

## Переменные и секреты

В меню проекта откройте **Пайплайны проекта → Переменные** или **Секреты**. Имена чувствительны к регистру и соответствуют `^[A-Za-z_][A-Za-z0-9_]{0,63}$`. Префикс `AFLOW_` зарезервирован. В проекте может храниться до 50 записей обоих видов.

Обычное значение хранится текстом и доступно задачам проекта. Секреты шифруются и выдаются проверенным запускам в виде значения окружения или файла. Политика по умолчанию требует защищённые ref и раннер. Лабораторные секреты можно разрешить обычным веткам и раннерам. Для новых способов выдачи обновите раннер. [Политики, форматы и примеры](docs/variables.md)

## Артефакты

В документе задача перечисляет относительные пути. Раннер передаёт до 128 МиБ на файл. Сервер по умолчанию принимает до 128 МиБ на поток и хранит до 1 ГиБ на проект. `AFLOW_ARTIFACT_MAX_BYTES` и `AFLOW_ARTIFACT_QUOTA` настраивают серверные лимиты, срок хранения по умолчанию 14 дней. Скачивание доступно тому, кто видит проект. Удаление требует право записи и подтверждение. Зависимая задача получает файлы последней успешной попытки производителя в том же запуске.

Кэш — отдельный объект проекта, не ключ YAML. То же имя в другом проекте — другой объект.

Экран — `/artifacts`.

## Проверки

Нужна переменная `AFLOW_TEST_DATABASE_URL`. Тест создаёт временную базу и удаляет её. Общую базу Compose он не откатывает.

```text
go test ./...
go vet ./...
go test -tags=integration ./tests/integration
```

Интеграции используют Docker и сетевой доступ к образам и пакетам Alpine. Если контейнеры не видят адрес шлюза `bridge`, задайте `AFLOW_TEST_DOCKER_HOST` как IPv4 тестового хоста, доступный из контейнеров. Это настройка тестовых HTTP-фикстур.

Клиент:

```text
cd web
npm ci
npm run typecheck
npm run lint
npm run test
npm run build
```

Для Playwright запустите сервер с production-сборкой UI и отдельной чистой тестовой базой. Запуск из `web/` выглядит так: `AFLOW_E2E_BASE_URL=http://127.0.0.1:8080 npx playwright test`. Переменная `AFLOW_E2E_CHROMIUM_PATH` указывает системный Chromium при необходимости.

Те же цели собраны в `Makefile`: `make check`, `make integration`, `make compose-up`.

`go test -race` требует cgo. Без компилятора C эта проверка не запускается.

## Разработка

Контракты и решения: [docs/architecture.md](docs/architecture.md), [docs/execution.md](docs/execution.md), [docs/security.md](docs/security.md), [docs/adr/](docs/adr/). Правила для агентов — [AGENTS.md](AGENTS.md). Следующие задания — [prompts/10-deployments.md](prompts/10-deployments.md) и [prompts/11-hardening.md](prompts/11-hardening.md).

Preview дизайн-системы собирается отдельно и в образ сервера не входит:

```text
cd web
npm run build:preview
npm run preview:serve
```

Он открывается на `http://127.0.0.1:4174/preview.html` и меняет только пример в памяти браузера.
