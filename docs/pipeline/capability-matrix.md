# Матрица сценариев

Источники лежат в [sources](sources). Это рабочие файлы, не эталон синтаксиса Flow. Скрипты, на которые они ссылаются и которых в материалах нет, остаются внешними: `scripts/ci-remote-deploy.sh`, `scripts/remote-deploy.sh`, `ci/sync-github.sh`, `ci/woodpecker-select.sh`, `ci/woodpecker-prepare.sh`, `ci/build-landing.sh`, `ci/docker-push-tags.sh`, `ci/make-latest-json.py`, `ci/publish-client.sh`. Их внутреннее поведение не додумывалось.

| Исходный сценарий | Назначение | Сейчас в Flow | Что нужно | Синтаксис этой сборки | Проверка |
|---|---|---|---|---|---|
| GitLab `workflow.rules` только web/api/trigger/pipeline | Не стартовать от push и mirror | Версия 1 стартует от каждого push | Запрет автоматического старта | `version: 2` и `on.manual: true` без push/tag/schedule | `AdmitWebhook` → `manual_only`; доставка webhook без запуска |
| GitLab `rules: when: manual` на build и deploy | Каждую задачу нажимают отдельно | `when: manual` в версии 1 | Ручная задача не занимает раннер | `manual: true` | План ставит `manual`; движок не выдаёт её до нажатия |
| `IMAGE_TAG`, `PUSH_LATEST` | Параметры запуска | Не было inputs | Типы и один план на значения | `inputs.image_tag`, `inputs.push_latest` со значениями `1`/`0` | Компиляция `examples/dispatch/pipeline.yml`; булево не подставляется как `1`, потому что скрипт сравнивает с `1` |
| Test и production | Два контура образов и выкладки | Не было | Условие до очереди | `if: inputs.environment == "test"` | При default `test` задачи production получают `skip` |
| `needs.optional` у deploy | Выложить уже собранный тег | Зависимость всегда обязательна | Optional не прячет падение | `needs: [{job: build-test, optional: true}]` и `inputs.build: false` | Пропущенный build не остаётся ребром; упавший build остаётся |
| Семь образов в `ci-build-push.sh` | api, web, media, admin, bot-portal, scaler, agent | Один shell | Не дробить скрипт, который всегда собирает все семь | Одна задача вызывает `./scripts/ci-build-push.sh` | Список образов в комментарии файла и в этом ряду; отдельного выбора в скрипте нет |
| `VITE_*`, PyPI index, `JFROG_HOST_IP` | Аргументы сборки и частный DNS | Переменные проекта | Явный env, не вставка в shell | `env` с `${{ inputs.* }}` | Тест `expression_in_script`; значение остаётся в env |
| `PIP` netrc и `docker login` | Секрет registry | Защищённые переменные проекта | Не класть секрет в YAML | Ключ `secrets` отклонён. Токен — защищённая переменная на защищённом запуске | `unsupported` на `secrets` |
| BuildKit `--secret`, `--cache-from`, `--add-host` | Секрет сборки, кэш registry, hosts | Сокет есть только у доверенного раннера | Скрипт вызывает docker сам | Защищённый раннер с `trusted-docker`, `AFLOW_TRUSTED_DOCKER=true`, `deploy/runner/compose.trusted.yaml` | Метка `docker-socket` сокет не выдаёт. Pull request его не получает. Сборка с сокетом на рабочем хосте не запускалась |
| `docker image prune -af` и `builder prune -af` | Очистка диска DinD | Нет | Не копировать глобальную очистку | В примере Dispatch этой команды нет | Просмотр `examples/dispatch/pipeline.yml` |
| `environment: test/images`, `production` | Окружение GitLab | Запись окружения в проекте | Не создавать защиту из YAML | Ключ `environment` называет существующую запись. Тип окружения защиту не включает | Сервер разрешает имя в id. Неизвестное имя завершает задачу |
| `interruptible: true` на весь файл, включая prod | Отмена устаревшего запуска | Нет | Не отменять prod автоматически | Ключ не перенесён | Нет в примере |
| dotenv `build.env` | Передать тег в deploy | Раннер забирает объявленный файл и читает `KEY=VALUE` | Не исполнять файл как shell | `artifacts.paths: [build.env]` и `dotenv: [build.env]` | Пример Dispatch; `export` и `AFLOW_*` отклоняются |
| SSH deploy | Выкладка на хост | Сеть `bridge`, ключ из защищённой переменной | Явный вызов внешнего скрипта | `./scripts/ci-remote-deploy.sh` | Скрипт внешний; контейнер до него доходит по сети |
| Woodpecker `when: event: manual` | Не собирать клиенты от mirror | Как GitLab push | Manual-only | `on.manual: true` | `examples/cloudyconnect/release.yml` |
| `clone` с GitHub через `ci/sync-github.sh` | Авторитетный источник | Checkout сохранённого SHA, если он передан в запуск | Не подменять SHA серединой пайплайна | Задача `sync-github` вызывает внешний скрипт. SHA запуска фиксируется до задач | Скрипт внешний; поведение fetch не описано заново |
| `BUILD_*` / `woodpecker-select.sh` | Выбор компонентов | Не было | Явный список, не магическое `all` | `inputs.components` со всеми именами в `default` | `default: all` отклоняется |
| server, landing, portal, admin, mail | Образы сервисов | Shell | Отдельные задачи | `sh ci/woodpecker-run.sh <имя>` | Компиляция графа |
| xwin, linux, windows, android | Тулчейн и клиенты на много часов | Timeout до 24h | Порядок публикации latest | `timeout: 8h`; windows нуждается в linux и xwin; пропущенный клиент не блокирует следующий | Проверка needs в тесте; 8 часов = 28800 секунд |
| publish после клиентов | Общий манифест | Нет блокировок | Последовательность через needs | `publish-client` ждёт prepare и запущенных клиентов | Optional только для пропущенных |
| Повтор `apk add` в скрипте | Временная ошибка индекса Alpine | Нет автоматического retry | Не повторять неизвестный побочный эффект | `retry` отклонён. Повтор остаётся внутри внешнего скрипта | `unsupported` |
| Docker socket | Сборка на доверенном хосте | Контейнер без сокета | YAML не повышает доверие | Сокет в пример не записан | Раннер не получает mount из файла |
| `--build-arg` паролей keystore | Секрет в истории образа | Запрещено передавать секрет аргументом | Не копировать | В YAML Flow этих аргументов нет. Внешний `client-android` их ещё содержит | Строка матрицы, не исполнение |
| `.woodpecker.env` через `.` | Передача версии | Общее workspace задач нет | Не исполнять dotenv как shell | Файл не импортируется. Это разрыв: prepare и следующие задачи не делят диск | Комментарий в `release.yml` |
| OpenTofu / Ansible | План и применение | Произвольный `run` | Без отдельных ключевых слов | `examples/infrastructure/opentofu.yml`, `ansible.yml`, ручной apply | `flow lint`; сеть задачи выключена, apply этой сборкой не выполняется |

Приёмка `flow lint` для пяти примеров есть в `TestVersion2Examples`. Это проверка плана, не прогон Docker.
