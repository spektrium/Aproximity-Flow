import { getJSON } from './client'
import type { PipelineRun } from './engine'

export type HistoryRun = PipelineRun & { project_name?: string; job_count?: number }
export type DailyRuns = { date: string; succeeded: number; failed: number; other: number; seconds: number; finished: number }

export async function listOrganizationHistory(organizationID: string, params: URLSearchParams) {
  return getJSON<{ items: HistoryRun[]; has_more: boolean; activity?: DailyRuns[] }>(`/api/v1/organizations/${organizationID}/pipelines?${params}`)
}

export async function listAccessibleHistory(organizationIDs: string[], params: URLSearchParams) {
  const unique = [...new Set(organizationIDs.filter(Boolean))]
  if (!unique.length) return { status: 200, items: [] as HistoryRun[], more: false, activity: [] as DailyRuns[] }
  const pages = await Promise.all(unique.map(id => listOrganizationHistory(id, params)))
  const failed = pages.find(page => page.status !== 200)
  if (failed) return { status: failed.status, items: [] as HistoryRun[], more: false, activity: [] as DailyRuns[], body: failed.body }
  const items = pages.flatMap(page => page.body.items ?? []).sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at))
  const activity = mergeActivity(pages.flatMap(page => page.body.activity ?? []))
  return { status: 200, items, more: pages.some(page => page.body.has_more), activity }
}

function mergeActivity(rows: DailyRuns[]) {
  const byDate = new Map<string, DailyRuns>()
  for (const row of rows) {
    const current = byDate.get(row.date) ?? { date: row.date, succeeded: 0, failed: 0, other: 0, seconds: 0, finished: 0 }
    current.succeeded += row.succeeded
    current.failed += row.failed
    current.other += row.other
    current.seconds += row.seconds
    current.finished += row.finished
    byDate.set(row.date, current)
  }
  return [...byDate.values()].sort((a, b) => a.date.localeCompare(b.date))
}

export function duplicateProjectNames(projects: { name: string }[]) {
  const counts = new Map<string, number>()
  for (const project of projects) counts.set(project.name, (counts.get(project.name) ?? 0) + 1)
  return new Set([...counts.entries()].filter(([, count]) => count > 1).map(([name]) => name))
}
