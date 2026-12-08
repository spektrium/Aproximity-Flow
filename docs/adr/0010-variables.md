# ADR 0010 — project variables and protected secrets

Status: accepted

## Context
Phase 08 connects the existing login, import, runner, pipeline, and log path and adds the variables the jobs need. The compiler still rejects unknown YAML keys, so variables are not part of the pipeline document.

## Decision
- A project variable has an uppercase name and a value. A plain value is stored as text and sent to every job in the project. A protected value is sealed with AES-GCM under `AFLOW_CREDENTIAL_KEY` and is never returned by the API.
- A protected value is placed in the job environment only when the run is protected and the runner is protected. Which runs are protected is decided in [ADR 0015](0015-runtime-acceptance-trust.md): a push webhook is protected only when the repository policy matches, and a client cannot set the flag.
- Log chunks are rewritten before they are stored and again before they are shown. A protected value is replaced with `***`.
- Creating or deleting a variable requires project write access and is audited without the value. A reader receives 403. A project outside the caller's scope is 404.
- Names beginning with `AFLOW_` are rejected. Protected values are at least 8 characters and cannot contain a line break.

## Consequences
Schema phase stays `00`. One rollback drops `variables` and leaves runs, logs, and Git connections in place. A server without the credential key can store plain variables and cannot store or reveal protected ones.

## Первый этап редизайна

Схема 20 добавляет `variables.description` с пустым значением по умолчанию. Существующие значения, ciphertext, ключи и флаг `protected` сохраняются. Откат миграции удаляет описания. Для этого изменения нужна схема 20 или выше.

- `GET` и `POST /api/v1/projects/{id}/variables` возвращают `description` и `has_value`. Создание принимает необязательное `description` до 1024 байт UTF-8. Ответы для защищённой записи опускают `value`.
- `PATCH /api/v1/projects/{id}/variables/{variableID}` принимает `name`, `description` или оба поля. Операция не требует расшифровки и не записывает ciphertext. Имя остаётся уникальным в проекте.
- `PUT /api/v1/projects/{id}/variables/{variableID}/value` требует `value` и заменяет только значение. Для секрета оно шифруется заново. Обе операции требуют сессию, CSRF и право записи, ограничивают запись проектом и добавляют событие аудита в одной транзакции с изменением.
- Обычное значение допускает LF и CRLF. API и сервер передают текст как есть. Ограничения на размер и защищённые значения сохранены.
- Во время аудита обнаружено, что раннер v3 берёт ссылки `secrets.NAME` из объединённого окружения. Исправление контракта требует согласованного изменения выдачи секретов и протокола раннера. Файловые секреты и новые правила доступа относятся к следующему этапу.
