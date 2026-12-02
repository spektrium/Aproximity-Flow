import { getJSON, sendJSON } from './client'
import { apiCode, fieldNames } from './identity'

export interface PipelineJob {
  name: string
  stage: string
  image: string
  tags: string[]
  timeout_seconds: number
  needs: string[]
  manual: boolean
  optional: boolean
  allow_failure: boolean
  steps: { name: string; run: string }[]
  artifacts: string[]
}

export interface PipelineWarning {
  code: string
  message: string
  job?: string
}

export interface PipelineSnapshot {
  compiler_version: string
  name: string
  stages: string[]
  jobs: PipelineJob[]
  warnings: PipelineWarning[]
  digest: string
}

export interface PipelineRecord {
  id: string
  project_id: string
  source: string
  snapshot: PipelineSnapshot
  created_at: string
}

export { apiCode, fieldNames }

export function lintPipeline(csrf: string, projectID: string, source: string) {
  return sendJSON<{ snapshot: PipelineSnapshot }>(`/api/v1/projects/${projectID}/pipeline/lint`, 'POST', { source }, csrf)
}

export function savePipeline(csrf: string, projectID: string, source: string) {
  return sendJSON<PipelineRecord>(`/api/v1/projects/${projectID}/pipeline`, 'POST', { source }, csrf)
}

export function latestPipeline(projectID: string) {
  return getJSON<PipelineRecord>(`/api/v1/projects/${projectID}/pipeline`)
}
