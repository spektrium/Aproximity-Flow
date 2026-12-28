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
  registry?: string
  apt_url?: string
  apt_distribution?: string
  apt_component?: string
  apt_key_url?: string
  apt_fingerprint?: string
  apt_package?: string
  insecure: boolean
  credential_configured: boolean
  sources: Record<string, string>
  managed: Record<string, boolean>
  manifest?: ReleaseManifest
  source?: string
  policy?: string
  trust?: string
  server_version?: string
  recommended_version?: string
  compatible_versions?: string[]
  public_catalog?: string
}

export interface InstallMethod {
  available: boolean
  reason?: string
  text?: string
  compose?: string
  env_example?: string
  download_url?: string
  sha256?: string
  needs_grant?: boolean
}

export interface InstallInstructions {
  arch: string
  version?: string
  channel?: string
  verified: boolean
  detail?: string
  source?: string
  policy?: string
  trust?: string
  server_version?: string
  protocol?: number
  release_url?: string
  compatible_versions?: string[]
  methods: Record<string, InstallMethod>
}

export function getDistribution(version = '') {
  const query = version ? `?version=${encodeURIComponent(version)}` : ''
  return getJSON<DistributionView>(`/api/v1/distribution${query}`)
}

export function saveDistribution(csrf: string, body: Record<string, unknown>) {
  return sendJSON<unknown>('/api/v1/distribution', 'PUT', body, csrf)
}

export function createDownloadGrant(csrf: string, os: string, arch: string, kind = 'binary') {
  return sendJSON<{ download_token: string; expires_at: string; command: string }>('/api/v1/distribution/grants', 'POST', { os, arch, kind }, csrf)
}

export function getInstallInstructions(arch: string, version = '', signal?: AbortSignal) {
  const params = new URLSearchParams({ arch })
  if (version) params.set('version', version)
  return getJSON<InstallInstructions>(`/api/v1/distribution/instructions?${params}`, signal)
}
