# Системные переменные

Сервер подставляет эти имена в каждую задачу версий 1, 2 и 3, включая hooks. Неизвестный текст — пустая строка. Boolean — `true` или `false`. Проектная переменная, секрет, input, матрица, dotenv и выход шага их не заменяют. Почта и токены в значения не входят. Решение — [ADR 0027](../adr/0027-system-ci-context.md).

| Имя | Смысл |
|---|---|
| `AFLOW_GIT_TAG` | Имя тега. Пусто, если ref не тег |
| `AFLOW_GIT_BRANCH` | Имя ветки. Из SHA не выводится |
| `AFLOW_GIT_REF` | `refs/heads/…` или `refs/tags/…`. Небезопасный ref пуст |
| `AFLOW_GIT_REF_NAME` | Имя без префикса |
| `AFLOW_GIT_REF_TYPE` | `branch`, `tag`, `commit` или `unknown` |
| `AFLOW_GIT_SHA` | Коммит. Annotated tag разыменован |
| `AFLOW_GIT_SHORT_SHA` | Первые 12 hex-символов. Не уникален |
| `AFLOW_GIT_BEFORE_SHA` | Предыдущий SHA, если он известен и не нулевой |
| `AFLOW_GIT_DEFAULT_BRANCH` | Ветка по умолчанию из проверенного payload |
| `AFLOW_GIT_REPOSITORY` | `owner/name` |
| `AFLOW_GIT_REPOSITORY_URL` | URL без userinfo, query и fragment |
| `AFLOW_GIT_PROVIDER` | `github`, `forgejo` или `gitea` |
| `AFLOW_GIT_PR_NUMBER` | Пусто. Pull request не доставляется |
| `AFLOW_GIT_PR_SOURCE_BRANCH` | Пусто |
| `AFLOW_GIT_PR_TARGET_BRANCH` | Пусто |
| `AFLOW_TRIGGER` | `push`, `tag`, `webhook`, `manual`, `schedule`, `rerun`, `rollback`, `pull_request` |
| `AFLOW_REF_PROTECTED` | Решение сервера. Неизвестное — `false` |
| `AFLOW_PROJECT_ID` | UUID проекта |
| `AFLOW_PROJECT_NAME` | Имя проекта |
| `AFLOW_PIPELINE_ID` | UUID определения. Пусто, если определения нет |
| `AFLOW_PIPELINE_NAME` | Имя из снимка |
| `AFLOW_RUN_ID` | UUID запуска |
| `AFLOW_RUN_NUMBER` | Стабильный номер запуска в проекте |
| `AFLOW_RUN_URL` | `{AFLOW_PUBLIC_URL}/pipelines/{id}` |
| `AFLOW_RUN_CREATED_AT` | UTC, RFC3339 |
| `AFLOW_JOB_ID` | UUID задачи. Известен при выдаче |
| `AFLOW_JOB_NAME` | Имя задачи |
| `AFLOW_JOB_STAGE` | Стадия |
| `AFLOW_JOB_ATTEMPT` | Номер попытки. Повтор его меняет |
| `AFLOW_RUNNER_ID` | UUID раннера. Повтор может его сменить |
| `AFLOW_RUNNER_NAME` | Имя раннера |
| `AFLOW_ENVIRONMENT` | Имя окружения из плана или пусто |
| `AFLOW_SERVER_URL` | Публичный origin без завершающего слэша |
| `AFLOW_ACTOR_ID` | UUID локального пользователя. Для webhook пусто |
| `AFLOW_ACTOR_NAME` | Имя для показа. Не для авторизации |

`AFLOW_SHA` — ревизия checkout и тот же коммит, что `AFLOW_GIT_SHA`. `AFLOW_OUTPUT`, `AFLOW_REPO` и `AFLOW_UID` остаются служебными и в этот список не входят. SSH и сервисный контейнер получают только таблицу выше.

`AFLOW_ACTOR_NAME` читается при выдаче: для webhook это сохранённый login, для остальных запусков — текущее отображаемое имя пользователя `created_by`. Почта отбрасывается. Имя не заменяет `AFLOW_ACTOR_ID` и не участвует в авторизации. `AFLOW_SERVER_URL` и `AFLOW_RUN_URL` берутся из текущего `AFLOW_PUBLIC_URL`, а не из снимка на момент создания. Пустой origin оставляет оба URL пустыми. `AFLOW_PIPELINE_ID` пуст, если определения нет; нулевой UUID наружу не отдаётся. Git SHA, ref и решение `AFLOW_REF_PROTECTED` остаются в колонках запуска. Повтор попытки меняет номер попытки и раннер и не меняет эти колонки. Значение `AFLOW_*` из шага, переменной или уже записанного окружения замещается серверным списком.

В выражении те же факты доступны как `git.*`, `run.*`, `project.*`, `job.*`, `environment.*`, `runner.*` и `actor.*`. Условие задачи не видит раннер, `job.id`, `job.attempt` и выходы шагов. Путь артефакта тоже не видит раннер, `job.id` и `job.attempt`. В скрипте `run` писать `${{ }}` нельзя: значение кладётся в `env` и читается как обычная переменная.

Примеры: [тег](../../examples/release/tag-release.yaml), [staging по короткому SHA](../../examples/release/staging-push.yaml), [продвижение digest](../../examples/release/promote-digest.yaml). Production не использует тег `latest`.
