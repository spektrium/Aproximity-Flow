import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { describe, expect, it, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import { createI18n } from 'vue-i18n'
import App from './App.vue'
import { messages } from './i18n/messages'
import { createAppRouter } from './router'

function json(status: number, body: unknown, requestID = 'req-test') {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json', 'X-Request-ID': requestID },
  })
}

function healthy() {
  return vi.fn(async (input: RequestInfo | URL) => {
    const url = String(input)
    if (url.endsWith('/csrf')) return json(200, { token: 'test' })
    if (url.endsWith('/auth/me')) return json(200, { user: { id: '1', username: 'test', platform_role: 'admin' } })
    if (url.includes('/api/v1/features')) {
      return json(200, {
        items: [
          { id: 'platform.health', status: 'implemented', enabled: true, dependencies: [] },
          { id: 'projects', status: 'planned', enabled: false, dependencies: ['organizations'] },
        ],
      })
    }
    if (url.includes('/readyz')) {
      return json(200, {
        status: 'ok',
        ready: true,
        version: 'test',
        time: '2026-12-02T09:00:00Z',
        checks: {
          database: { status: 'up', latency_ms: 4 },
          schema: { status: 'up', phase: '00', version: 32, required: 32, migration: 'current', runner_protocol: 2, module_abi_min: 1, module_abi_max: 3 },
        },
      })
    }
    return json(200, { status: 'ok', live: true, version: 'test', time: '2026-12-02T09:00:00Z' })
  })
}

async function mountApp(path = '/system') {
  localStorage.clear()
  const router = createAppRouter(createMemoryHistory())
  await router.push(path)
  const wrapper = mount(App, {
    global: {
      plugins: [
        createPinia(),
        router,
        createI18n({ legacy: false, locale: 'en', fallbackLocale: 'en', messages }),
      ],
    },
  })
  await flushPromises()
  return wrapper
}

describe('system status', () => {
  it('renders live checks and does not offer planned actions', async () => {
    vi.stubGlobal('fetch', healthy())
    const wrapper = await mountApp()
    expect(wrapper.get('h1').text()).toBe('System status')
    expect(wrapper.get('[data-testid="check-database"]').text()).toContain('Up')
    expect(wrapper.get('[data-testid="check-schema"]').text()).toContain('32')
    expect(wrapper.text()).toContain('Projects')
    expect(wrapper.text()).toContain('Not in this build')
    expect(wrapper.findAll('button').map((button) => button.text())).not.toContain('Import project')
    expect(wrapper.text()).not.toContain('Run pipeline')
    wrapper.unmount()
    vi.unstubAllGlobals()
  })

  it('shows an error and ignores a second refresh while one is running', async () => {
    let release: (() => void) | undefined
    const gate = new Promise<void>((resolve) => {
      release = resolve
    })
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      if (!String(input).startsWith('/api/v1/')) await gate
      return healthy()(input)
    })
    vi.stubGlobal('fetch', fetchMock)
    const wrapper = await mountApp('/system')
    const button = wrapper.get('button.button')
    expect(button.attributes('disabled')).toBeDefined()
    await button.trigger('click')
    expect(fetchMock.mock.calls.filter(([url]) => url === '/readyz')).toHaveLength(1)
    release?.()
    await flushPromises()
    expect(wrapper.get('h1').text()).toBe('System status')
    wrapper.unmount()
    vi.unstubAllGlobals()
  })

  it('switches theme and language from the header', async () => {
    vi.stubGlobal('fetch', async (url: string) => url.endsWith('/auth/me') ? json(401, {}) : healthy()(url))
    const wrapper = await mountApp('/login')
    await wrapper.get('[aria-label="Theme"] button:nth-child(2)').trigger('click')
    expect(document.documentElement.dataset.theme).toBe('dark')
    await wrapper.get('[aria-label="Language"] button:last-child').trigger('click')
    expect(document.documentElement.lang).toBe('ru')
    expect(wrapper.get('h1').text()).toBe('Вход в Aproximity Flow')
    wrapper.unmount()
    vi.unstubAllGlobals()
  })

  it('opens the schedules screen and asks for a project', async () => {
    vi.stubGlobal('fetch', healthy())
    const wrapper = await mountApp('/schedules')
    expect(wrapper.get('h1').text()).toBe('Schedules')
    expect(wrapper.text()).toContain('Select a project')
    wrapper.unmount()
    vi.unstubAllGlobals()
  })

  it('keeps a direct product URL unavailable', async () => {
    vi.stubGlobal('fetch', healthy())
    const wrapper = await mountApp('/analytics')
    expect(wrapper.get('h1').text()).toBe('Not in this build')
    expect(wrapper.text()).toContain('analytics')
    expect(wrapper.find('button.button').exists()).toBe(false)
    await wrapper.get('a.back').trigger('click')
    await flushPromises()
    expect(wrapper.get('h1').text()).toBe('Dashboard')
    wrapper.unmount()
    vi.unstubAllGlobals()
  })
})

