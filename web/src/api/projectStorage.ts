import { getJSON, sessionFetch } from './client'

export interface ProjectObject {
  id: string
  name: string
  protected: boolean
  version_count?: number
  current_bytes?: number
  published_at?: string
  revision: number
  current_version?: string
  deleted_at?: string
}

export interface ProjectVersion {
  id: string
  bytes: number
  sha256: string
  published_at: string
}

function base(project: string) {
  return `/api/v1/projects/${encodeURIComponent(project)}/storage`
}

function objectPath(project: string, object: string) {
  return `${base(project)}/${encodeURIComponent(object)}`
}

export const listProjectStorage = (project: string) => getJSON<{ items: ProjectObject[] }>(base(project))
export const listProjectVersions = (project: string, object: string) =>
  getJSON<{ items: ProjectVersion[] }>(objectPath(project, object) + '/versions')
export const projectDownload = (project: string, object: string, version: string) =>
  objectPath(project, object) + '/data?version=' + encodeURIComponent(version)

export function createProjectObject(project: string, name: string, protectedObject: boolean, csrf: string) {
  return writeProjectStorage(base(project), 'POST', JSON.stringify({ name, protected: protectedObject }), csrf)
}

export function uploadProjectObject(project: string, object: ProjectObject, contents: File, csrf: string) {
  return writeProjectStorage(objectPath(project, object.id) + '/data', 'PUT', contents, csrf, object.revision)
}

export function restoreProjectObject(project: string, object: ProjectObject, version: string, csrf: string) {
  return writeProjectStorage(objectPath(project, object.id) + '/restore', 'POST', JSON.stringify({ version_id: version }), csrf, object.revision)
}

export function deleteProjectObject(project: string, object: ProjectObject, csrf: string) {
  return writeProjectStorage(objectPath(project, object.id), 'DELETE', undefined, csrf, object.revision)
}

async function writeProjectStorage(path: string, method: string, body: string | File | undefined, csrf: string, revision?: number) {
  const headers: Record<string, string> = { 'X-CSRF-Token': csrf }
  if (revision !== undefined) headers['If-Match'] = `"${revision}"`
  if (body !== undefined) headers['Content-Type'] = typeof body === 'string' ? 'application/json' : 'application/octet-stream'
  const response = await sessionFetch(path, { method, headers, body, credentials: 'same-origin', cache: 'no-store' })
  return { status: response.status, body: await response.json() as ProjectObject }
}
