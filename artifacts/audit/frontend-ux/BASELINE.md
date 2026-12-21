# Исходный интерфейс

main afc48bcbe4b5a0106841ea181ebb9d358b39cf62 совпадает с базой аудита. Рабочее дерево до переключения чистое. Схема 33. Отдельная БД PostgreSQL 18.7, production Vite, Chromium. Vitest 59/59. Начальный JS 485.11 kB (155.92 gzip). Проблемы — три метрики на четыре столбца, ложный источник статуса проекта, потеря рекурсивных параметров, устаревающий DAG, смешение областей инфраструктуры.

## Маршруты и совместимость

```ts
  { path: '/', name: 'home', component: HomeView },
  { path: '/system', redirect: '/admin/system' },
  { path: '/admin', name: 'admin', component: SystemStatus },
  { path: '/admin/system', name: 'status', component: SystemStatus },
  { path: '/admin/audit', name: 'audit', component: () => import('../pages/AuditView.vue') },
  { path: '/organizations/:id/access/:group?', name: 'access', component: () => import('../pages/AccessView.vue'), meta: { permission: 'hierarchy.enabled' } },
  { path: '/projects/:id/access', name: 'project-access', component: () => import('../pages/EffectiveView.vue') },
  { path: '/projects/:id/audit', name: 'project-audit', component: () => import('../pages/AuditView.vue') },
  { path: '/projects/:id', name: 'project', component: () => import('../pages/ProjectOverviewView.vue') },
  { path: '/projects/:id/schedules', name: 'project-schedules', component: SchedulesView },
  { path: '/schedules', name: 'schedules', component: SchedulesView },
  { path: '/login', name: 'login', component: LoginView },
  { path: '/setup', name: 'setup', component: SetupView },
  { path: '/profile', name: 'profile', component: ProfileView },
  { path: '/admin/users', name: 'users', component: () => import('../pages/UsersView.vue') },
  { path: '/admin/integrations', redirect: '/integrations' },
  { path: '/integrations', name: 'integrations', component: () => import('../pages/IntegrationsView.vue') },
  { path: '/admin/integrations/new', redirect: '/integrations/new' },
  { path: '/integrations/new', name: 'integration-new', component: () => import('../pages/NewIntegrationView.vue') },
  { path: '/admin/integrations/:id/deliveries', redirect: to => ({ name: 'deliveries', params: to.params }) },
  { path: '/integrations/:id/deliveries', name: 'deliveries', component: () => import('../pages/DeliveriesView.vue') },
  { path: '/admin/integrations/:id', redirect: to => ({ name: 'integration-detail', params: to.params }) },
  { path: '/integrations/:id', name: 'integration-detail', component: () => import('../pages/IntegrationDetailView.vue') },
  { path: '/admin/distribution', name: 'distribution', component: () => import('../pages/DistributionView.vue') },
  { path: '/organizations', name: 'organizations', component: OrganizationsView },
  { path: '/organizations/:id', name: 'organization', component: OrganizationView },
  { path: '/projects', name: 'projects', component: ProjectsView },
  { path: '/projects/import', name: 'project-import', component: () => import('../pages/ImportProjectView.vue') },
  { path: '/projects/:id/settings', name: 'project-settings', component: ProjectSettingsView },
  {
    path: '/projects/:id/pipelines/variables', name: 'project-variables',
    component: () => import('../pages/ProjectVariablesView.vue'),
  },
  ...['/projects/:id/settings/variables', '/projects/:id/variables'].map(path => ({ path, redirect: { name: 'project-variables' } })),
  {
    path: '/projects/:id/pipelines/secrets', name: 'project-secrets',
    component: () => import('../pages/ProjectVariablesView.vue'),
  },
  ...['/projects/:id/settings/secrets', '/projects/:id/secrets'].map(path => ({ path, redirect: { name: 'project-secrets' } })),
  { path: '/configuration', name: 'configuration', component: () => import('../pages/ConfigurationView.vue') },
  { path: '/modules', name: 'modules', component: () => import('../pages/ModulesView.vue') },
  { path: '/pipelines', name: 'pipelines', component: PipelinesView },
  { path: '/pipelines/:id', name: 'pipeline', component: () => import('../pages/PipelineDetailView.vue') },
  { path: '/jobs/:id', name: 'job', component: () => import('../pages/JobView.vue') },
  { path: '/artifacts', name: 'artifacts', component: ArtifactsView },
  { path: '/project-storage', name: 'project-storage', component: () => import('../pages/ProjectStorageView.vue') },
  { path: '/infrastructure/states', name: 'infrastructure-states', component: () => import('../pages/InfrastructureStatesView.vue') },
  { path: '/environments', name: 'environments', component: () => import('../pages/EnvironmentsView.vue') },
  { path: '/admin/infrastructure', name: 'infrastructure', component: () => import('../pages/InfrastructureView.vue') },
  { path: '/runners', redirect: '/admin/runners' },
  { path: '/runners/new', redirect: '/admin/runners/new' },
  { path: '/runners/:id', redirect: to => ({ name: 'runner-detail', params: to.params }) },
  { path: '/admin/runners', name: 'runners', component: () => import('../pages/RunnersView.vue') },
  { path: '/admin/runners/new', name: 'runner-new', component: () => import('../pages/RunnersView.vue') },
  { path: '/admin/runners/:id', name: 'runner-detail', component: () => import('../pages/RunnersView.vue') },
  { path: '/:pathMatch(.*)*', name: 'unavailable', component: UnavailableView },
]

for (const route of routes) {
  if (route.path === '/admin' || route.path.startsWith('/admin/')) route.meta = { permission: 'platform.admin.access' }
}

export function createAppRouter(history = createWebHistory()) {
  const router = createRouter({ history, routes, scrollBehavior: (_to, _from, saved) => saved || false })
  router.beforeEach(to => {
    if (to.name !== 'project-settings') return
    const section = to.query.tab ?? to.hash.slice(1)
    if (section !== 'variables' && section !== 'secrets') return
    const query = { ...to.query }
    delete query.tab
    return { name: section === 'variables' ? 'project-variables' : 'project-secrets', params: to.params, query, replace: true }
  })
  return router
}

```

