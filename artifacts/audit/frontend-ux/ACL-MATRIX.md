# Проверка доступа

Запросы к реальным Go handlers с отдельной PostgreSQL. Таблица основана на прошедшем TestHierarchyActorOperationScopeMatrix из tests/integration/hierarchy_acceptance_test.go. Статусы относятся к ролям и привязкам этого теста. Под проектом понимается /api/v1/projects/{project}.

| Субъект | Операция | Своя область | Чужая |
|---|---|---|---|
| Участник с доступом через группу | GET проекта, /pipelines, /artifacts, /variables, /environments, /schedules | 200 | 404 |
| Тот же участник | GET /terraform/state | 403 | 404 |
| Владелец | GET /terraform/state | 200 | — |
| Участник | GET /audit и /api/v1/admin/audit | 403 | — |
| Владелец | GET /audit | 200 | 404 |
| Участник | GET /api/v1/organizations/{org}/access | — | 404 |
| Участник после изменения прав | POST /variables, обычная переменная | 201 | 404 |
| Участник / владелец | POST /variables с защитой | 403 / 201 | — |
| Участник / владелец | POST /environments | 403 / 201 | 404 для участника |

Дополнительные наблюдения

- Браузерный identity.spec.ts проверяет владельца организации без доступа к платформе. POST регистрации раннера и GET системного аудита возвращают 403, прямой переход к форме регистрации показывает отказ.
- В тестовой сессии владельца POST /pipeline/lint без CSRF дал 403. С корректным CSRF все 19 примеров v3 получили 200.
- При включённой иерархии проверены создание группы, проверка изменений, создание роли Retry only, история и effective access. При выключенной иерархии API и UI проверяются отдельной веткой теста redesign.
- Прошли TestLogsStopAfterProjectRevoke, TestQueuedAccessRevocation, TestPlayOperatorRevocationBlocksLease, TestClientCannotGrantProtectedStatus, TestExpandedCustomRoleAndRejectedSystemGrant и TestProjectAuditExportLimitAndRevocation.

Ограничения. Проверки не исчерпывают все комбинации сессии, роли, состояния, API и маршрута. В частности, не проведена полная ручная проверка каждого экрана после отзыва разрешений. Группировка в клиенте не создаёт права. Политика сервера не менялась.
