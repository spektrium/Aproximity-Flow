# Каталог экранов

Каждая страница: loading, empty, error, forbidden, disabled, reconnect где применимо. Все mutations проверяют RBAC и состояние на сервере; pending блокирует повторный клик; destructive confirmation показывает последствия; 409 обновляет данные. Future sections только preview.

## Overview — `/`
- Компоновка: needs attention, active runs, recent runs, accessible projects; compact activity only when data exists.
- Действия: open a run or project; create/import only with an unambiguous manageable organization.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Projects — `/projects`
- Компоновка: Filters provider/org; table name, repo, branch, status, activity.
- Действия: Import, open, archive.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Pipeline detail — `/pipelines/:id`
- Рамки DAG показывают уровень зависимостей и число завершённых задач. В режиме Stages отображаются реальные стадии. Статус выбранной попытки может отличаться от текущего статуса задачи.
- Тема логов по умолчанию следует интерфейсу. Явный выбор светлой или тёмной темы сохраняется для пользователя и действует в полноэкранном режиме. Настройки запуска хранятся в `aflow.runWorkspace.<userID>` отдельно от выбранной организации. При миграции из общего ключа переносятся только известные настройки версий 1 и 2.
- Компоновка: сводка запуска, граф на всю ширину и инспектор снизу. В широком окне можно выбрать «Справа». Во вкладке Jobs список и инспектор имеют независимый разделитель. Во вкладке Logs журнал занимает всю ширину, задача выбирается из списка рядом с вкладками. Смена компоновки сохраняет попытку и поиск.
- Действия: Run manual, retry, cancel, zoom, select job, review approval and plan in the inspector.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Pipelines — `/pipelines`
- Компоновка: Filters status/project/branch/date; table status, commit, SHA, stages, duration.
- Действия: Run, retry, cancel, open.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Job detail — `/jobs/:id`
- Компоновка: Attempt selector, logs, metadata sidebar, configuration/artifacts/timeline tabs.
- Действия: Search, fold, follow, download, retry.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Runners — `/admin/runners`
- Компоновка: KPI online/busy/offline/slots; table scope, tags, executor, version, heartbeat.
- Действия: New runner, pause, resume, drain, revoke.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## New runner — `/admin/runners/new`
- Компоновка: Wizard scope → config → enrollment → installation → connected; summary right.
- Действия: Generate token, copy commands, regenerate, revoke.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Git integrations — `/admin/integrations`
- Компоновка: Provider, URL, status, repo count, sync, actions.
- Действия: Add, test, sync, edit, rotate, disable.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Add integration — `/admin/integrations/new`
- Компоновка: Provider → URL/CA → credentials → test → repos → finish.
- Действия: Test, save, copy webhook URL, import.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Users — `/admin/users`
- Компоновка: Username/email, role, status, last login.
- Действия: Create, deactivate, reset sessions.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Login — `/login`
- Компоновка: AuthLayout, имя пользователя, пароль с переключателем видимости, сохранение сессии, язык и тема.
- Действия: Войти и вернуться на исходную страницу. При первом запуске открыть /setup.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## First run — `/setup`
- Компоновка: AuthLayout, bootstrap-токен, имя пользователя, email, отображаемое имя, пароль и подтверждение.
- Действия: Создать первого администратора, завершить выданную сессию и перейти к /login.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Organizations — `/organizations`
- Компоновка: Name, members, projects; member detail.
- Действия: Create, invite, change role.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Project settings — `/projects/:id/settings`

Вкладки «Общие» и «Доступ». Администрирование Git-подключений и раннеров остаётся в своих глобальных разделах.

## Project CI/CD variables — `/projects/:id/pipelines/variables` и `/projects/:id/pipelines/secrets`

Навигация проекта открывает определения, запуски, переменные и секреты. Обе страницы значений используют общую таблицу и Drawer. Старые ссылки из настроек перенаправляются с сохранением идентификатора проекта.

## Runner detail — `/admin/runners/:id`
- Компоновка: Overview/Jobs/Configuration/Activity/Metrics/Security.
- Действия: Pause, drain, rotate, revoke.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Jobs — `/jobs`
- Компоновка: Status/project/runner filters; job, pipeline, attempt, duration.
- Действия: Open, retry, cancel.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Artifacts — `/artifacts`
- Компоновка: Name/project/job/size/expiry; file tree.
- Действия: Download/delete.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Environments — `/environments`
- Компоновка: Environment cards, current SHA, deployment history.
- Действия: Deploy, approve, rollback.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Schedules — `/schedules` and `/projects/:id/schedules`
- Компоновка: Cron, timezone, next run, ref, pause state, last skip, recent starts.
- Действия: Pause, resume, run now. Cron, timezone and ref stay in the saved YAML. There is no second scheduler.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Templates and lint — `/configuration`
- Компоновка: YAML editor left, validation and DAG right.
- Действия: Validate, save.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Analytics — `/analytics`
- Компоновка: Success trend, duration percentiles, queue time.
- Действия: Filter, export.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Audit — `/admin/audit`
- Компоновка: Actor/action/target/result/time/request ID.
- Действия: Filter, export.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Queue — `/queue`
- Компоновка: Pending jobs, age, eligibility reason.
- Действия: Inspect, cancel.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Features — `/admin/features`
- Компоновка: Feature/status/enabled/dependencies.
- Действия: Toggle implemented only.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Profile — `/profile`
- Компоновка: Profile/security/sessions/preferences.
- Действия: Change password, revoke sessions.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## Webhook deliveries — `/admin/integrations/:id/deliveries`
- Компоновка: Event ID, repo, status, pipeline, sanitized detail.
- Действия: Inspect, replay.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.

## System health — `/admin/health`
- Компоновка: DB/storage/scheduler/gateway health.
- Действия: Refresh, copy diagnostics.
- Приёмка: проверить каждую кнопку, прямой URL, отсутствие прав, обе темы и узкий viewport; реальные данные, никаких fake actions.
