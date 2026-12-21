import { getJSON, sendJSON } from './client'

export interface SecretPolicy {
  protected_refs_only: boolean
  protected_runners_only: boolean
  environments: string[]
  sources?: string[]
}

export type SecretDelivery = 'env' | 'file'

export interface ProjectVariable {
  id: string
  name: string
  description: string
  has_value: boolean
  value?: string
  protected: boolean
  kind?: 'variable' | 'secret'
  delivery?: SecretDelivery
  policy?: SecretPolicy
  updated_at: string
  source?: 'builtin' | 'external'
  provider_id?: string
  mapping_id?: string
  external_environment?: string
  external_path?: string
  external_key?: string
}

export type VariableMetadata = Pick<ProjectVariable, 'name' | 'description' | 'policy'>

export function listVariables(projectID: string) {
  return getJSON<{ items: ProjectVariable[] }>(`/api/v1/projects/${projectID}/variables`)
}

export function createVariable(csrf: string, projectID: string, data: VariableMetadata & {
  value: string
  protected?: boolean
  kind?: ProjectVariable['kind']
  delivery?: SecretDelivery
  source?: 'builtin' | 'external'
  provider_id?: string
  mapping_id?: string
  external_environment?: string
  external_path?: string
  external_key?: string
}) {
  return sendJSON<ProjectVariable>(`/api/v1/projects/${projectID}/variables`, 'POST', data, csrf)
}

export function updateVariable(csrf: string, projectID: string, id: string, data: Partial<VariableMetadata>) {
  return sendJSON<ProjectVariable>(`/api/v1/projects/${projectID}/variables/${id}`, 'PATCH', data, csrf)
}

export function replaceVariableValue(csrf: string, projectID: string, id: string, value: string) {
  return sendJSON<ProjectVariable>(`/api/v1/projects/${projectID}/variables/${id}/value`, 'PUT', { value }, csrf)
}

export function deleteVariable(csrf: string, projectID: string, id: string) {
  return sendJSON<null>(`/api/v1/projects/${projectID}/variables/${id}`, 'DELETE', {}, csrf)
}
