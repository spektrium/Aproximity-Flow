import { getJSON, sendJSON } from './client'

export interface ReleaseArtifact {
  os: string
  arch: string
  kind: string
  sha256: string
  size: number
}

export interface ReleaseManifest {
  schema_version: number
  version: string
  channel: string
  released_at: string
  protocol_version: number
  server_versions: string[]
  notes?: string
  artifacts: ReleaseArtifact[]
  images: { reference: string; digest: string }[]
}

export interface DistributionView {
  available: boolean
  detail?: string
  distribution_url?: string
  manifest_url?: string
  channel: string
  image?: string
  insecure: boolean
  credential_configured: boolean
  sources: Record<string, string>
  managed: Record<string, boolean>
  manifest?: ReleaseManifest
}

export function getDistribution() {
  return getJSON<DistributionView>('/api/v1/distribution')
}

export function saveDistribution(csrf: string, body: Record<string, unknown>) {
  return sendJSON<unknown>('/api/v1/distribution', 'PUT', body, csrf)
}

export function createDownloadGrant(csrf: string, os: string, arch: string) {
  return sendJSON<{ download_token: string; expires_at: string; command: string }>('/api/v1/distribution/grants', 'POST', { os, arch }, csrf)
}
