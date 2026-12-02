export type ExampleView = 'ready' | 'loading' | 'empty' | 'error' | 'forbidden'
export type ScreenKind = 'dashboard' | 'table' | 'form' | 'analytics' | 'features' | 'lint' | 'health'

export interface FieldSpec {
  name: string
  labelKey: string
  type: 'text' | 'password' | 'url' | 'textarea'
  required?: boolean
  autocomplete?: string
}

export interface ColumnSpec {
  key: string
  labelKey: string
}

export interface CatalogSpec {
  id: string
  path: string
  titleKey: string
  kind: ScreenKind
  bare?: boolean
  crumbs: { labelKey: string; to?: string }[]
  columns?: ColumnSpec[]
  table?: 'projects' | 'pipelines' | 'jobs' | 'runners' | 'organizations' | 'integrations' | 'artifacts' | 'environments' | 'queue' | 'audit' | 'deliveries' | 'users' | 'schedules'
  fields?: FieldSpec[]
  submitKey?: string
  permission?: string
}

export const catalog: CatalogSpec[] = [
  { id: 'dashboard', path: '/', titleKey: 'preview.screens.dashboard', kind: 'dashboard', crumbs: [{ labelKey: 'preview.screens.dashboard' }] },
  {
    id: 'projects',
    path: '/projects',
    titleKey: 'preview.screens.projects',
    kind: 'table',
    table: 'projects',
    crumbs: [{ labelKey: 'preview.screens.projects' }],
    columns: [
      { key: 'name', labelKey: 'preview.columns.name' },
      { key: 'organization', labelKey: 'preview.columns.organization' },
      { key: 'status', labelKey: 'preview.columns.status' },
    ],
  },
  {
    id: 'pipelines',
    path: '/pipelines',
    titleKey: 'preview.screens.pipelines',
    kind: 'table',
    table: 'pipelines',
    crumbs: [{ labelKey: 'preview.screens.pipelines' }],
    columns: [
      { key: 'number', labelKey: 'preview.columns.number' },
      { key: 'title', labelKey: 'preview.columns.title' },
      { key: 'branch', labelKey: 'preview.columns.branch' },
      { key: 'status', labelKey: 'preview.columns.status' },
    ],
  },
  {
    id: 'jobs',
    path: '/jobs',
    titleKey: 'preview.screens.jobs',
    kind: 'table',
    table: 'jobs',
    crumbs: [{ labelKey: 'preview.screens.jobs' }],
    columns: [
      { key: 'name', labelKey: 'preview.columns.name' },
      { key: 'pipeline', labelKey: 'preview.columns.pipeline' },
      { key: 'status', labelKey: 'preview.columns.status' },
    ],
  },
  {
    id: 'runners',
    path: '/runners',
    titleKey: 'preview.screens.runners',
    kind: 'table',
    table: 'runners',
    crumbs: [{ labelKey: 'preview.screens.runners' }],
    columns: [
      { key: 'name', labelKey: 'preview.columns.name' },
      { key: 'labels', labelKey: 'preview.columns.labels' },
      { key: 'status', labelKey: 'preview.columns.status' },
    ],
  },
  {
    id: 'runnerNew',
    path: '/runners/new',
    titleKey: 'preview.screens.runnerNew',
    kind: 'form',
    permission: 'runners:write',
    submitKey: 'preview.actions.create',
    crumbs: [{ labelKey: 'preview.screens.runners', to: '/runners' }, { labelKey: 'preview.screens.runnerNew' }],
    fields: [
      { name: 'name', labelKey: 'preview.fields.name', type: 'text', required: true },
      { name: 'labels', labelKey: 'preview.fields.labels', type: 'text' },
    ],
  },
  {
    id: 'artifacts',
    path: '/artifacts',
    titleKey: 'preview.screens.artifacts',
    kind: 'table',
    table: 'artifacts',
    crumbs: [{ labelKey: 'preview.screens.artifacts' }],
    columns: [
      { key: 'name', labelKey: 'preview.columns.name' },
      { key: 'pipeline', labelKey: 'preview.columns.pipeline' },
      { key: 'size', labelKey: 'preview.columns.size' },
      { key: 'status', labelKey: 'preview.columns.status' },
    ],
  },
  {
    id: 'environments',
    path: '/environments',
    titleKey: 'preview.screens.environments',
    kind: 'table',
    table: 'environments',
    crumbs: [{ labelKey: 'preview.screens.environments' }],
    columns: [
      { key: 'name', labelKey: 'preview.columns.name' },
      { key: 'version', labelKey: 'preview.columns.version' },
      { key: 'status', labelKey: 'preview.columns.status' },
    ],
  },
  {
    id: 'schedules',
    path: '/schedules',
    titleKey: 'preview.screens.schedules',
    kind: 'table',
    table: 'schedules',
    crumbs: [{ labelKey: 'preview.screens.schedules' }],
    columns: [
      { key: 'name', labelKey: 'preview.columns.name' },
      { key: 'cron', labelKey: 'preview.columns.cron' },
      { key: 'state', labelKey: 'preview.columns.status' },
    ],
  },
  {
    id: 'lint',
    path: '/pipelines/templates',
    titleKey: 'preview.screens.lint',
    kind: 'lint',
    crumbs: [{ labelKey: 'preview.screens.pipelines', to: '/pipelines' }, { labelKey: 'preview.screens.lint' }],
  },
  { id: 'analytics', path: '/analytics', titleKey: 'preview.screens.analytics', kind: 'analytics', crumbs: [{ labelKey: 'preview.screens.analytics' }] },
  {
    id: 'queue',
    path: '/queue',
    titleKey: 'preview.screens.queue',
    kind: 'table',
    table: 'queue',
    crumbs: [{ labelKey: 'preview.screens.queue' }],
    columns: [
      { key: 'job', labelKey: 'preview.columns.job' },
      { key: 'project', labelKey: 'preview.columns.project' },
      { key: 'status', labelKey: 'preview.columns.status' },
    ],
  },
  {
    id: 'organizations',
    path: '/organizations',
    titleKey: 'preview.screens.organizations',
    kind: 'table',
    table: 'organizations',
    crumbs: [{ labelKey: 'preview.screens.organizations' }],
    columns: [
      { key: 'name', labelKey: 'preview.columns.name' },
      { key: 'projects', labelKey: 'preview.columns.projects' },
      { key: 'status', labelKey: 'preview.columns.status' },
    ],
  },
  {
    id: 'projectSettings',
    path: '/projects/:id/settings',
    titleKey: 'preview.screens.projectSettings',
    kind: 'form',
    permission: 'projects:write',
    submitKey: 'preview.actions.save',
    crumbs: [{ labelKey: 'preview.screens.projects', to: '/projects' }, { labelKey: 'preview.screens.projectSettings' }],
    fields: [
      { name: 'name', labelKey: 'preview.fields.name', type: 'text', required: true },
      { name: 'branch', labelKey: 'preview.fields.branch', type: 'text', required: true },
      { name: 'timeout', labelKey: 'preview.fields.timeout', type: 'text', required: true },
    ],
  },
  {
    id: 'users',
    path: '/admin/users',
    titleKey: 'preview.screens.users',
    kind: 'table',
    table: 'users',
    crumbs: [{ labelKey: 'preview.screens.users' }],
    columns: [
      { key: 'name', labelKey: 'preview.columns.name' },
      { key: 'email', labelKey: 'preview.columns.email' },
      { key: 'role', labelKey: 'preview.columns.role' },
      { key: 'status', labelKey: 'preview.columns.status' },
    ],
  },
  {
    id: 'integrations',
    path: '/admin/integrations',
    titleKey: 'preview.screens.integrations',
    kind: 'table',
    table: 'integrations',
    crumbs: [{ labelKey: 'preview.screens.integrations' }],
    columns: [
      { key: 'name', labelKey: 'preview.columns.name' },
      { key: 'kind', labelKey: 'preview.columns.kind' },
      { key: 'status', labelKey: 'preview.columns.status' },
    ],
  },
  {
    id: 'integrationNew',
    path: '/admin/integrations/new',
    titleKey: 'preview.screens.integrationNew',
    kind: 'form',
    permission: 'integrations:write',
    submitKey: 'preview.actions.save',
    crumbs: [{ labelKey: 'preview.screens.integrations', to: '/admin/integrations' }, { labelKey: 'preview.screens.integrationNew' }],
    fields: [
      { name: 'name', labelKey: 'preview.fields.name', type: 'text', required: true },
      { name: 'url', labelKey: 'preview.fields.url', type: 'url', required: true },
      { name: 'token', labelKey: 'preview.fields.token', type: 'password', required: true, autocomplete: 'new-password' },
    ],
  },
  {
    id: 'deliveries',
    path: '/admin/integrations/deliveries',
    titleKey: 'preview.screens.deliveries',
    kind: 'table',
    table: 'deliveries',
    crumbs: [{ labelKey: 'preview.screens.integrations', to: '/admin/integrations' }, { labelKey: 'preview.screens.deliveries' }],
    columns: [
      { key: 'time', labelKey: 'preview.columns.time' },
      { key: 'event', labelKey: 'preview.columns.event' },
      { key: 'target', labelKey: 'preview.columns.target' },
      { key: 'status', labelKey: 'preview.columns.status' },
    ],
  },
  {
    id: 'audit',
    path: '/admin/audit',
    titleKey: 'preview.screens.audit',
    kind: 'table',
    table: 'audit',
    crumbs: [{ labelKey: 'preview.screens.audit' }],
    columns: [
      { key: 'time', labelKey: 'preview.columns.time' },
      { key: 'actor', labelKey: 'preview.columns.actor' },
      { key: 'action', labelKey: 'preview.columns.action' },
      { key: 'object', labelKey: 'preview.columns.object' },
    ],
  },
  { id: 'features', path: '/admin/features', titleKey: 'preview.screens.features', kind: 'features', crumbs: [{ labelKey: 'preview.screens.features' }] },
  { id: 'health', path: '/admin/health', titleKey: 'preview.screens.health', kind: 'health', crumbs: [{ labelKey: 'preview.screens.health' }] },
  {
    id: 'profile',
    path: '/profile',
    titleKey: 'preview.screens.profile',
    kind: 'form',
    submitKey: 'preview.actions.save',
    crumbs: [{ labelKey: 'preview.screens.profile' }],
    fields: [
      { name: 'name', labelKey: 'preview.fields.displayName', type: 'text', required: true },
    ],
  },
  {
    id: 'login',
    path: '/login',
    titleKey: 'preview.screens.login',
    kind: 'form',
    bare: true,
    submitKey: 'preview.actions.signIn',
    crumbs: [{ labelKey: 'preview.screens.login' }],
    fields: [
      { name: 'email', labelKey: 'preview.fields.email', type: 'text', required: true, autocomplete: 'username' },
      { name: 'password', labelKey: 'preview.fields.password', type: 'password', required: true, autocomplete: 'current-password' },
    ],
  },
  {
    id: 'setup',
    path: '/setup',
    titleKey: 'preview.screens.setup',
    kind: 'form',
    bare: true,
    submitKey: 'preview.actions.createAdmin',
    crumbs: [{ labelKey: 'preview.screens.setup' }],
    fields: [
      { name: 'email', labelKey: 'preview.fields.email', type: 'text', required: true },
      { name: 'password', labelKey: 'preview.fields.password', type: 'password', required: true, autocomplete: 'new-password' },
      { name: 'confirm', labelKey: 'preview.fields.confirm', type: 'password', required: true, autocomplete: 'new-password' },
    ],
  },
]