describe('platform boundary', () => {
  it('blocks deep links before loading runner data for ordinary users', async () => {
    const api = healthy()
    const fetchMock = vi.fn(async (url: string) => url.endsWith('/auth/me')
      ? json(200, { user: { id: '2', username: 'reader', platform_role: 'member', capabilities: [] } })
      : api(url))
    vi.stubGlobal('fetch', fetchMock)
    const wrapper = await mountApp('/runners/new')
    expect(wrapper.get('h1').text()).toBe('Access denied')
    expect(wrapper.find('.area-link').exists()).toBe(false)
    expect(fetchMock.mock.calls.some(([url]) => url.includes('/runners'))).toBe(false)
    wrapper.unmount()
    vi.unstubAllGlobals()
  })

  it('hides infrastructure states when no visible project grants state.read', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url.endsWith('/auth/me')) {
        return json(200, { user: { id: '2', username: 'reader', platform_role: 'member', capabilities: [] } })
      }
      if (url.endsWith('/api/v1/organizations')) {
        return json(200, { items: [{ id: 'org-1', name: 'Atlas', slug: 'atlas', role: 'member', created_at: '2026-12-20T00:00:00Z' }] })
      }
      if (url.endsWith('/api/v1/projects')) {
        return json(200, { items: [{
          id: 'proj-1', organization_id: 'org-1', organization_name: 'Atlas', name: 'Atlas API', slug: 'atlas-api',
          role: 'read', created_at: '2026-12-20T00:00:00Z',
          permissions: ['project.read', 'pipeline.read', 'artifact.read'],
        }] })
      }
      if (url.includes('/pipelines')) return json(200, { items: [], activity: [] })
      return healthy()(input)
    })
    vi.stubGlobal('fetch', fetchMock)
    const wrapper = await mountApp('/')
    expect(wrapper.get('h1').text()).toBe('Dashboard')
    expect(wrapper.text()).toContain('Artifacts')
    expect(wrapper.text()).not.toContain('Infrastructure states')
    expect(wrapper.text()).not.toContain('Admin Area')
    wrapper.unmount()
    vi.unstubAllGlobals()
  })

  it('shows a forbidden project audit page without filters or export', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url.endsWith('/auth/me')) {
        return json(200, { user: { id: '2', username: 'reader', platform_role: 'member', capabilities: [] } })
      }
      if (url.includes('/api/v1/projects/proj-1/audit')) {
        return json(403, { code: 'forbidden', message: 'Access denied', request_id: 'req-audit' })
      }
      if (url.endsWith('/api/v1/organizations')) {
        return json(200, { items: [{ id: 'org-1', name: 'Atlas', slug: 'atlas', role: 'member', created_at: '2026-12-20T00:00:00Z' }] })
      }
      if (url.endsWith('/api/v1/projects')) {
        return json(200, { items: [{
          id: 'proj-1', organization_id: 'org-1', organization_name: 'Atlas', name: 'Atlas API', slug: 'atlas-api',
          role: 'read', created_at: '2026-12-20T00:00:00Z',
          permissions: ['project.read', 'pipeline.read'],
        }] })
      }
      return healthy()(input)
    })
    vi.stubGlobal('fetch', fetchMock)
    const wrapper = await mountApp('/projects/proj-1/audit')
    expect(wrapper.get('h1').text()).toBe('Audit log')
    expect(wrapper.text()).toContain('Access denied')
    expect(wrapper.text()).not.toContain('Export CSV')
    expect(wrapper.find('form').exists()).toBe(false)
    wrapper.unmount()
    vi.unstubAllGlobals()
  })
})
