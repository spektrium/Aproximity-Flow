# Архитектурный контракт
Go modular monolith + отдельный Go runner; Vue 3/TS/Vite, Pinia, Vue Router, Reka UI, Tailwind, Vue Flow + ELK при необходимости. PostgreSQL/pgx/sqlc/Goose; Chi; REST/OpenAPI; SSE для UI; HTTPS long polling для runner. Local storage с интерфейсом для S3. Не добавлять Redis/Kafka/K8s как обязательные зависимости. SQLite отложить. Server и runner собираются независимо из монорепозитория.

## Границы
Identity (users/sessions/roles), organizations, projects, integrations, webhook inbox, compiler, engine, scheduler, runner gateway, logs, artifacts, secrets, audit, features. Модули владеют таблицами и предоставляют интерфейсы; HTTP handlers не содержат бизнес-логики. Транзакции на уровне use case. Время UTC, идентификаторы UUID, pipeline number уникален внутри проекта. Организация — граница доступа; проект принадлежит одной организации; repository identity = integration ID + external ID. Один основной repo на проект в MVP.

## Данные
users, sessions, organizations, memberships, projects, project_memberships, git_integrations, repositories, webhook_deliveries, pipeline_runs, job_runs, job_dependencies, job_attempts, runners, runner_enrollments, runner_credentials, leases, log_chunks, event_outbox, audit_events, feature_registry. FK, unique constraints, indexes по очереди и scope, timestamps. Credentials отдельно от публичных DTO. Pipeline snapshot: SHA, ref, исходный YAML, compiled DAG, compiler version, trigger identity. Секреты не в snapshot. Попытки неизменяемы после terminal state.

## API
/api/v1/auth/{login,logout,me}, /organizations, /projects, /integrations/git, /projects/{id}/pipelines, /pipelines/{id}, /jobs/{id}, /jobs/{id}/attempts, /attempts/{id}/logs, /runners, /runners/{id}/enrollments, /features, /events. POST action endpoints для retry/cancel/play/pause/drain/revoke. Runner protocol отдельно /runner/v1/{enroll,heartbeat,acquire,renew,logs,finish}. Webhook /hooks/{integration_id}. Схемы OpenAPI обязательны до реализации клиента. Ошибка {code,message,request_id,field_errors}; cursor pagination, UTC ISO8601, idempotency key для запуска и повторов, 409 при конфликте состояния. SSE event ID, reconnect, snapshot при истёкшем cursor. Не передавать токены в URL.

## Развёртывание
Server + PostgreSQL + отдельный runner; HTTPS через reverse proxy, persistent volumes, readiness/liveness, graceful shutdown, конфиг через env/file, backup DB + blobs + encryption keys, проверенный restore. Runner инициирует исходящие соединения. Не монтировать Docker socket в server. Один scheduler leader или транзакционное распределение с проверенной конкурентностью; HA позже.

## Control plane and execution

```text
Git providers ──webhooks──▶ Flow server ◀──REST / SSE──▶ Web UI
                             │ compiler + scheduler
                             ├──▶ PostgreSQL (queue, leases, audit)
                             ├──▶ local or S3 storage (objects)
                             ├──▶ managed state API (locks, versions)
                             ▲
              enrollment + HTTPS long polling
                             │
                          runner ──▶ Docker job containers
                             └─────▶ deployment targets via SSH
```

The server evaluates access and stores a snapshot of the run. The runner enrolls once, keeps its identity locally and requests work within its scope. The scheduler checks labels, capabilities, protection and deployment policy. Each accepted attempt has a lease. Renewal keeps it active and fencing prevents a stale worker from committing a result for a newer attempt. A lost lease cannot undo an external deployment. Inspect the target before retrying.

The server supplies authorized secrets to the attempt and mediates artifact access. Keep signing keys and database credentials off workers. Treat job code as untrusted and isolate runner hosts by trust level. Managed state has separate access controls, encryption and locking. See [storage](unified-storage.md) and [security](security.md).

## Доступ к проектам

[Группы и наследование](administration/hierarchical-access.md) используют существующие назначения identity. Модель и границы делегирования описывает [ADR 0029](adr/0029-hierarchical-access.md).
