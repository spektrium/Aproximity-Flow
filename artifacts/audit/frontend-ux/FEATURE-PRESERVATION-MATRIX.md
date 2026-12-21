# Сохранение функций

Исходные точки входа и текущие совпадают, включая aliases из BASELINE. Таблица статических ссылок, не результат приёмки. Вызовы и URL сопоставляются по адаптеру из BASELINE. Проверки прав остаются на сервере.

Экран до и после | Параметры, вкладки, формы | API и ограничения в компоненте | E2E со ссылкой на путь
---|---|---|---
AccessDenied — | Button | — | —
AccessView /organizations/:id/access/:group? | Button, Drawer, activity, effective, ey, group, groups, id, members, roles | client, identity, v1 | engine.spec.ts, identity.spec.ts, live-execution.spec.ts, logs.spec.ts, redesign.spec.ts, workspace-polish.spec.ts
ArtifactsView /artifacts | Button, Modal, project | /api/v1/artifacts/, artifacts, identity, pipeline.write, v1 | redesign.spec.ts, workspace-polish.spec.ts
AuditView /admin/audit, /projects/:id/audit | Button, id | /api/v1/admin/audit, /api/v1/projects/, client, v1 | engine.spec.ts, identity.spec.ts, live-execution.spec.ts, logs.spec.ts, preview.spec.ts, project-storage.spec.ts, redesign.spec.ts, workspace-polish.spec.ts
ConfigurationView /configuration | Button, Modal, project | compiler, identity, pipeline.write | compiler.spec.ts, redesign.spec.ts
DashboardView — | Icon | /api/v1/organizations/, client, engine, identity, v1 | —
DeliveriesView /integrations/:id/deliveries | id | git, identity | git.spec.ts, redesign.spec.ts, workspace-polish.spec.ts
DistributionView /admin/distribution | Button | distribution, identity | redesign.spec.ts
EffectiveView /projects/:id/access | id, user | /api/v1/projects/, client, identity, v1 | engine.spec.ts, live-execution.spec.ts, logs.spec.ts, preview.spec.ts, project-storage.spec.ts, redesign.spec.ts, workspace-polish.spec.ts
EnvironmentsView /environments | Button, Drawer, Icon, Modal, environment, project, rovalRecord | /api/v1/environments/, client, deployments, identity, v1 | engine.spec.ts, live-execution.spec.ts, redesign.spec.ts
HomeView / | — | — | —
ImportProjectView /projects/import | Button, integration, organization | git, identity | redesign.spec.ts
InfrastructureStatesView /infrastructure/states | Button, Modal, project | /api/v1/features, client, identity, state.read, states, v1 | redesign.spec.ts
InfrastructureView /admin/infrastructure | Button | deployments, identity, platform.admin.access | —
IntegrationDetailView /integrations/:id | Button, Modal, id | git, identity | git.spec.ts, redesign.spec.ts, workspace-polish.spec.ts
IntegrationsView /integrations | Button, Modal | git, identity | git.spec.ts, redesign.spec.ts, workspace-polish.spec.ts
JobView /jobs/:id | attempt, from, id, project | artifacts, identity, logs | live-execution.spec.ts, logs.spec.ts, preview.spec.ts
LoginView /login | Button | identity | engine.spec.ts, identity.spec.ts, preview.spec.ts, workspace-polish.spec.ts
ModulesView /modules | Button | identity, modules | redesign.spec.ts
NewIntegrationView /integrations/new | Button | git, identity | redesign.spec.ts
NewRunnerView — | Button, Drawer, Icon, Modal | distribution, identity, runners | —
OrganizationView /organizations/:id | Button, Modal, id | identity | engine.spec.ts, identity.spec.ts, live-execution.spec.ts, logs.spec.ts, redesign.spec.ts, workspace-polish.spec.ts
OrganizationsView /organizations | Button | identity | engine.spec.ts, identity.spec.ts, live-execution.spec.ts, logs.spec.ts, redesign.spec.ts, workspace-polish.spec.ts
PipelineDetailView /pipelines/:id | Button, Icon, Modal, artifacts, from, id, job, jobs, logs, overview, project, tab | /api/v1/artifacts/, artifacts, engine, identity, v1 | compiler.spec.ts, engine.spec.ts, live-execution.spec.ts, logs.spec.ts, preview.spec.ts, redesign.spec.ts, workspace-polish.spec.ts
PipelinesView /pipelines | Button, Icon, definition, page, project, q, ref, status | /api/v1/organizations/, client, definitions, engine, identity, v1 | compiler.spec.ts, engine.spec.ts, live-execution.spec.ts, logs.spec.ts, preview.spec.ts, redesign.spec.ts, workspace-polish.spec.ts
ProfileView /profile | Button, Modal | identity | redesign.spec.ts
ProjectOverviewView /projects/:id | Icon, id | /api/v1/organizations/, /api/v1/projects/, client, deployments, engine, git, hierarchy.enabled, identity, states, v1 | engine.spec.ts, live-execution.spec.ts, logs.spec.ts, preview.spec.ts, project-storage.spec.ts, redesign.spec.ts, workspace-polish.spec.ts
ProjectSettingsView /projects/:id/settings | Button, Modal, id | /api/v1/projects/, client, identity, v1 | engine.spec.ts, live-execution.spec.ts, logs.spec.ts, preview.spec.ts, project-storage.spec.ts, redesign.spec.ts, workspace-polish.spec.ts
ProjectStorageView /project-storage | Button, Drawer, Icon, Modal, project | identity, projectStorage | redesign.spec.ts
ProjectVariablesView — | id | identity | —
ProjectsView /projects | Icon | identity | engine.spec.ts, live-execution.spec.ts, logs.spec.ts, preview.spec.ts, project-storage.spec.ts, redesign.spec.ts, workspace-polish.spec.ts
RunnerDetailView — | Button, Drawer, Modal | distribution, identity, runners | —
RunnersView /admin/runners, /admin/runners/:id, /admin/runners/new | Button, Icon, Modal, id | identity, runners | —
SchedulesView /projects/:id/schedules, /schedules | Button, id, project | /api/v1/projects/, /api/v1/schedules/, client, identity, v1 | engine.spec.ts, identity.spec.ts, live-execution.spec.ts, logs.spec.ts, preview.spec.ts, project-storage.spec.ts, redesign.spec.ts, workspace-polish.spec.ts
SetupView /setup | Button | identity | identity.spec.ts, workspace-polish.spec.ts
SystemStatus /admin, /admin/system | Button | — | git.spec.ts, identity.spec.ts, preview.spec.ts, redesign.spec.ts, workspace-polish.spec.ts
UnavailableView /:pathMatch(.*)* | — | — | artifacts.spec.ts, compiler.spec.ts, engine.spec.ts, git.spec.ts, identity.spec.ts, live-execution.spec.ts, logs.spec.ts, preview.spec.ts, project-storage.spec.ts, redesign.spec.ts, runner.spec.ts, states.spec.ts, status.spec.ts, workspace-polish.spec.ts
UsersView /admin/users | Button, Modal | identity | redesign.spec.ts, workspace-polish.spec.ts

