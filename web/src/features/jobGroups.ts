export interface GroupableJob {
  id: string
  name: string
  stage: string
  status: string
  optional?: boolean
  play_blocked?: string
  group?: string
  group_key?: string
  logical_name?: string
  instance_key?: string
  display_name?: string
  environment?: string
  matrix?: Record<string, string>
  needs?: string[]
}

export interface ClusterRow<T extends GroupableJob> {
  kind: 'job' | 'group'
  key: string
  name: string
  jobs: T[]
}

export const frame = { inset: 7, title: 22, top: 9, card: 48, gap: 6, port: 20 }
export const dagJobSpan = frame.card + frame.gap
export const memberHeight = 36
export const visibleMembers = 6

export function clusterKey(job: GroupableJob): string | null {
  if (job.group_key) return job.group_key
  if (job.group) return `${job.stage}/${job.group}`
  if (job.logical_name) return `${job.stage}/matrix/${job.logical_name}`
  return null
}

export function jobMatches(job: GroupableJob, query: string, status: string): boolean {
  if (status && job.status !== status) return false
  const needle = query.trim().toLocaleLowerCase()
  if (!needle) return true
  const parts = [job.name, job.logical_name, job.instance_key, job.group, job.display_name, job.environment]
  if (job.matrix) parts.push(...Object.values(job.matrix))
  return parts.some(part => part?.toLocaleLowerCase().includes(needle))
}

export function stageRows<T extends GroupableJob>(jobs: T[], query: string, status: string): ClusterRow<T>[] {
  const visible = jobs.filter(job => jobMatches(job, query, status))
  const counts = new Map<string, number>()
  for (const job of visible) {
    const key = clusterKey(job)
    if (key) counts.set(key, (counts.get(key) ?? 0) + 1)
  }
  const rows: ClusterRow<T>[] = []
  const groups = new Map<string, ClusterRow<T>>()
  for (const job of visible) {
    const key = clusterKey(job)
    if (!key || (counts.get(key) ?? 0) < 2) {
      rows.push({ kind: 'job', key: job.id, name: job.display_name || job.name, jobs: [job] })
      continue
    }
    const existing = groups.get(key)
    if (existing) {
      existing.jobs.push(job)
      continue
    }
    const row: ClusterRow<T> = { kind: 'group', key, name: job.group || job.logical_name || job.name, jobs: [job] }
    groups.set(key, row)
    rows.push(row)
  }
  return rows
}

export function dependencyDepth(jobs: { name: string; needs?: string[] }[]): Map<string, number> {
  const byName = new Map(jobs.map(job => [job.name, job]))
  const depth = new Map<string, number>()
  const visiting = new Set<string>()
  function walk(name: string): number {
    const known = depth.get(name)
    if (known !== undefined) return known
    if (visiting.has(name)) return 0
    visiting.add(name)
    const job = byName.get(name)
    let value = 0
    for (const need of job?.needs ?? []) {
      if (byName.has(need)) value = Math.max(value, walk(need) + 1)
    }
    visiting.delete(name)
    depth.set(name, value)
    return value
  }
  for (const job of jobs) walk(job.name)
  return depth
}

export function dagColumns<T extends GroupableJob>(jobs: T[], query: string, status: string, keepContext = false): { level: number; rows: ClusterRow<T>[] }[] {
  const depth = dependencyDepth(jobs)
  const buckets = new Map<number, T[]>()
  for (const job of jobs) {
    const column = depth.get(job.name) ?? 0
    const list = buckets.get(column) ?? []
    list.push(job)
    buckets.set(column, list)
  }
  return [...buckets.keys()].sort((a, b) => a - b).map(column => ({
    level: column + 1,
    rows: stageRows(buckets.get(column) ?? [], keepContext ? '' : query, keepContext ? '' : status),
  })).filter(column => column.rows.length)
}

export function aggregate(jobs: GroupableJob[]) {
  const counts = { passed: 0, running: 0, failed: 0, manual: 0, pending: 0, canceled: 0, skipped: 0, unknown: 0, blocked: 0 }
  for (const job of jobs) {
    switch (job.status) {
      case 'succeeded': counts.passed += 1; break
      case 'running':
      case 'leased': counts.running += 1; break
      case 'approval_expired':
      case 'approval_rejected':
      case 'failed': counts.failed += 1; break
      case 'manual': counts.manual += 1; break
      case 'canceled': counts.canceled += 1; break
      case 'skipped': counts.skipped += 1; break
      case 'unknown':
      case 'lost': counts.unknown += 1; break
      case 'waiting_lock':
      case 'awaiting_approval':
      case 'blocked': counts.blocked += 1; break
      default: counts.pending += 1; break
    }
  }
  let tone = 'queued'
  if (counts.running) tone = 'running'
  else if (counts.unknown) tone = 'unknown'
  else if (counts.failed) tone = 'failed'
  else if (counts.canceled) tone = 'canceled'
  else if (counts.manual) tone = 'manual'
  else if (counts.blocked) tone = 'blocked'
  else if (counts.pending) tone = 'queued'
  else if (counts.passed > 0 && counts.skipped === 0 && counts.passed === jobs.length) tone = 'succeeded'
  else if (counts.skipped) tone = 'skipped'
  return { tone, counts }
}

// Only the visible part of a clipped row is a valid endpoint. Hidden
// dependencies terminate at labelled ports above or below the scroll area.
export function memberCenter(index: number, count: number, scroll: number) {
  const port = count > visibleMembers ? frame.port : 0
  const height = Math.min(count, visibleMembers) * memberHeight
  const top = index * memberHeight - scroll
  if (top + memberHeight <= 0) return port / 2
  if (top >= height) return port + height + port / 2
  return port + (Math.max(0, top) + Math.min(height, top + memberHeight)) / 2
}

export function rowSpan(kind: 'job' | 'group', count: number, open: boolean, span = dagJobSpan) {
  if (kind === 'job' || !open) return span
  return span + Math.min(count, visibleMembers) * memberHeight + (count > visibleMembers ? 2 * frame.port : 0)
}

export type PlayOutcome = 'accepted' | 'skipped' | 'denied' | 'conflict' | 'uncertain'
export type PlayReport = { id: string; name: string; outcome: PlayOutcome }[]

// Snapshot the confirmed IDs. Limit concurrent writes against the same run
// and never automatically repeat a request whose response may have been lost.
export async function playVisible(
  ids: string[], jobs: GroupableJob[], play: (id: string) => Promise<{ status: number }>, active: () => boolean,
): Promise<PlayReport> {
  const byID = new Map(jobs.map(job => [job.id, job]))
  const results: PlayReport = [...new Set(ids)].map(id => ({ id, name: byID.get(id)?.name ?? id, outcome: 'skipped' }))
  let cursor = 0
  async function worker() {
    while (cursor < results.length && active()) {
      const row = results[cursor++]
      const job = byID.get(row.id)
      if (!job || job.status !== 'manual' || job.play_blocked) continue
      try {
        const { status } = await play(row.id)
        row.outcome = status === 204 ? 'accepted' : status === 409 ? 'conflict'
          : status >= 400 && status < 500 ? 'denied' : 'uncertain'
      } catch {
        row.outcome = 'uncertain'
      }
    }
  }
  await Promise.all(Array.from({ length: Math.min(4, results.length) }, worker))
  return results
}
