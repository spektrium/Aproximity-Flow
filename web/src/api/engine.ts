import { getJSON, sendJSON } from './client'
import type { components } from './schema'

export type JobRun = components['schemas']['PipelineJobRun']
export type PipelineRun = components['schemas']['PipelineRun']

export function listRuns(projectID: string, since?: Date) {
  const query = since ? `?summary=1&since=${encodeURIComponent(since.toISOString())}` : ''
  return getJSON<{ items: PipelineRun[] }>(`/api/v1/projects/${projectID}/pipelines${query}`)
}

export function getRun(id: string) {
  return getJSON<PipelineRun>(`/api/v1/pipelines/${id}`)
}

export function createRun(csrf: string, projectID: string, body: { inputs?: Record<string, unknown>; ref?: string; definition_id?: string; expected_sha?: string } = {}) {
  return sendJSON<PipelineRun>(`/api/v1/projects/${projectID}/pipelines`, 'POST', body, csrf)
}

export function cancelRun(csrf: string, id: string) {
  return sendJSON<null>(`/api/v1/pipelines/${id}/cancel`, 'POST', {}, csrf)
}

export function rerunPipeline(csrf: string, id: string, key: string, confirmUnknown: boolean) {
  return sendJSON<PipelineRun>(`/api/v1/pipelines/${id}/rerun`, 'POST', { confirm_unknown: confirmUnknown }, csrf, key)
}

export function retryJob(csrf: string, id: string, confirmUnknown = false) {
  return sendJSON<null>(`/api/v1/jobs/${id}/retry`, 'POST', { confirm_unknown: confirmUnknown }, csrf)
}

export function playJob(csrf: string, id: string) {
  return sendJSON<null>(`/api/v1/jobs/${id}/play`, 'POST', {}, csrf)
}
