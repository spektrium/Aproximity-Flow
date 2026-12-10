import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import ArtifactsView from '../pages/ArtifactsView.vue'
import EnvironmentsView from '../pages/EnvironmentsView.vue'
import InfrastructureView from '../pages/InfrastructureView.vue'
import ConfigurationView from '../pages/ConfigurationView.vue'
import DeliveriesView from '../pages/DeliveriesView.vue'
import HomeView from '../pages/HomeView.vue'
import DistributionView from '../pages/DistributionView.vue'
import ImportProjectView from '../pages/ImportProjectView.vue'
import IntegrationDetailView from '../pages/IntegrationDetailView.vue'
import IntegrationsView from '../pages/IntegrationsView.vue'
import NewIntegrationView from '../pages/NewIntegrationView.vue'
import LoginView from '../pages/LoginView.vue'
import ModulesView from '../pages/ModulesView.vue'
import PipelinesView from '../pages/PipelinesView.vue'
import OrganizationView from '../pages/OrganizationView.vue'
import OrganizationsView from '../pages/OrganizationsView.vue'
import ProfileView from '../pages/ProfileView.vue'
import ProjectSettingsView from '../pages/ProjectSettingsView.vue'
import ProjectsView from '../pages/ProjectsView.vue'
import RunnersView from '../pages/RunnersView.vue'
import SetupView from '../pages/SetupView.vue'
import SystemStatus from '../pages/SystemStatus.vue'
import UnavailableView from '../pages/UnavailableView.vue'
import UsersView from '../pages/UsersView.vue'

export const routes: RouteRecordRaw[] = [
  { path: '/', name: 'home', component: HomeView },
  { path: '/system', name: 'status', component: SystemStatus },
  { path: '/login', name: 'login', component: LoginView },
  { path: '/setup', name: 'setup', component: SetupView },
  { path: '/profile', name: 'profile', component: ProfileView },
  { path: '/admin/users', name: 'users', component: UsersView },
  { path: '/admin/integrations', name: 'integrations', component: IntegrationsView },
  { path: '/admin/integrations/new', name: 'integration-new', component: NewIntegrationView },
  { path: '/admin/integrations/:id/deliveries', name: 'deliveries', component: DeliveriesView },
  { path: '/admin/integrations/:id', name: 'integration-detail', component: IntegrationDetailView },
  { path: '/admin/distribution', name: 'distribution', component: DistributionView },
  { path: '/organizations', name: 'organizations', component: OrganizationsView },
  { path: '/organizations/:id', name: 'organization', component: OrganizationView },
  { path: '/projects', name: 'projects', component: ProjectsView },
  { path: '/projects/import', name: 'project-import', component: ImportProjectView },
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
  { path: '/configuration', name: 'configuration', component: ConfigurationView },
  { path: '/modules', name: 'modules', component: ModulesView },
  { path: '/pipelines', name: 'pipelines', component: PipelinesView },
  { path: '/pipelines/:id', name: 'pipeline', component: () => import('../pages/PipelineDetailView.vue') },
  { path: '/jobs/:id', name: 'job', component: () => import('../pages/JobView.vue') },
  { path: '/artifacts', name: 'artifacts', component: ArtifactsView },
  { path: '/project-storage', name: 'project-storage', component: () => import('../pages/ProjectStorageView.vue') },
  { path: '/infrastructure/states', name: 'infrastructure-states', component: () => import('../pages/InfrastructureStatesView.vue') },
  { path: '/environments', name: 'environments', component: EnvironmentsView },
  { path: '/admin/infrastructure', name: 'infrastructure', component: InfrastructureView },
  { path: '/runners', name: 'runners', component: RunnersView },
  { path: '/runners/new', name: 'runner-new', component: RunnersView },
  { path: '/runners/:id', name: 'runner-detail', component: RunnersView },
  { path: '/:pathMatch(.*)*', name: 'unavailable', component: UnavailableView },
]

export function createAppRouter(history = createWebHistory()) {
  const router = createRouter({ history, routes })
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
