import { afterEach, describe, expect, it, vi } from 'vitest'
import { safeNext } from '../composables/identityText'
import { getJSON, onUnauthorized, sendJSON } from './client'

describe('authentication boundaries', () => {
  afterEach(() => {
    onUnauthorized(undefined)
    vi.unstubAllGlobals()
    document.cookie = 'aflow_csrf=; Max-Age=0; Path=/'
  })

  it.each(['//example.org', 'https://example.org', '/%2fexample.org', '/\\example.org', '/%5cexample.org', '/%0a/example.org', '/login?next=/', '/setup', '/../login', '/%ZZ'])('rejects %s', value => {
    expect(safeNext(value)).toBe('/')
  })

  it('preserves application query and hash', () => {
    const target = '/projects/42/settings?tab=access#roles'
    expect(safeNext(target)).toBe(target)
  })

  it('uses the CSRF cookie rotated by another tab', async () => {
    document.cookie = 'aflow_csrf=rotated; Path=/'
    const request = vi.fn<(url: string, init: RequestInit) => Promise<Response>>(async () => new Response(null, { status: 204 }))
    vi.stubGlobal('fetch', request)
    await sendJSON('/api/v1/auth/logout', 'POST', {}, 'old')
    expect(new Headers(request.mock.calls[0][1].headers).get('X-CSRF-Token')).toBe('rotated')
  })

  it('keeps the Flow session when Git credentials fail', async () => {
    const logout = vi.fn()
    onUnauthorized(logout)
    vi.stubGlobal('fetch', async () => new Response(null, { status: 401, headers: { 'X-Aflow-Git-Error': 'credential_rejected' } }))
    const result = await getJSON('/api/v1/integrations/source/repos')
    expect(result.status).toBe(401)
    expect(logout).not.toHaveBeenCalled()
  })

  it('ignores a stale 401 after another sign-in', async () => {
    const old = vi.fn()
    const current = vi.fn()
    vi.stubGlobal('fetch', async () => new Response(null, { status: 401 }))
    onUnauthorized(old)
    const pending = getJSON('/api/v1/projects')
    onUnauthorized(current)
    await pending
    expect(old).not.toHaveBeenCalled()
    expect(current).not.toHaveBeenCalled()
    await getJSON('/api/v1/projects')
    expect(current).toHaveBeenCalledOnce()
  })
})
