import { getJSON, sendJSON } from './client'

export interface GitIntegration {
  id: string
  organization_id: string
  provider: string
  name: string
  base_url: string
  status: string
  capabilities: string[]
  repo_count: number
  created_at: string
  webhook_url?: string
  webhook_secret?: string
}

export interface GitRepo {
  external_id: string
  owner: string
  name: string
  clone_url: string
  default_branch: string
}

export interface GitDelivery {
  id: string
  delivery_id: string
  event: string
  detail: string
  pipeline_id?: string
  created_at: string
}

export function listIntegrations(organizationID: string) {
  return getJSON<{ items: GitIntegration[] }>(`/api/v1/organizations/${organizationID}/integrations`)
}

export function createIntegration(csrf: string, organizationID: string, body: { provider: string; name: string; base_url: string; token: string }) {
  return sendJSON<GitIntegration>(`/api/v1/organizations/${organizationID}/integrations`, 'POST', body, csrf)
}

export function probeIntegration(csrf: string, organizationID: string, body: { provider: string; base_url: string; token: string }) {
  return sendJSON<{ capabilities: string[]; repos: GitRepo[] }>(`/api/v1/organizations/${organizationID}/integrations/probe`, 'POST', body, csrf)
}

export function testIntegration(csrf: string, id: string) {
  return sendJSON<GitIntegration>(`/api/v1/integrations/${id}/test`, 'POST', {}, csrf)
}

export function syncIntegration(csrf: string, id: string) {
  return sendJSON<{ items: GitRepo[] }>(`/api/v1/integrations/${id}/sync`, 'POST', {}, csrf)
}

export function disableIntegration(csrf: string, id: string) {
  return sendJSON<unknown>(`/api/v1/integrations/${id}/disable`, 'POST', {}, csrf)
}

export function importRepository(csrf: string, id: string, body: { external_id: string; project_id: string }) {
  return sendJSON<unknown>(`/api/v1/integrations/${id}/import`, 'POST', body, csrf)
}

export function listDeliveries(id: string) {
  return getJSON<{ items: GitDelivery[] }>(`/api/v1/integrations/${id}/deliveries`)
}
