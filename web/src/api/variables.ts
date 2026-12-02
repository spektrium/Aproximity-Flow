import { getJSON, sendJSON } from './client'

export interface ProjectVariable {
  id: string
  name: string
  value?: string
  protected: boolean
  updated_at: string
}

export function listVariables(projectID: string) {
  return getJSON<{ items: ProjectVariable[] }>(`/api/v1/projects/${projectID}/variables`)
}

export function createVariable(csrf: string, projectID: string, name: string, value: string, protectedValue: boolean) {
  return sendJSON<ProjectVariable>(`/api/v1/projects/${projectID}/variables`, 'POST', { name, value, protected: protectedValue }, csrf)
}

export function deleteVariable(csrf: string, projectID: string, id: string) {
  return sendJSON<null>(`/api/v1/projects/${projectID}/variables/${id}`, 'DELETE', {}, csrf)
}
