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

export async function listAccessibleHistory(_organizationIDs: string[], params: URLSearchParams, signal?: AbortSignal) {
  const response = await getJSON<{ items: HistoryRun[]; has_more: boolean; activity?: DailyRuns[]; active?: number }>(`/api/v1/pipelines?${params}`, signal)
  if (response.status !== 200) {
    return { status: response.status, items: [] as HistoryRun[], more: false, activity: [] as DailyRuns[], active: undefined as number | undefined, body: response.body }
  }
  return {
    status: 200,
    items: response.body.items ?? [],
    more: Boolean(response.body.has_more),
    activity: response.body.activity ?? [],
    active: response.body.active,
  }
}

export async function listAttention(page = 1, project = '', mine = false, reason = '') {
  const params = new URLSearchParams({ page: String(page) })
  if (project) params.set('project', project)
  if (mine) params.set('mine', '1')
  if (reason) params.set('reason', reason)
  return getJSON<{ items: AttentionItem[]; has_more: boolean; total: number }>(`/api/v1/attention?${params}`)
}

export async function searchWorkspace(q: string, signal?: AbortSignal) {
  return getJSON<{ items: { kind: string; id: string; project_id: string; label: string; path?: string }[] }>(`/api/v1/search?q=${encodeURIComponent(q)}`, signal)
}

export function duplicateProjectNames(projects: { name: string }[]) {
  const counts = new Map<string, number>()
  for (const project of projects) counts.set(project.name, (counts.get(project.name) ?? 0) + 1)
  return new Set([...counts.entries()].filter(([, count]) => count > 1).map(([name]) => name))
}
