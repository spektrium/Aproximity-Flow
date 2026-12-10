import { getJSON, sendJSON } from './client'
import type { components } from './schema'

export type InfrastructureState = components['schemas']['InfrastructureState']
export type StateVersion = components['schemas']['InfrastructureStateVersion']
export type StateCredential = components['schemas']['InfrastructureStateCredential']

export function statePath(project: string, name?: string) {
  const base = `/api/v1/projects/${encodeURIComponent(project)}/terraform/state`
  return name ? `${base}/${encodeURIComponent(name)}` : base
}

export const listStates = (project: string) => getJSON<InfrastructureState[]>(statePath(project))
export const listStateVersions = (project: string, name: string) => getJSON<StateVersion[]>(statePath(project, name) + '/versions')
export const createState = (project: string, name: string, csrf: string) =>
  sendJSON<InfrastructureState>(statePath(project), 'POST', { name }, csrf)
export const issueStateCredential = (project: string, name: string, writable: boolean, minutes: number, csrf: string) =>
  sendJSON<StateCredential>(statePath(project, name) + '/credentials', 'POST', { writable, minutes }, csrf)
export const revokeStateCredential = (project: string, name: string, id: string, csrf: string) =>
  sendJSON<null>(statePath(project, name) + '/credentials/' + encodeURIComponent(id), 'DELETE', undefined, csrf)
export const restoreState = (project: string, name: string, version: string, csrf: string) =>
  sendJSON<null>(statePath(project, name) + '/restore', 'POST', { version_id: version }, csrf)
export const forceUnlockState = (project: string, name: string, lock: string, csrf: string) =>
  sendJSON<null>(statePath(project, name) + '/force-unlock', 'POST', { lock_id: lock }, csrf)

export const archiveState = (project: string, name: string, archived: boolean, csrf: string) =>
  sendJSON<null>(statePath(project, name) + '/archive', 'POST', { archived }, csrf)
