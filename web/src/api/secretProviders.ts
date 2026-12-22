import { getJSON, sendJSON } from './client'

export interface SecretProviderConfig {
  deployment: 'cloud_us' | 'cloud_eu' | 'self_hosted'
  base_url: string
  auth_method: string
  client_id: string
  organization_slug?: string
  ca_pem?: string
}

export interface SecretProvider {
  id: string
  organization_id: string
  name: string
  provider_type: string
  description: string
  enabled: boolean
  public_config: SecretProviderConfig
  has_credentials: boolean
  config_revision: number
  created_at: string
  updated_at: string
  credentials_rotated_at?: string
  last_test_at?: string
  last_test_result?: string
  last_test_category?: string
  linked_projects: number
  pending_rotation: boolean
}

export interface SecretProviderMapping {
  id: string
  provider_id: string
  project_id: string
  external_project_id: string
  allowed_environments: string[]
  allowed_path_prefixes: string[]
  provider_name?: string
  provider_type?: string
  provider_enabled: boolean
}

export interface NetworkPolicy {
  allow_private: boolean
  allow_http: boolean
  allow_loopback: boolean
  allowed_hosts: string[]
}

export function listSecretProviders(organizationID: string) {
  return getJSON<{ items: SecretProvider[] }>(`/api/v1/organizations/${organizationID}/secret-providers`)
}

export function getSecretProvider(id: string) {
  return getJSON<SecretProvider>(`/api/v1/secret-providers/${id}`)
}

export function createSecretProvider(csrf: string, organizationID: string, data: {
  name: string
  description: string
  provider_type: string
  public_config: SecretProviderConfig
  client_secret: string
}) {
  return sendJSON<SecretProvider>(`/api/v1/organizations/${organizationID}/secret-providers`, 'POST', data, csrf)
}

export function updateSecretProvider(csrf: string, id: string, data: { name?: string; description?: string; public_config?: SecretProviderConfig }) {
  return sendJSON<SecretProvider>(`/api/v1/secret-providers/${id}`, 'PATCH', data, csrf)
}

export function testSecretProvider(csrf: string, id: string, pending = false) {
  return sendJSON<SecretProvider>(`/api/v1/secret-providers/${id}/test`, 'POST', { pending }, csrf)
}

export function rotateSecretProvider(csrf: string, id: string, data: { public_config?: SecretProviderConfig; client_secret: string }) {
  return sendJSON<SecretProvider>(`/api/v1/secret-providers/${id}/rotate`, 'POST', data, csrf)
}

export function activateSecretProviderRotation(csrf: string, id: string) {
  return sendJSON<SecretProvider>(`/api/v1/secret-providers/${id}/rotate/activate`, 'POST', {}, csrf)
}

export function setSecretProviderEnabled(csrf: string, id: string, enabled: boolean) {
  return sendJSON<SecretProvider>(`/api/v1/secret-providers/${id}/${enabled ? 'enable' : 'disable'}`, 'POST', {}, csrf)
}

export function deleteSecretProvider(csrf: string, id: string) {
  return sendJSON<null>(`/api/v1/secret-providers/${id}/delete`, 'POST', {}, csrf)
}

export function listProviderMappings(id: string) {
  return getJSON<{ items: SecretProviderMapping[] }>(`/api/v1/secret-providers/${id}/mappings`)
}

export function putProviderMapping(csrf: string, id: string, data: {
  project_id: string
  external_project_id: string
  allowed_environments: string[]
  allowed_path_prefixes: string[]
}) {
  return sendJSON<SecretProviderMapping>(`/api/v1/secret-providers/${id}/mappings`, 'PUT', data, csrf)
}

export function deleteProviderMapping(csrf: string, id: string) {
  return sendJSON<null>(`/api/v1/secret-provider-mappings/${id}/delete`, 'POST', {}, csrf)
}

export function listProjectMappings(projectID: string) {
  return getJSON<{ items: SecretProviderMapping[] }>(`/api/v1/projects/${projectID}/secret-provider-mappings`)
}

export function browseMapping(projectID: string, mappingID: string, environment = '', path = '') {
  const query = new URLSearchParams()
  if (environment) query.set('environment', environment)
  if (path) query.set('path', path)
  const suffix = query.size ? `?${query}` : ''
  return getJSON<{
    mapping: SecretProviderMapping
    environments: string[]
    prefixes: string[]
    folders?: { name: string; path: string }[]
    secrets?: { key: string; path: string; environment: string }[]
    path?: string
  }>(`/api/v1/projects/${projectID}/secret-provider-mappings/${mappingID}/browse${suffix}`)
}

export function validateSecretBinding(csrf: string, projectID: string, data: {
  provider_id: string
  mapping_id: string
  environment: string
  path: string
  key: string
}) {
  return sendJSON<{ valid: boolean }>(`/api/v1/projects/${projectID}/secret-bindings/validate`, 'POST', data, csrf)
}

export function listExternalProjects(id: string) {
  return getJSON<{ items: { id: string; name: string; slug: string; environments: { slug: string; name: string }[] }[] }>(`/api/v1/secret-providers/${id}/external-projects`)
}

export function getNetworkPolicy() {
  return getJSON<NetworkPolicy>('/api/v1/admin/secret-provider-network-policy')
}

export function setNetworkPolicy(csrf: string, data: NetworkPolicy) {
  return sendJSON<NetworkPolicy>('/api/v1/admin/secret-provider-network-policy', 'PUT', data, csrf)
}
