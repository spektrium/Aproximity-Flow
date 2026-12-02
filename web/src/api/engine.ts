import { getJSON, sendJSON } from './client'

export interface Attempt {
  id: string
  number: number
  status: string
  fencing_epoch: number
  result?: string
}

export interface JobRun {
  id: string
  name: string
  stage: string
  status: string
  manual: boolean
  optional: boolean
  allow_failure: boolean
  needs: string[]
  cancel_requested: boolean
  attempts: Attempt[]
}

export interface PipelineRun {
  id: string
  project_id: string
  number: number
  status: string
  cancel_requested: boolean
  created_at: string
  finished_at?: string
  jobs: JobRun[]
}

export function listRuns(projectID: string) {
  return getJSON<{ items: PipelineRun[] }>(`/api/v1/projects/${projectID}/pipelines`)
}

export function getRun(id: string) {
  return getJSON<PipelineRun>(`/api/v1/pipelines/${id}`)
}

export function createRun(csrf: string, projectID: string, protectedRun = false) {
  return sendJSON<PipelineRun>(`/api/v1/projects/${projectID}/pipelines`, 'POST', { protected: protectedRun }, csrf)
}

export function cancelRun(csrf: string, id: string) {
  return sendJSON<null>(`/api/v1/pipelines/${id}/cancel`, 'POST', {}, csrf)
}

export function retryJob(csrf: string, id: string) {
  return sendJSON<null>(`/api/v1/jobs/${id}/retry`, 'POST', {}, csrf)
}

export function playJob(csrf: string, id: string) {
  return sendJSON<null>(`/api/v1/jobs/${id}/play`, 'POST', {}, csrf)
}
