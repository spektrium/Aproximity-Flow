import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import ArtifactsView from '../pages/ArtifactsView.vue'
import HomeView from '../pages/HomeView.vue'
import LoginView from '../pages/LoginView.vue'
import PipelinesView from '../pages/PipelinesView.vue'
import OrganizationView from '../pages/OrganizationView.vue'
import OrganizationsView from '../pages/OrganizationsView.vue'
import ProfileView from '../pages/ProfileView.vue'
import ProjectSettingsView from '../pages/ProjectSettingsView.vue'
import ProjectsView from '../pages/ProjectsView.vue'
import SchedulesView from '../pages/SchedulesView.vue'
import SetupView from '../pages/SetupView.vue'
import SystemStatus from '../pages/SystemStatus.vue'
import UnavailableView from '../pages/UnavailableView.vue'

export const routes: RouteRecordRaw[] = [
  { path: '/', name: 'home', component: HomeView },
  { path: '/system', redirect: '/admin/system' },
  { path: '/admin', name: 'admin', component: SystemStatus },
  { path: '/admin/system', name: 'status', component: SystemStatus },
  { path: '/admin/audit', name: 'audit', component: () => import('../pages/AuditView.vue') },
  { path: '/admin/organizations', name: 'admin-organizations', component: OrganizationsView },
  { path: '/admin/organizations/:id', name: 'admin-organization', component: OrganizationView },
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
  { path: '/secret-providers', name: 'secret-providers', component: () => import('../pages/SecretProvidersView.vue') },
  { path: '/secret-providers/new', name: 'secret-provider-new', component: () => import('../pages/NewSecretProviderView.vue') },
  { path: '/secret-providers/:id', name: 'secret-provider-detail', component: () => import('../pages/SecretProviderDetailView.vue') },
  { path: '/admin/secret-providers/network', name: 'secret-provider-network', component: () => import('../pages/SecretProviderNetworkView.vue') },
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
  { path: '/projects/new', name: 'project-new', component: () => import('../pages/NewProjectView.vue') },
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
