import { getJSON, sendJSON } from './client'

export interface Environment {
  latest?: DeploymentRecord
  last_success?: DeploymentRecord
  approval_policy?: { required_count: number; prevent_self: boolean; separation_of_duties?: boolean; ttl_seconds?: number; users?: string[]; groups?: string[] }
  allowed_refs?: string[]
  required_capabilities?: string[]
  deployment_policy?: unknown
  id: string
  project_id: string
  name: string
  slug: string
  description: string
  url: string
  kind: string
  protected: boolean
  archived: boolean
  network_profile: string
}

export interface DeploymentRecord {
  id: string
  environment_id: string
  pipeline_id: string
  job_id: string
  commit_sha: string
  result: string
  health: string
  kind?: string
  started_at?: string
  finished_at?: string
  created_at?: string
}

export interface InfrastructurePlanReview {
  producer_job: string
  state_name: string
  state_serial?: number
  sha256: string
  published_at: string
  expires_at: string
  report: {
    tool: string
    version: string
    create: number
    update: number
    delete: number
    replace: number
    provider_lock_sha256?: string
    resources?: { type: string; address: string; action: string }[]
    truncated?: boolean
  }
}

export interface ApprovalRecord {
  can_approve: boolean
  can_reject: boolean
  deny_reason?: string
  received_count?: number
  already_decided?: boolean
  environment_name?: string
  initiator_id?: string
  infrastructure_plan?: InfrastructurePlanReview
  id: string
  job_id: string
  pipeline_id: string
  environment_id: string
  snapshot_id?: string
  commit_sha: string
  payload_digest?: string
  status: string
  required_count: number
  expires_at?: string
}

export interface LockRecord {
  environment_id?: string
  id: string
  lock_key: string
  kind?: string
  state: string
  holder_job_id?: string
  pipeline_id?: string
  job_name?: string
  reason?: string
  acquired_at?: string
}

export interface JobContext {
  status: string
  reason: string
  environment: string
  network: string
  network_enforced: string
  services: unknown[]
  approval?: ApprovalRecord
  deployment?: DeploymentRecord
}

export interface NetworkProfile {
  name: string
  description: string
  enforcement: string
  enforced: boolean
  enabled: boolean
}

export interface TrustBundle {
  ca_pem: string
  http_proxy: string
  https_proxy: string
  no_proxy: string
  registry_ca_pem: string
  git_ca_pem: string
  job_ca_pem: string
  ssh_known_hosts: string
  private_dns: string
}

export function listEnvironments(projectID: string) {
  return getJSON<{ items: Environment[] }>(`/api/v1/projects/${projectID}/environments`)
}

export function createEnvironment(csrf: string, projectID: string, body: { name: string; kind: string; description: string; url: string; protected: boolean; network_profile: string; approval_policy?: { required_count: number; prevent_self: boolean } }) {
  return sendJSON<{ environment: Environment }>(`/api/v1/projects/${projectID}/environments`, 'POST', body, csrf)
}

export function archiveEnvironment(csrf: string, id: string) {
  return sendJSON<null>(`/api/v1/environments/${id}/archive`, 'POST', {}, csrf)
}

export function listDeployments(id: string) {
  return getJSON<{ items: DeploymentRecord[] }>(`/api/v1/environments/${id}/deployments`)
}

export function listApprovals(projectID: string) {
  return getJSON<{ items: ApprovalRecord[] }>(`/api/v1/projects/${projectID}/approvals`)
}

export function decideApproval(csrf: string, id: string, decision: string, comment: string) {
  return sendJSON<null>(`/api/v1/approvals/${id}`, 'POST', { decision, comment }, csrf)
}

export function listLocks(projectID: string) {
  return getJSON<{ items: LockRecord[] }>(`/api/v1/projects/${projectID}/locks`)
}

export interface EnvironmentAccess {
  subject_kind: string
  subject_id: string
  permission: string
}

export function listEnvironmentAccess(id: string) {
  return getJSON<{ items: EnvironmentAccess[] }>(`/api/v1/environments/${id}/access`)
}

export function setEnvironmentAccess(csrf: string, id: string, items: EnvironmentAccess[]) {
  return sendJSON<null>(`/api/v1/environments/${id}/access`, 'PUT', { items }, csrf)
}

export function releaseLock(csrf: string, id: string) {
  return sendJSON<null>(`/api/v1/locks/${id}/release`, 'POST', {}, csrf)
}

export function rollbackDeployment(csrf: string, environmentID: string, deploymentID: string) {
  return sendJSON<{ pipeline_id: string }>(`/api/v1/environments/${environmentID}/rollback`, 'POST', { deployment_id: deploymentID }, csrf)
}

export function jobContext(id: string, signal?: AbortSignal) {
  return getJSON<JobContext>(`/api/v1/jobs/${id}/context`, signal)
}

export function listProfiles(orgID: string) {
  return getJSON<{ items: NetworkProfile[] }>(`/api/v1/organizations/${orgID}/network-profiles`)
}

export function setProfile(csrf: string, orgID: string, name: string, enabled: boolean) {
  return sendJSON<null>(`/api/v1/organizations/${orgID}/network-profiles/${name}`, 'PUT', { enabled }, csrf)
}

export function getTrust() {
  return getJSON<TrustBundle>('/api/v1/instance/trust')
}

export function putTrust(csrf: string, body: TrustBundle) {
  return sendJSON<null>('/api/v1/instance/trust', 'PUT', body, csrf)
}

export function storageBackend() {
  return getJSON<{ backend: string; classes?: { class: string; objects: number; bytes: number }[]; pending_cleanup?: number }>('/api/v1/instance/storage')
}

export function migrateStorage(csrf: string, dryRun: boolean) {
  return sendJSON<{ dry_run: boolean; copied: number; skipped: number; failed: number }>('/api/v1/instance/storage/migrate', 'POST', { dry_run: dryRun }, csrf)
}
