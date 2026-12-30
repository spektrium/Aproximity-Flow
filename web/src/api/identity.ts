import { getJSON, sendJSON } from './client'

export interface User {
  capabilities?: string[]
  id: string
  username: string
  email: string
  display_name: string
  platform_role: string
  status: string
  created_at: string
  last_login_at?: string
}

export interface SessionInfo {
  id: string
  created_at: string
  expires_at: string
  current: boolean
}

export interface Organization {
  id: string
  name: string
  slug: string
  role: string
  team_access?: boolean
  created_at: string
}

export interface Member {
  user_id: string
  username: string
  email: string
  display_name: string
  role: string
}

export interface Project {
  group_id?: string
  permissions?: string[]
  id: string
  organization_id: string
  organization_name: string
  name: string
  slug: string
  role: string
  created_at: string
}

export interface ProjectMember {
  user_id: string
  username: string
  role: string
}

export function isUser(value: unknown): value is User {
  return isRecord(value) && typeof value.id === 'string' && typeof value.username === 'string' && typeof value.platform_role === 'string'
}

export function apiCode(body: unknown): string {
  return isRecord(body) && typeof body.code === 'string' ? body.code : ''
}

export function fieldNames(body: unknown): string[] {
  if (!isRecord(body) || !Array.isArray(body.field_errors)) return []
  return body.field_errors.flatMap((item) => (isRecord(item) && typeof item.field === 'string' ? [item.field] : []))
}

export function canManage(role: string) {
  return role === 'owner' || role === 'admin'
}

export function allows(project: Pick<Project, 'role' | 'permissions'> | undefined, permission: string) {
  if (!project) return false
  if (Array.isArray(project.permissions)) return project.permissions.includes(permission)
  if ([
    'project.members.manage', 'pipeline.run_protected', 'secret.manage', 'environment.manage',
    'environment.deploy', 'environment.approve', 'storage.project.manage', 'storage.private_data.inspect',
    'state.read', 'state.write', 'state.manage', 'state.force_unlock', 'audit.read', 'group.manage',
  ].includes(permission)) return canManage(project.role)
  return canManage(project.role) || project.role === 'write'
}

export async function login(csrf: string, username: string, password: string, remember: boolean) {
  return sendJSON<{ user: User }>('/api/v1/auth/login', 'POST', { username, password, remember }, csrf)
}

export async function bootstrap(csrf: string, body: { token: string; username: string; email: string; display_name: string; password: string }) {
  return sendJSON<{ user: User }>('/api/v1/auth/bootstrap', 'POST', body, csrf)
}

export async function logout(csrf: string) {
  return sendJSON<null>('/api/v1/auth/logout', 'POST', {}, csrf)
}

export async function updateProfile(csrf: string, displayName: string) {
  return sendJSON<{ user: User }>('/api/v1/auth/me', 'PATCH', { display_name: displayName }, csrf)
}

export async function changePassword(csrf: string, currentPassword: string, newPassword: string) {
  return sendJSON<{ user: User }>('/api/v1/auth/password', 'POST', { current_password: currentPassword, new_password: newPassword }, csrf)
}

export async function listSessions() {
  return getJSON<{ items: SessionInfo[] }>('/api/v1/auth/sessions')
}

export async function revokeSession(csrf: string, id: string) {
  return sendJSON<null>(`/api/v1/auth/sessions/${id}/revoke`, 'POST', {}, csrf)
}

export async function listUsers() {
  return getJSON<{ items: User[] }>('/api/v1/users')
}

export async function createUser(csrf: string, body: { username: string; email: string; display_name: string; platform_role: string }) {
  return sendJSON<{ user: User; temporary_password: string }>('/api/v1/users', 'POST', body, csrf)
}

export async function setUserStatus(csrf: string, id: string, disable: boolean) {
  return sendJSON<null>(`/api/v1/users/${id}/${disable ? 'disable' : 'enable'}`, 'POST', {}, csrf)
}

export async function revokeUserSessions(csrf: string, id: string) {
  return sendJSON<null>(`/api/v1/users/${id}/sessions/revoke`, 'POST', {}, csrf)
}

export async function listOrganizations() {
  return getJSON<{ items: Organization[] }>('/api/v1/organizations')
}

export async function createOrganization(csrf: string, name: string) {
  return sendJSON<Organization>('/api/v1/organizations', 'POST', { name }, csrf)
}

export async function getOrganization(id: string) {
  return getJSON<{ organization: Organization; members: Member[] }>(`/api/v1/organizations/${id}`)
}

export async function addMember(csrf: string, id: string, username: string, role: string) {
  return sendJSON<null>(`/api/v1/organizations/${id}/members`, 'POST', { username, role }, csrf)
}

export async function setMemberRole(csrf: string, id: string, userID: string, role: string) {
  return sendJSON<null>(`/api/v1/organizations/${id}/members/${userID}`, 'PATCH', { role }, csrf)
}

export async function removeMember(csrf: string, id: string, userID: string) {
  return sendJSON<null>(`/api/v1/organizations/${id}/members/${userID}`, 'DELETE', {}, csrf)
}

export async function listProjects(signal?: AbortSignal) {
  return getJSON<{ items: Project[] }>('/api/v1/projects', signal)
}

export async function createProject(csrf: string, organizationID: string, name: string) {
  return sendJSON<Project>(`/api/v1/organizations/${organizationID}/projects`, 'POST', { name }, csrf)
}

export async function getProject(id: string) {
  return getJSON<{ project: Project; members: ProjectMember[] }>(`/api/v1/projects/${id}`)
}

export async function grantProject(csrf: string, id: string, username: string, role: string) {
  return sendJSON<null>(`/api/v1/projects/${id}/members`, 'POST', { username, role }, csrf)
}

export async function revokeProject(csrf: string, id: string, userID: string) {
  return sendJSON<null>(`/api/v1/projects/${id}/members/${userID}`, 'DELETE', {}, csrf)
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}