## Прямые ссылки на компоненты (включая тесты)

- ActionMenu — PipelineDetailView, PipelineJobs, VariableList
- AppButton — AccessDenied, AccessView, ArtifactsView, AuditView, AuthLayout, CatalogScreen, ConfigurationView, DistributionView, EnvironmentsView, ErrorState, ImportProjectView, InfrastructureStatesView, InfrastructureView, IntegrationDetailView, IntegrationsView, LaunchDialog, LoginView, ModulesView, NewIntegrationView, NewRunnerView, OrganizationView, OrganizationsView, PipelineDetail, PipelineDetailView, PipelineGraph, PipelinesView, ProfileView, ProjectSettingsView, ProjectStorageView, RunnerDetailView, RunnersView, SchedulesView, SetupView, SystemStatus, UsersView, VariableDrawer, VariableList
- AppDrawer — AccessView, EnvironmentsView, NewRunnerView, PipelineDetail, ProjectStorageView, RunnerDetailView, VariableDrawer
- AppIcon — ActionMenu, AppButton, AppModal, AppMultiSelect, AppShell, DashboardView, EnvironmentsView, GlobalSearch, IconButton, JobInspector, LogViewer, NewRunnerView, PipelineDetailView, PipelineGraph, PipelineJobs, PipelinesView, ProjectOverviewView, ProjectStorageView, ProjectsView, RunnersView, SidebarNavigation, StatusIcon, ToastHost, VariableList
- AppModal — AppDrawer, ArtifactsView, CatalogScreen, ConfigurationView, EnvironmentsView, GlobalSearch, InfrastructureStatesView, IntegrationDetailView, IntegrationsView, LaunchDialog, NewRunnerView, OrganizationView, PipelineDetail, PipelineDetailView, PreviewSearch, ProfileView, ProjectSettingsView, ProjectStorageView, RunnerDetailView, RunnersView, UsersView, VariableList
- AppMultiSelect — LaunchDialog
- AppTooltip — SidebarNavigation
- AuthGate — ArtifactsView, ConfigurationView, DeliveriesView, DistributionView, EffectiveView, EnvironmentsView, ImportProjectView, InfrastructureStatesView, InfrastructureView, IntegrationDetailView, IntegrationsView, JobView, ModulesView, NewIntegrationView, OrganizationView, OrganizationsView, PipelineDetailView, PipelinesView, ProfileView, ProjectOverviewView, ProjectSettingsView, ProjectStorageView, ProjectVariablesView, ProjectsView, RunnersView, UsersView
- Breadcrumbs — CatalogScreen, EnvironmentsView, JobDetail, PipelineDetail, PipelinesView, ProjectStorageView, ProjectVariablesView, RunnerDetail
- DataTable — CatalogScreen, OrganizationView, OrganizationsView, PipelineDetail, ProjectsView
- EmptyState — EnvironmentsView, JobDetail, PipelineDetail, ProjectStorageView, RunnerDetail, ScreenState
- ErrorState — InfrastructureStatesView, ProjectSettingsView, ProjectStorageView, ProjectVariablesView, ScreenState
- FeatureGate — CatalogScreen, PipelineDetail
- FormField — CatalogScreen, LoginView, OrganizationView, OrganizationsView, ProfileView, ProjectSettingsView, SetupView, UsersView, VariableDrawer
- GlobalSearch — AppShell
- IconButton — JobInspector, LogViewer, PipelineGraph, ToastHost
- JobInspector — PipelineDetailView
- LaunchDialog — PipelinesView
- LogPanel — JobInspector, JobView
- LogViewer — LogPanel, ansi.test
- PipelineGraph — PipelineDetailView, PipelineGraph.test
- PipelineJobs — PipelineDetailView
- ResourceProject — ArtifactsView, EnvironmentsView, InfrastructureStatesView, ProjectStorageView
- ScreenState — CatalogScreen, PipelineDetail
- SidebarNavigation — AppShell
- SkeletonBlock — AccessView, AuditView, AuthGate, DashboardView, EffectiveView, EnvironmentsView, InfrastructureStatesView, JobInspector, JobView, NewRunnerView, OrganizationView, PipelineDetailView, PipelinesView, ProjectOverviewView, ProjectSettingsView, ProjectStorageView, ProjectVariablesView, ProjectsView, RunnerDetailView, RunnersView, SchedulesView, ScreenState, SetupView
- SourceNotice — AuthLayout, SystemStatus
- StatusBadge — DashboardView, DataTable, JobDetail, JobInspector, JobView, LogViewer, NewRunnerView, PipelineDetail, PipelineDetailView, PipelinesView, ProjectOverviewView, RunnerDetail, RunnersView
- StatusIcon — DashboardView, PipelineDetailView, PipelineGraph, PipelineJobs, StatusBadge
- ToastHost — AppShell
- VariableDrawer — VariableList
- VariableList — ProjectVariablesView

