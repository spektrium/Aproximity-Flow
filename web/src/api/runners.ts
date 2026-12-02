import { getJSON, sendJSON } from './client'

export interface RunnerRecord {
  id: string
  organization_id: string
  name: string
  tags: string[]
  concurrency: number
  status: string
  version: string
  executor: string
  protected: boolean
  draining: boolean
  last_heartbeat?: string
}

export interface Enrollment {
  runner: RunnerRecord
  enrollment_token: string
  expires_at: string
  install: { cli: string; systemd: string; compose: string }
}

export function listRunners(organizationID: string) {
  return getJSON<{ items: RunnerRecord[] }>(`/api/v1/organizations/${organizationID}/runners`)
}

export function createRunner(csrf: string, organizationID: string, body: { name: string; tags: string[]; concurrency: number; protected: boolean }) {
  return sendJSON<Enrollment>(`/api/v1/organizations/${organizationID}/runners`, 'POST', body, csrf)
}

export function runnerAction(csrf: string, id: string, action: 'pause' | 'resume' | 'drain' | 'revoke') {
  return sendJSON<null>(`/api/v1/runners/${id}/${action}`, 'POST', {}, csrf)
}

export function regenerateEnrollment(csrf: string, id: string) {
  return sendJSON<Pick<Enrollment, 'enrollment_token' | 'expires_at' | 'install'>>(`/api/v1/runners/${id}/enrollments`, 'POST', {}, csrf)
}
