import type { Run } from './actions'

export interface TableRow {
  id: string
  href?: string
  cells: Record<string, string>
}

export interface FixtureUser {
  id: string
  name: string
  email: string
  role: string
  status: string
}

export interface FixtureSchedule {
  id: string
  name: string
  cron: string
  state: string
}

export function freshRun(): Run {
  return {
    revision: 7,
    status: 'running',
    project: 'web',
    organization: 'platform',
    number: 1487,
    title: 'Fix readiness probe timeout',
    branch: 'main',
    sha: 'a1b2c3d4e5f6',
    author: 'ada',
    trigger: 'push',
    startedAt: '2026-12-02T09:14:00Z',
    duration: '4m 12s',
    jobs: [
      {
        id: 'lint',
        name: 'lint',
        status: 'success',
        dependsOn: [],
        manual: false,
        duration: '38s',
        agent: 'local-1',
        log: 'lint\nno issues\n',
      },
      {
        id: 'test',
        name: 'test',
        status: 'running',
        dependsOn: ['lint'],
        manual: false,
        duration: '2m 04s',
        agent: 'local-1',
        log: 'go test ./...\n--- running TestReady\n',
      },
      {
        id: 'publish',
        name: 'publish',
        status: 'blocked',
        dependsOn: ['test'],
        manual: true,
        duration: '—',
        agent: '—',
        log: '',
      },
      {
        id: 'notify',
        name: 'notify',
        status: 'blocked',
        dependsOn: ['lint'],
        manual: true,
        duration: '—',
        agent: '—',
        log: '',
      },
    ],
  }
}

export const projects: TableRow[] = [
  { id: 'web', href: '/projects/web/settings', cells: { name: 'web', organization: 'platform', status: 'running' } },
  { id: 'docs', href: '/projects/docs/settings', cells: { name: 'docs', organization: 'platform', status: 'success' } },
]

export const pipelines: TableRow[] = [
  { id: '1487', href: '/pipelines/1487', cells: { number: '1487', title: 'Fix readiness probe timeout', branch: 'main', status: 'running' } },
  { id: '1486', cells: { number: '1486', title: 'Update status copy', branch: 'main', status: 'success' } },
]

export const jobs: TableRow[] = [
  { id: 'test', href: '/jobs/test', cells: { name: 'test', pipeline: '1487', status: 'running' } },
  { id: 'lint', href: '/jobs/lint', cells: { name: 'lint', pipeline: '1487', status: 'success' } },
]

export const runners: TableRow[] = [
  { id: 'local-1', href: '/runners/local-1', cells: { name: 'local-1', labels: 'docker, linux', status: 'online' } },
]

export const organizations: TableRow[] = [
  { id: 'platform', cells: { name: 'platform', projects: '2', status: 'active' } },
]

export const integrations: TableRow[] = [
  { id: 'forgejo', href: '/admin/integrations/deliveries', cells: { name: 'forgejo', kind: 'forgejo', status: 'success' } },
]

export const artifacts: TableRow[] = [
  { id: 'report', cells: { name: 'test-report', pipeline: '1486', size: '18 KB', status: 'success' } },
]

export const environments: TableRow[] = [
  { id: 'staging', cells: { name: 'staging', version: '1486', status: 'success' } },
]

export const queue: TableRow[] = [
  { id: 'q1', cells: { job: 'publish', project: 'web', status: 'blocked' } },
]

export const audit: TableRow[] = [
  { id: 'a1', cells: { time: '09:14', actor: 'ada', action: 'pipeline.start', object: 'web#1487' } },
]

export const deliveries: TableRow[] = [
  { id: 'd1', cells: { time: '09:14', event: 'pipeline.started', target: 'alerts', status: 'success' } },
]

export const users: FixtureUser[] = [
  { id: 'ada', name: 'Ada', email: 'ada@example.com', role: 'owner', status: 'active' },
]

export const schedules: FixtureSchedule[] = [
  { id: 'nightly', name: 'nightly', cron: '0 2 * * *', state: 'active' },
]

export const activity = [
  { id: '1', time: '09:14', text: 'push by ada' },
  { id: '2', time: '09:14', text: 'lint succeeded' },
  { id: '3', time: '09:16', text: 'test started' },
]

export const lintSample = `steps:
  - name: test
    image: debian:bookworm-slim
    commands:
      - go test ./...
`

export const previewToken = 'preview-token-not-a-secret'
