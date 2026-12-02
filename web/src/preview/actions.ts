export type JobStatus = 'success' | 'failure' | 'running' | 'pending' | 'canceled' | 'skipped' | 'blocked'

export interface Job {
  id: string
  name: string
  status: JobStatus
  dependsOn: string[]
  manual: boolean
  duration: string
  agent: string
  log: string
}

export interface Run {
  revision: number
  status: JobStatus
  project: string
  organization: string
  number: number
  title: string
  branch: string
  sha: string
  author: string
  trigger: string
  startedAt: string
  duration: string
  jobs: Job[]
}

export type Role = 'operator' | 'reader'
export type ActionCode = 'forbidden' | 'conflict' | 'invalid_state'
export type ActionResult = { ok: true; run: Run } | { ok: false; code: ActionCode }

const writePermissions = [
  'pipelines:read',
  'pipelines:write',
  'pipelines:cancel',
  'runners:write',
  'integrations:write',
  'identity:write',
  'projects:write',
  'audit:read',
]

export function can(role: Role, permission: string) {
  if (role === 'operator') return writePermissions.includes(permission)
  return permission.endsWith(':read') && writePermissions.includes(permission)
}

function rejected(code: ActionCode): ActionResult {
  return { ok: false, code }
}

function copied(run: Run, status: JobStatus, jobs: Job[]): Run {
  return { ...run, revision: run.revision + 1, status, jobs: jobs.map((job) => ({ ...job })) }
}

export function retryRun(run: Run, role: Role, serverRevision: number): ActionResult {
  if (!can(role, 'pipelines:write')) return rejected('forbidden')
  if (run.revision !== serverRevision) return rejected('conflict')
  if (run.status !== 'failure' && run.status !== 'canceled') return rejected('invalid_state')
  return { ok: true, run: copied(run, 'pending', run.jobs) }
}

export function cancelRun(run: Run, role: Role, serverRevision: number): ActionResult {
  if (!can(role, 'pipelines:cancel')) return rejected('forbidden')
  if (run.revision !== serverRevision) return rejected('conflict')
  if (run.status !== 'running' && run.status !== 'pending') return rejected('invalid_state')
  const jobs = run.jobs.map((job) => (
    job.status === 'running' || job.status === 'pending' ? { ...job, status: 'canceled' as const } : job
  ))
  return { ok: true, run: copied(run, 'canceled', jobs) }
}

export function runManual(run: Run, jobId: string, role: Role, serverRevision: number): ActionResult {
  if (!can(role, 'pipelines:write')) return rejected('forbidden')
  if (run.revision !== serverRevision) return rejected('conflict')
  const job = run.jobs.find((item) => item.id === jobId)
  if (!job?.manual) return rejected('invalid_state')
  if (job.status === 'running' || job.status === 'success') return rejected('invalid_state')
  const waiting = job.dependsOn.some((id) => run.jobs.find((item) => item.id === id)?.status !== 'success')
  if (waiting) return rejected('invalid_state')
  const jobs = run.jobs.map((item) => (item.id === jobId ? { ...item, status: 'pending' as const } : item))
  return { ok: true, run: copied(run, run.status, jobs) }
}

export function delay(ms: number) {
  return new Promise<void>((resolve) => {
    setTimeout(resolve, ms)
  })
}
