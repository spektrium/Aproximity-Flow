import { getJSON, sendJSON } from './client'
import type { components } from './schema'

export type RunnerRecord = components['schemas']['Runner']

export interface Enrollment {
  runner: RunnerRecord
  enrollment_token: string
  expires_at: string
  install: { cli: string; systemd: string; compose: string }
}

export function listRunners(organizationID: string) {
  return getJSON<{ items: RunnerRecord[] }>(`/api/v1/organizations/${organizationID}/runners`)
}

export function getRunner(id: string) {
  return getJSON<RunnerRecord>(`/api/v1/runners/${id}`)
}

export function runnerConnection(organizationID: string) {
  return getJSON<{ server_url: string; allow_http: boolean }>(`/api/v1/organizations/${organizationID}/runner-connection`)
}

export function createRunner(csrf: string, organizationID: string, body: { name: string; tags: string[]; concurrency: number; protected: boolean; server_url: string; custom_ca: boolean }) {
  return sendJSON<Enrollment>(`/api/v1/organizations/${organizationID}/runners`, 'POST', body, csrf)
}

export function runnerAction(csrf: string, id: string, action: 'pause' | 'resume' | 'drain' | 'revoke') {
  return sendJSON<null>(`/api/v1/runners/${id}/${action}`, 'POST', {}, csrf)
}

export function regenerateEnrollment(csrf: string, id: string) {
  return sendJSON<Pick<Enrollment, 'enrollment_token' | 'expires_at' | 'install'>>(`/api/v1/runners/${id}/enrollments`, 'POST', {}, csrf)
}

export function archiveRunner(csrf: string, id: string) {
  return sendJSON<null>(`/api/v1/runners/${id}`, 'DELETE', undefined, csrf)
}
