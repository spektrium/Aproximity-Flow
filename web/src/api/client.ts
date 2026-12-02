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

export async function getJSON<T>(path: string): Promise<Result<T>> {
  let response: Response
  try {
    response = await fetch(path, {
      method: 'GET',
      headers: { Accept: 'application/json' },
      cache: 'no-store',
    })
  } catch {
    throw new APIClientError(0, 'network', '')
  }
  const requestID = response.headers.get('X-Request-ID') ?? ''
  const text = await response.text()
  let body: unknown
  try {
    body = text === '' ? null : JSON.parse(text)
  } catch {
    throw new APIClientError(response.status, 'invalid_response', requestID)
  }
  return { status: response.status, body: body as T, requestID }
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
