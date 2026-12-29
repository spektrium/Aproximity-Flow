import type { components } from './schema'
import { getJSON, sendJSON } from './client'

export interface GitIntegration {
  id: string
  organization_id: string
  provider: string
  name: string
  base_url: string
  status: string
  auth_type?: string
  capabilities: string[]
  repo_count: number
  created_at: string
  last_sync_at?: string
  last_success_at?: string
  last_error?: string
  provider_version?: string
  identity?: string
  webhook_url?: string
  webhook_secret?: string
}

export interface GitRepo {
  external_id: string
  owner: string
  name: string
  full_name?: string
  clone_url: string
  default_branch: string
  private?: boolean
  archived?: boolean
  html_url?: string
  imported?: boolean
}

export interface GitBinding {
  reserved?: boolean
  return_integration_id?: string
  return_external_id?: string
  webhook_url?: string
  id: string
  project_id?: string
  external_id: string
  owner: string
  name: string
  full_name?: string
  clone_url: string
  default_branch: string
  private: boolean
  archived: boolean
  binding: string
  pipeline_path?: string
  hook_status?: string
  hook_error?: string
  removed_at?: string
}

export interface RepoPage {
  items: GitRepo[]
  page: number
  per_page: number
  total: number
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

export function createIntegration(csrf: string, organizationID: string, body: { provider: string; auth_type?: string; name: string; base_url: string; token: string; ca_pem?: string }) {
  return sendJSON<GitIntegration>(`/api/v1/organizations/${organizationID}/integrations`, 'POST', body, csrf)
}

export function getIntegration(id: string) {
  return getJSON<GitIntegration>(`/api/v1/integrations/${id}`)
}

export function searchRepos(id: string, query: { q?: string; page?: number; org?: string; visibility?: string; archived?: string }) {
  const params = new URLSearchParams()
  if (query.q) params.set('q', query.q)
  if (query.page) params.set('page', String(query.page))
  if (query.org) params.set('org', query.org)
  if (query.visibility) params.set('visibility', query.visibility)
  if (query.archived) params.set('archived', query.archived)
  const suffix = params.toString() ? `?${params}` : ''
  return getJSON<RepoPage>(`/api/v1/integrations/${id}/repos${suffix}`)
}

export function listBindings(id: string) {
  return getJSON<{ items: GitBinding[] }>(`/api/v1/integrations/${id}/bindings`)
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

export function importRepository(csrf: string, id: string, body: { external_id: string; project_id?: string; create_project?: boolean }) {
  return sendJSON<unknown>(`/api/v1/integrations/${id}/import`, 'POST', body, csrf)
}

export type ImportResult = components['schemas']['GitImportResult']

export function importRepositories(csrf: string, id: string, items: { external_id: string; project_id?: string; create_project?: boolean }[]) {
  return sendJSON<{ items: ImportResult[] }>(`/api/v1/integrations/${id}/import`, 'POST', { items }, csrf)
}

export function deleteIntegration(csrf: string, id: string, webhooks: boolean) {
  return sendJSON<unknown>(`/api/v1/integrations/${id}/delete`, 'POST', { webhooks }, csrf)
}

export function rotateWebhook(csrf: string, id: string) {
  return sendJSON<{ webhook_secret: string }>(`/api/v1/integrations/${id}/webhook/rotate`, 'POST', {}, csrf)
}

export function repairWebhook(csrf: string, id: string) {
  return sendJSON<unknown>(`/api/v1/integrations/${id}/webhook/repair`, 'POST', {}, csrf)
}

export function connectManual(csrf: string, organizationID: string, body: { project_id: string; clone_url: string; name: string }) {
  return sendJSON<{ binding: GitBinding; limitations: string[] }>(`/api/v1/organizations/${organizationID}/repositories`, 'POST', body, csrf)
}

export function listDeliveries(id: string) {
  return getJSON<{ items: GitDelivery[] }>(`/api/v1/integrations/${id}/deliveries`)
}

export function getProtectedRefs(projectID: string) {
  return getJSON<{ refs: string[] }>(`/api/v1/projects/${projectID}/protected-refs`)
}

export function setProtectedRefs(csrf: string, projectID: string, refs: string[]) {
  return sendJSON<{ refs: string[] }>(`/api/v1/projects/${projectID}/protected-refs`, 'PUT', { refs }, csrf)
}

type GitSwitchTarget = components['schemas']['GitSwitchTarget']
export type GitSwitchPreview = components['schemas']['GitSwitchPreview']

export function previewSwitch(csrf: string, project: string, body: GitSwitchTarget) {
  return sendJSON<GitSwitchPreview>(`/api/v1/projects/${project}/source-switch/preview`, 'POST', body, csrf)
}

export function switchSource(csrf: string, project: string, target: GitSwitchTarget, confirmation: string) {
  return sendJSON<{ switched: boolean; cleanup_required: boolean }>(`/api/v1/projects/${project}/source-switch`, 'POST', { ...target, confirmation, approve_trust: true }, csrf)
}