Отсутствие статической ссылки само по себе не основание для удаления.

## Клиентские вызовы

```ts
artifacts.ts
return getJSON<{ items: ArtifactFile[] }>(`/api/v1/projects/${projectID}/artifacts`)
return sendJSON<null>(`/api/v1/artifacts/${id}`, 'DELETE', {}, csrf)
return getJSON<{ items: PrivateJobData[] }>(`/api/v1/jobs/${encodeURIComponent(job)}/private-data`)
client.ts
if (response.status === 401 && current === unauthorized && path !== '/api/v1/auth/logout') current?.()
compiler.ts
return sendJSON<{ snapshot: PipelineSnapshot }>(`/api/v1/projects/${projectID}/pipeline/lint`, 'POST', { source }, csrf)
return sendJSON<PipelineRecord>(`/api/v1/projects/${projectID}/pipeline`, 'POST', { source }, csrf)
return getJSON<PipelineRecord>(`/api/v1/projects/${projectID}/pipeline`)
definitions.ts
return getJSON<{ items: PipelineDefinition[] }>(`/api/v1/projects/${projectID}/definitions`)
`/api/v1/projects/${projectID}/definitions/discover`,
return sendJSON<PipelineDefinition>(`/api/v1/projects/${projectID}/definitions/${id}`, 'POST', { enabled }, csrf)
return sendJSON<LaunchPreview>(`/api/v1/projects/${projectID}/launch-preview`, 'POST', {
deployments.ts
return getJSON<{ items: Environment[] }>(`/api/v1/projects/${projectID}/environments`)
return sendJSON<{ environment: Environment }>(`/api/v1/projects/${projectID}/environments`, 'POST', body, csrf)
return sendJSON<null>(`/api/v1/environments/${id}/archive`, 'POST', {}, csrf)
return getJSON<{ items: DeploymentRecord[] }>(`/api/v1/environments/${id}/deployments`)
return getJSON<{ items: ApprovalRecord[] }>(`/api/v1/projects/${projectID}/approvals`)
return sendJSON<null>(`/api/v1/approvals/${id}`, 'POST', { decision, comment }, csrf)
return getJSON<{ items: LockRecord[] }>(`/api/v1/projects/${projectID}/locks`)
return sendJSON<null>(`/api/v1/locks/${id}/release`, 'POST', {}, csrf)
return sendJSON<{ pipeline_id: string }>(`/api/v1/environments/${environmentID}/rollback`, 'POST', { deployment_id: deploymentID }, csrf)
return getJSON<JobContext>(`/api/v1/jobs/${id}/context`)
return getJSON<{ items: NetworkProfile[] }>(`/api/v1/organizations/${orgID}/network-profiles`)
return sendJSON<null>(`/api/v1/organizations/${orgID}/network-profiles/${name}`, 'PUT', { enabled }, csrf)
return getJSON<TrustBundle>('/api/v1/instance/trust')
return sendJSON<null>('/api/v1/instance/trust', 'PUT', body, csrf)
return getJSON<{ backend: string; classes?: { class: string; objects: number; bytes: number }[]; pending_cleanup?: number }>('/api/v1/instance/storage')
return sendJSON<{ dry_run: boolean; copied: number; skipped: number; failed: number }>('/api/v1/instance/storage/migrate', 'POST', { dry_run: dryRun }, csrf)
distribution.ts
return getJSON<DistributionView>('/api/v1/distribution')
return sendJSON<unknown>('/api/v1/distribution', 'PUT', body, csrf)
return sendJSON<{ download_token: string; expires_at: string; command: string }>('/api/v1/distribution/grants', 'POST', { os, arch, kind }, csrf)
return getJSON<InstallInstructions>(`/api/v1/distribution/instructions?arch=${encodeURIComponent(arch)}`)
engine.ts
return getJSON<{ items: PipelineRun[] }>(`/api/v1/projects/${projectID}/pipelines${query}`)
return getJSON<PipelineRun>(`/api/v1/pipelines/${id}`)
return sendJSON<PipelineRun>(`/api/v1/projects/${projectID}/pipelines`, 'POST', body, csrf)
return sendJSON<null>(`/api/v1/pipelines/${id}/cancel`, 'POST', {}, csrf)
return sendJSON<PipelineRun>(`/api/v1/pipelines/${id}/rerun`, 'POST', { confirm_unknown: confirmUnknown }, csrf, key)
return sendJSON<null>(`/api/v1/jobs/${id}/retry`, 'POST', { confirm_unknown: confirmUnknown }, csrf)
return sendJSON<null>(`/api/v1/jobs/${id}/play`, 'POST', {}, csrf)
git.ts
return getJSON<{ items: GitIntegration[] }>(`/api/v1/organizations/${organizationID}/integrations`)
return sendJSON<GitIntegration>(`/api/v1/organizations/${organizationID}/integrations`, 'POST', body, csrf)
return getJSON<GitIntegration>(`/api/v1/integrations/${id}`)
return getJSON<RepoPage>(`/api/v1/integrations/${id}/repos${suffix}`)
return getJSON<{ items: GitBinding[] }>(`/api/v1/integrations/${id}/bindings`)
return sendJSON<{ capabilities: string[]; repos: GitRepo[] }>(`/api/v1/organizations/${organizationID}/integrations/probe`, 'POST', body, csrf)
return sendJSON<GitIntegration>(`/api/v1/integrations/${id}/test`, 'POST', {}, csrf)
return sendJSON<{ items: GitRepo[] }>(`/api/v1/integrations/${id}/sync`, 'POST', {}, csrf)
return sendJSON<unknown>(`/api/v1/integrations/${id}/disable`, 'POST', {}, csrf)
return sendJSON<unknown>(`/api/v1/integrations/${id}/import`, 'POST', body, csrf)
return sendJSON<{ items: { external_id: string; status: string }[] }>(`/api/v1/integrations/${id}/import`, 'POST', { items }, csrf)
return sendJSON<unknown>(`/api/v1/integrations/${id}/delete`, 'POST', { webhooks }, csrf)
return sendJSON<{ webhook_secret: string }>(`/api/v1/integrations/${id}/webhook/rotate`, 'POST', {}, csrf)
return sendJSON<unknown>(`/api/v1/integrations/${id}/webhook/repair`, 'POST', {}, csrf)
return sendJSON<{ binding: GitBinding; limitations: string[] }>(`/api/v1/organizations/${organizationID}/repositories`, 'POST', body, csrf)
return getJSON<{ items: GitDelivery[] }>(`/api/v1/integrations/${id}/deliveries`)
identity.ts
return sendJSON<{ user: User }>('/api/v1/auth/login', 'POST', { username, password, remember }, csrf)
return sendJSON<{ user: User }>('/api/v1/auth/bootstrap', 'POST', body, csrf)
return sendJSON<null>('/api/v1/auth/logout', 'POST', {}, csrf)
return sendJSON<{ user: User }>('/api/v1/auth/me', 'PATCH', { display_name: displayName }, csrf)
return sendJSON<{ user: User }>('/api/v1/auth/password', 'POST', { current_password: currentPassword, new_password: newPassword }, csrf)
return getJSON<{ items: SessionInfo[] }>('/api/v1/auth/sessions')
return sendJSON<null>(`/api/v1/auth/sessions/${id}/revoke`, 'POST', {}, csrf)
return getJSON<{ items: User[] }>('/api/v1/users')
return sendJSON<{ user: User; temporary_password: string }>('/api/v1/users', 'POST', body, csrf)
return sendJSON<null>(`/api/v1/users/${id}/${disable ? 'disable' : 'enable'}`, 'POST', {}, csrf)
return sendJSON<null>(`/api/v1/users/${id}/sessions/revoke`, 'POST', {}, csrf)
return getJSON<{ items: Organization[] }>('/api/v1/organizations')
return sendJSON<Organization>('/api/v1/organizations', 'POST', { name }, csrf)
return getJSON<{ organization: Organization; members: Member[] }>(`/api/v1/organizations/${id}`)
return sendJSON<null>(`/api/v1/organizations/${id}/members`, 'POST', { username, role }, csrf)
return sendJSON<null>(`/api/v1/organizations/${id}/members/${userID}`, 'PATCH', { role }, csrf)
return sendJSON<null>(`/api/v1/organizations/${id}/members/${userID}`, 'DELETE', {}, csrf)
return getJSON<{ items: Project[] }>('/api/v1/projects')
return sendJSON<Project>(`/api/v1/organizations/${organizationID}/projects`, 'POST', { name }, csrf)
return getJSON<{ project: Project; members: ProjectMember[] }>(`/api/v1/projects/${id}`)
return sendJSON<null>(`/api/v1/projects/${id}/members`, 'POST', { username, role }, csrf)
return sendJSON<null>(`/api/v1/projects/${id}/members/${userID}`, 'DELETE', {}, csrf)
logs.ts
return getJSON<LogPage>(`/api/v1/attempts/${attemptID}/logs?after=${after}`, signal)
return getJSON<JobDetail>(`/api/v1/jobs/${id}`)
return `/api/v1/attempts/${attemptID}/logs?download=1`
modules.ts
return getJSON<{ items: ModuleDescriptor[] }>('/api/v1/modules')
projectStorage.ts
return `/api/v1/projects/${encodeURIComponent(project)}/storage`
runners.ts
return getJSON<{ items: RunnerRecord[] }>(`/api/v1/organizations/${organizationID}/runners`)
return getJSON<RunnerRecord>(`/api/v1/runners/${id}`)
return getJSON<{ server_url: string; allow_http: boolean }>(`/api/v1/organizations/${organizationID}/runner-connection`)
return sendJSON<Enrollment>(`/api/v1/organizations/${organizationID}/runners`, 'POST', body, csrf)
return sendJSON<null>(`/api/v1/runners/${id}/${action}`, 'POST', {}, csrf)
return sendJSON<Pick<Enrollment, 'enrollment_token' | 'expires_at' | 'install'>>(`/api/v1/runners/${id}/enrollments`, 'POST', {}, csrf)
return sendJSON<null>(`/api/v1/runners/${id}`, 'DELETE', undefined, csrf)
states.ts
const base = `/api/v1/projects/${encodeURIComponent(project)}/terraform/state`
variables.ts
return getJSON<{ items: ProjectVariable[] }>(`/api/v1/projects/${projectID}/variables`)
return sendJSON<ProjectVariable>(`/api/v1/projects/${projectID}/variables`, 'POST', data, csrf)
return sendJSON<ProjectVariable>(`/api/v1/projects/${projectID}/variables/${id}`, 'PATCH', data, csrf)
return sendJSON<ProjectVariable>(`/api/v1/projects/${projectID}/variables/${id}/value`, 'PUT', { value }, csrf)
return sendJSON<null>(`/api/v1/projects/${projectID}/variables/${id}`, 'DELETE', {}, csrf)
```
