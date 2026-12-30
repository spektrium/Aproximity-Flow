import { getJSON } from './client'
import type { PipelineRun } from './engine'

export type HistoryRun = PipelineRun & { project_name?: string; job_count?: number }
export type DailyRuns = { date: string; succeeded: number; failed: number; other: number; seconds: number; finished: number }
export type AttentionItem = {
  id: string
  project_id: string
  project_name: string
  run_id: string
  run_number: number
  run_name: string
  job_id: string
  job_name: string
  status: string
  reason: string
  can_act: boolean
  created_at: string
}

export async function listOrganizationHistory(organizationID: string, params: URLSearchParams) {
  return getJSON<{ items: HistoryRun[]; has_more: boolean; activity?: DailyRuns[] }>(`/api/v1/organizations/${organizationID}/pipelines?${params}`)
}

const count = (value: number) => Number.isSafeInteger(value) && value >= 0
const text = (value: unknown) => typeof value === 'string' && value.length > 0
const timestamp = (value: string) => text(value) && Number.isFinite(Date.parse(value))

export function validActivity(rows: DailyRuns[], first: number, days: number) {
  const dates = new Set<string>()
  return Array.isArray(rows) && rows.every(row => {
    if (!row || !timestamp(row.date) || new Date(row.date).toISOString().slice(0, 10) !== row.date) return false
    const time = Date.parse(row.date)
    if (time < first || time >= first + days * 86400000 || dates.has(row.date)) return false
    dates.add(row.date)
    return [row.succeeded, row.failed, row.other, row.finished].every(count) && Number.isFinite(row.seconds)
  })
}

export async function listAccessibleHistory(_organizationIDs: string[], params: URLSearchParams, signal?: AbortSignal) {
  const query = params.size ? '?' + params : ''
  const response = await getJSON<{ items: HistoryRun[]; has_more: boolean; activity?: DailyRuns[]; active?: number; range_start?: string }>('/api/v1/pipelines' + query, signal)
  const { body } = response
  if (response.status !== 200) return { status: response.status, items: [], more: false, body }
  if (!Array.isArray(body?.items) || typeof body.has_more !== 'boolean' || !body.items.every(run =>
    run && text(run.id) && text(run.project_id) && text(run.project_name) && count(run.number) &&
    text(run.status) && timestamp(run.created_at) && (run.finished_at === undefined || timestamp(run.finished_at)) &&
    [run.name, run.sha, run.ref].every(value => value === undefined || typeof value === 'string')
  )) throw new Error('invalid_response')
  return { status: 200, items: body.items, more: body.has_more, body }
}

export async function listAttention(page = 1, project = '', mine = false, reason = '', signal?: AbortSignal) {
  const params = new URLSearchParams({ page: String(page) })
  if (project) params.set('project', project)
  if (mine) params.set('mine', '1')
  if (reason) params.set('reason', reason)
  const response = await getJSON<{ items: AttentionItem[]; has_more: boolean; total: number }>(`/api/v1/attention?${params}`, signal)
  const { body } = response
  if (response.status === 200 && (!Array.isArray(body?.items) || !count(body.total) ||
    typeof body.has_more !== 'boolean' || body.total < body.items.length || !body.items.every(item =>
      item && [item.id, item.run_id, item.job_id, item.project_id, item.project_name, item.status].every(text) &&
      typeof item.job_name === 'string' && typeof item.run_name === 'string' && count(item.run_number) &&
      ['manual', 'approval', 'unknown', 'failed'].includes(item.reason) && typeof item.can_act === 'boolean' && timestamp(item.created_at)
    ))) throw new Error('invalid_response')
  return response
}

export async function searchWorkspace(q: string, signal?: AbortSignal) {
  return getJSON<{ items: { kind: string; id: string; project_id: string; label: string; path?: string }[] }>(`/api/v1/search?q=${encodeURIComponent(q)}`, signal)
}

export function duplicateProjectNames(projects: { name: string }[]) {
  const counts = new Map<string, number>()
  for (const project of projects) counts.set(project.name, (counts.get(project.name) ?? 0) + 1)
  return new Set([...counts.entries()].filter(([, count]) => count > 1).map(([name]) => name))
}