## Изменённые сценарии

| Действие | Прежде → теперь | Сервер и граница | Проверка |
|---|---|---|---|
| Сводка | / → / | GET organizations/{org}/pipelines?days=7 или 30, видимые проекты | ux.spec, engine.spec |
| Выбор проекта | /projects → поиск и роль на /projects | GET projects, API фильтрует доступ | workspace-polish, выборочная визуальная проверка |
| Импорт | /projects/import → два режима того же маршрута | GET integrations/{id}/repos, POST integrations/{id}/import, управление организацией | проверка пустого состояния, полный импорт остаётся открытым |
| Сборка шага | /modules → ?module=namespace.name | GET modules, POST projects/{id}/pipeline/lint при выборе доступного проекта | ux.spec, ux.test |
| Снимок | /configuration → тот же URL | GET и POST projects/{id}/pipeline, запись требует pipeline.write | compiler.spec, ux.spec |
| Проверка прав | /projects/{id}/access?user=… → тот же URL, группы и поиск | GET projects/{id}/access, чужой пользователь только для менеджера | redesign.spec и ACL-MATRIX |
| Прямое назначение | /projects/{id}/settings → вкладка доступа | POST и DELETE projects/{id}/members, project.members.manage | identity.spec, Go membership |
| Инфраструктура | /admin/infrastructure → #network, #storage, #trust | platform.admin.access и управление организацией для сети, GET instance/storage и instance/trust, PUT trust, POST storage/migrate с dry_run | ux.spec, настройки проверены частично |

Таблица не сертифицирует полную регрессию всех действий. См. [отчёт](TEST-REPORT.md).
