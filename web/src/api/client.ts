import type { components } from './schema'

export type Liveness = components['schemas']['Liveness']
export type Readiness = components['schemas']['Readiness']
export type Feature = components['schemas']['Feature']
export type FeatureList = components['schemas']['FeatureList']

export class APIClientError extends Error {
  readonly code: string
  readonly status: number
  readonly requestID: string

  constructor(status: number, code: string, requestID: string) {
    super(code)
    this.name = 'APIClientError'
    this.status = status
    this.code = code
    this.requestID = requestID
  }
}

interface Result<T> {
  status: number
  body: T
  requestID: string
}

export async function getJSON<T>(path: string, signal?: AbortSignal): Promise<Result<T>> {
  return requestJSON<T>(path, 'GET', undefined, undefined, undefined, signal)
}

export async function sendJSON<T>(path: string, method: string, body: unknown, csrf: string, idempotencyKey?: string): Promise<Result<T>> {
  return requestJSON<T>(path, method, body, csrf, idempotencyKey)
}

let unauthorized: (() => void) | undefined

export function onUnauthorized(handler?: () => void) {
  unauthorized = handler
}

export async function sessionFetch(path: string, init: RequestInit) {
  // A late response from a previous login must not invalidate a new session.
  const current = unauthorized
  const headers = new Headers(init.headers)
  if (headers.has('X-CSRF-Token')) {
    // Another tab may have rotated the double-submit cookie.
    const cookie = document.cookie.split('; ').find(item => item.startsWith('aflow_csrf='))
    if (cookie) headers.set('X-CSRF-Token', cookie.slice('aflow_csrf='.length))
  }
  const response = await fetch(path, { ...init, headers })
  const providerError = response.headers.get('X-Aflow-Git-Error') === 'credential_rejected'
  if (response.status === 401 && !providerError && current === unauthorized && path !== '/api/v1/auth/logout') current?.()
  return response
}

async function requestJSON<T>(path: string, method: string, body?: unknown, csrf?: string, idempotencyKey?: string, signal?: AbortSignal): Promise<Result<T>> {
  let response: Response
  try {
    const headers: Record<string, string> = { Accept: 'application/json' }
    if (csrf) headers['X-CSRF-Token'] = csrf
    if (idempotencyKey) headers['Idempotency-Key'] = idempotencyKey
    if (body !== undefined) headers['Content-Type'] = 'application/json'
    response = await sessionFetch(path, {
      method,
      signal,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      cache: 'no-store',
      credentials: 'same-origin',
    })
  } catch {
    throw new APIClientError(0, 'network', '')
  }
  const requestID = response.headers.get('X-Request-ID') ?? ''
  const text = await response.text()
  let parsed: unknown
  try {
    parsed = text === '' ? null : JSON.parse(text)
  } catch {
    throw new APIClientError(response.status, 'invalid_response', requestID)
  }
  return { status: response.status, body: parsed as T, requestID }
}

export function isLiveness(value: unknown): value is Liveness {
  if (!isRecord(value)) return false
  return (value.status === 'ok' || value.status === 'draining') && typeof value.live === 'boolean' && typeof value.version === 'string' && typeof value.time === 'string'
}

export function isReadiness(value: unknown): value is Readiness {
  if (!isRecord(value) || !isRecord(value.checks)) return false
  const checks = value.checks
  return (
    (value.status === 'ok' || value.status === 'unavailable') &&
    typeof value.ready === 'boolean' &&
    isCheck(checks.database) &&
    isCheck(checks.schema)
  )
}

export function isFeatureList(value: unknown): value is FeatureList {
  if (!isRecord(value) || !Array.isArray(value.items)) return false
  return value.items.every(isFeature)
}

function isFeature(value: unknown): value is Feature {
  if (!isRecord(value)) return false
  return (
    typeof value.id === 'string' &&
    (value.status === 'implemented' || value.status === 'planned') &&
    typeof value.enabled === 'boolean' &&
    Array.isArray(value.dependencies) &&
    value.dependencies.every((item) => typeof item === 'string')
  )
}

function isCheck(value: unknown): boolean {
  return isRecord(value) && (value.status === 'up' || value.status === 'down')
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}
