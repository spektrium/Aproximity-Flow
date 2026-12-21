# Actor × Operation × Scope

Репродукция на PostgreSQL 18 в изолированной среде, с доступом CREATE DATABASE через AFLOW_TEST_DATABASE_URL.

```sh
go test -count=1 -v -tags=integration ./tests/integration -run 'Test(Hierarchy|ScopedAccess|Identity|PlayOperator|EnvironmentGrant|GroupManager|ExpandedCustom|Audit|ProjectAudit|LogsStop|ForeignOrganization|ResolvedCatalog|RetryUses|ProjectMembers|StartRechecks|QueuedAccess|DisableLast|ConcurrentOwner|ConcurrentAdmin|ProtectedPlay|RevokedInitiator|RunnerProtection|ScopedSecrets|ManagedState)'
```

H означает HTTP через настоящий router, S — вызов сервиса, D — БД, B — браузер, R — runtime. В таблице отражены выборки. Строка не означает прохождение всех операций каждым актором на каждом уровне.

Актор | Область | Действие и ожидаемый результат | Доказательство
---|---|---|---
Anonymous | system / project | без сессии 401, без CSRF запись отклоняется | H IdentityBootstrapSessionAndScope, ProjectAuditExportLimitAndRevocation
Disabled | instance | выключение другого админа разрешено, последнего защищает 409 | H/S IdentityBootstrapSessionAndScope, ConcurrentAdminDisable
Обычный пользователь | admin | системный журнал 403, нет навигации администратора | H/B AuditCSVExportStaysAdminScoped, workspace-polish
Platform admin без membership | другой проект | экспорт 404 без курсора и строк | H/D ProjectAuditExportLimitAndRevocation
Org owner | своя / чужая | окружение и protected variable 201 дома, чужие ресурсы скрыты | H/D HierarchyActorOperationScopeMatrix
Org admin | организация | управление участниками по роли организации | S ProjectMembersStayWithOrganizationManagers
Org member | другая организация | проект, pipelines, переменные, schedules, artifacts, environments и state дают 404 | H/D HierarchyActorOperationScopeMatrix
Group manager | группа | управление группой не даёт проектного admin | S/D GroupManagerIsNotProjectMaintainer
Inherited member | parent/child, share | включённая иерархия учитывает гранты, при OFF унаследованное чтение пропадает | S/D ScopedAccessChanges, HierarchyActorOperationScopeMatrix
Viewer | прямое read | чтение проекта, логов, файлов и metadata, запрет secret create, audit 403 | H/S ExpandedCustomRoleAndRejectedSystemGrant, ProjectAuditStaysScoped
Developer | write | run, retry, play, cancel, schedule, переменные и запись project storage, protected требует отдельного права | S/R permissions.go, ProtectedPlayAndRetryRequireTheSamePermission
Maintainer | admin | аудит, state, private inspect, protected, отдельная проверка управления участниками | H/S ProjectAuditStaysScoped, ProjectMembersStayWithOrganizationManagers
Custom | binding | каждое из 26 прав отдельно плюс read, без произвольного runner/member/group manage | S/D ExpandedCustomRoleAndRejectedSystemGrant
Несколько источников | direct + inherited | права суммируются, отзыв последнего источника не возрождает environment grant | S/D ScopedAccessChanges, EnvironmentGrantDoesNotReturnAfterProjectRegrant
Недавно отозван | project / attempt | остановка чтения журналов, новый запрос страницы CSV скрыт, до lease и start проверка повторяется | H/R LogsStopAfterProjectRevoke, ProjectAuditExportLimitAndRevocation, PlayOperatorRevocationBlocksLease, StartRechecksRevokedInitiator
Оператор Retry | protected environment | действие записывается за новым оператором, проверяются инициатор и допуск | S/R RetryUsesTheNewOperatorForDeploy, RevokedInitiatorBlocksDeployment
Runner | собственное назначение | fencing сессии, повтор enrollment, изоляция доверенных runner | R RunnerEnrollmentReplayAndSessionFencing, RunnerProtectionSelection
Scoped credentials | attempt / state | проверка совместимости и повторная проверка после медленного I/O | R ScopedSecretsRequireCompatibleRunner, ManagedStateRevalidatesAfterSlowReadsAndWrites

## Семантика

`internal/identity/permissions.go` и представления миграции 32 складывают custom с Viewer. Это даёт project.read, pipeline.read, artifact.read, job.logs.read, storage.project.read и secret.metadata даже для роли с единственным audit.read. Значения секретов в каталог не входят. Роль не подходит для аудитора без доступа к логам. Удаление базы read нарушит совместимость. Оставить hierarchy OFF. На копии проверить пулы с одинаковым `AFLOW_HIERARCHY` и `aflow.hierarchy`, сравнить effective access до и после, проверить перенос узлов, отзыв и повторную выдачу.

Права на проект проверяются перед запросом истории. SQL ограничивает события по project_id. Платформенный системный аудит остаётся отдельной административной операцией. В случае отзыва во время выполнения отменить задачу и отозвать внешние credentials. Выданные сторонним системам права не возвращаются автоматически.

## Границы

Нет полной сквозной матрицы для sibling, каждого share и CRUD каждого binding, всех состояний disabled, force unlock, pause/drain/revoke, каждой комбинации фильтров и счётчиков. Отдельные сервисные тесты и проверка каталога не заменяют эти HTTP/UI проверки. Конкурентные демоции и контролируемые границы revoke покрывают часть возможных чередований.
