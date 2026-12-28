import { getJSON, sendJSON } from './client'

export type PipelineDefinition = {
  id: string
  project_id: string
  path: string
  name: string
  description: string
  source: 'git' | 'managed'
  enabled: boolean
  missing: boolean
  snapshot_id?: string
  commit_sha?: string
  updated_at: string
}

export type LaunchInput = {
  name: string
  type: 'string' | 'integer' | 'number' | 'boolean' | 'choice' | 'multi_choice'
  label?: string
  description?: string
  required?: boolean
  options?: string[]
  value: unknown
}

export type LaunchPreview = {
  definition_id: string
  ref?: string
  sha?: string
  repository?: string
  protected: boolean
  trust_reason: string
  inputs: LaunchInput[]
  jobs: { name: string; image: string; tags: string[] }[]
  protected_resources: { name: string; kind: string }[]
  source_preview: string
}

export function listDefinitions(projectID: string, signal?: AbortSignal) {
  return getJSON<{ items: PipelineDefinition[] }>(`/api/v1/projects/${projectID}/definitions`, signal)
}

export function discoverDefinitions(csrf: string, projectID: string, ref: string) {
  return sendJSON<{ sha: string; definitions: PipelineDefinition[]; failures: unknown[] }>(
    `/api/v1/projects/${projectID}/definitions/discover`,
    'POST',
    { ref },
    csrf,
  )
}

export function setDefinitionEnabled(csrf: string, projectID: string, id: string, enabled: boolean) {
  return sendJSON<PipelineDefinition>(`/api/v1/projects/${projectID}/definitions/${id}`, 'POST', { enabled }, csrf)
}

export function previewLaunch(csrf: string, projectID: string, definitionID: string, ref: string) {
  return sendJSON<LaunchPreview>(`/api/v1/projects/${projectID}/launch-preview`, 'POST', {
    definition_id: definitionID,
    ...(ref ? { ref } : {}),
  }, csrf)
}
