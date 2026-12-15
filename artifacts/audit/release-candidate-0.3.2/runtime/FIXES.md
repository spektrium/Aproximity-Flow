# Исправления

Основание: `6c2a169cb30885e2f2dd717776fde3261c64493c`.

## Причина ожидания

Файл `internal/engine/diagnostics.go`.

- Нет ни одного не отозванного раннера организации: `no_matching_runner`.
- Раннеры есть, но ни один не покрывает метки задачи, кроме `docker-socket`: `runner_tags_mismatch`.
- Дальше прежняя цепочка: `protected_runner_required`, `no_matching_runner`, `runner_capability_required`, `runners_offline`, `runners_paused`, `runners_draining`, `executor_unavailable`, `runners_busy`.
- `waiting_lock` читает ключи `group:` и `env:` этого проекта и этой задачи: `concurrency_lock`, `environment_lock`, `resource_lock`. `job_gates.reason = lock_unknown` остаётся `lock_unknown` и стоит выше занятого ключа.
- Статусы `pending`, `manual`, `awaiting_approval` получают `dependencies`, `manual_action`, `approval`.

Запрос выполняется при чтении запуска, только если такие задачи есть. Имена, адреса и держатели в ответ не входят. `Acquire` не использует этот запрос.

## Интерфейс

Граф показывает категорию у `queued`, `pending` и `waiting_lock`. Инспектор показывает строку ожидания для любой непустой причины. Тексты RU и EN лежат в существующих сообщениях. Отдельной темы и новых компонентов нет.

## Контракт системных переменных

Поведение выдачи не менялось. В справочник добавлено, откуда берутся имя актора, публичный URL и пустой `AFLOW_PIPELINE_ID`. Тест фиксирует, что нулевой UUID наружу не выходит.