export const navigation = [
  { to: '/', labelKey: 'preview.screens.dashboard', group: 'workspace' },
  { to: '/projects', labelKey: 'preview.screens.projects', group: 'workspace' },
  { to: '/pipelines', labelKey: 'preview.screens.pipelines', group: 'workspace' },
  { to: '/jobs', labelKey: 'preview.screens.jobs', group: 'workspace' },
  { to: '/runners', labelKey: 'preview.screens.runners', group: 'delivery' },
  { to: '/artifacts', labelKey: 'preview.screens.artifacts', group: 'delivery' },
  { to: '/environments', labelKey: 'preview.screens.environments', group: 'delivery' },
  { to: '/schedules', labelKey: 'preview.screens.schedules', group: 'delivery' },
  { to: '/queue', labelKey: 'preview.screens.queue', group: 'delivery' },
  { to: '/organizations', labelKey: 'preview.screens.organizations', group: 'admin' },
  { to: '/admin/users', labelKey: 'preview.screens.users', group: 'admin' },
  { to: '/admin/integrations', labelKey: 'preview.screens.integrations', group: 'admin' },
  { to: '/admin/audit', labelKey: 'preview.screens.audit', group: 'admin' },
  { to: '/admin/features', labelKey: 'preview.screens.features', group: 'admin' },
  { to: '/admin/health', labelKey: 'preview.screens.health', group: 'admin' },
  { to: '/profile', labelKey: 'preview.screens.profile', group: 'admin' },
] as const

export const palette = [
  ...catalog.map((screen) => ({ path: screen.path.includes(':') ? '/projects/web/settings' : screen.path, titleKey: screen.titleKey })),
  { path: '/pipelines/1487', titleKey: 'preview.screens.pipeline' },
  { path: '/jobs/test', titleKey: 'preview.screens.job' },
  { path: '/runners/local-1', titleKey: 'preview.screens.runner' },
]

export function exampleView(value: unknown): ExampleView {
  if (value === 'loading' || value === 'empty' || value === 'error' || value === 'forbidden') return value
  return 'ready'
}
