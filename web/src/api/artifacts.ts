import { getJSON, sendJSON } from './client'

export interface ArtifactFile {
  id: string
  project_id: string
  job_id: string
  attempt_id: string
  path: string
  bytes: number
  sha256: string
  expires_at: string
}

export function listArtifacts(projectID: string) {
  return getJSON<{ items: ArtifactFile[] }>(`/api/v1/projects/${projectID}/artifacts`)
}

export function deleteArtifact(csrf: string, id: string) {
  return sendJSON<null>(`/api/v1/artifacts/${id}`, 'DELETE', {}, csrf)
}

export interface PrivateJobData {
  id: string
  name: string
  attempt_id: string
  bytes: number
  sha256: string
  published_at: string
  expires_at: string
}

export function listPrivateJobData(job: string) {
  return getJSON<{ items: PrivateJobData[] }>(`/api/v1/jobs/${encodeURIComponent(job)}/private-data`)
}
