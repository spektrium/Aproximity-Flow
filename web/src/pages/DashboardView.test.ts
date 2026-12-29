import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import { reactive } from 'vue'
import { messages } from '../i18n/messages'
import DashboardView from './DashboardView.vue'

const workspace = reactive({ ready: true, projectsRevision: 0, organizations: [], manageable: [] })
const session = reactive<{ user: { id: string } | null }>({ user: { id: 'alice' } })
vi.mock('../stores/session', () => ({ useSessionStore: () => session }))
vi.mock('../stores/workspace', () => ({ useWorkspaceStore: () => workspace }))
const run = { id: 'old', number: 19, status: 'failed', project_id: 'p', project_name: 'My project', created_at: '2024-01-01T00:00:00Z' }
const empty = { items: [], has_more: false }
const today = { date: '2026-01-01', succeeded: 0, failed: 0, other: 5, finished: 0, seconds: 0 }
const period = { ...empty, range_start: '2026-01-01T00:00:00Z', active: 2 }
const routes: Record<string, unknown> = {
  projects: { items: [{ id: 'p', organization_id: 'o', name: 'My project', organization_name: 'North', permissions: ['pipeline.read'] }] },
  pipelines: { ...empty, items: [run] },
  'pipelines?days=7': period,
  'pipelines?days=30': { ...period, active: 20, activity: [{ ...today, succeeded: 30, failed: 10 }] },
  'attention?page=1': { ...empty, total: 0 },
}
const select = { template: '<button class="period" @click="$emit(\'update:modelValue\',\'30\')" />' }
const cleanup: (() => void)[] = []
afterEach(() => {
  cleanup.splice(0).forEach(fn => fn())
  vi.unstubAllGlobals()
  session.user = { id: 'alice' }
})
async function setup(overrides: Record<string, unknown> = {}, locale = 'en') {
  const api = { ...routes, ...overrides }
  const fetch = vi.fn(async (url: string, init: RequestInit) => {
    if (!init.signal) throw Error('no cancellation')
    const result = await api[url.slice('/api/v1/'.length)]
    if (result instanceof Error) throw result
    return result instanceof Response ? result : Response.json(result)
  })
  vi.stubGlobal('fetch', fetch)
  const view = mount(DashboardView, { global: {
    plugins: [createI18n({ legacy: false, locale, messages })],
    stubs: { AppSelect: select, RouterLink: { template: '<a><slot /></a>' } },
  } })
  cleanup.push(() => view.unmount())
  await flushPromises()
  return { api, view, fetch, values: () => view.findAll('.dashboard-metric strong').map(el => el.text()) }
}

it('keeps all-time rows and active count, and uses full UTC aggregates', async () => {
  const { view, values, fetch } = await setup()
  expect(values()).toEqual(['0', '2', '—'])
  expect(view.findAll('.bar-stack')).toHaveLength(7)
  await view.get('.period').trigger('click')
  await flushPromises()
  expect(fetch).toHaveBeenCalledTimes(5)
  expect(values()).toEqual(['0', '2', '75%'])
  expect(view.findAll('.bar-stack')).toHaveLength(30)
  expect(view.get('.dashboard-runs').text()).toContain('#19')
})
it.each([[0, 1, '0%'], [42, 0, '100%'], [0, 0, '—']] as const)('counts %s successes and %s failures', async (succeeded, failed, rate) => {
  const { values } = await setup({ 'pipelines?days=7': { ...period, activity: [{ ...today, succeeded, failed }] } })
  expect(values()[2]).toBe(rate)
})
it.each([Response.json({}, { status: 500 }), new Error('offline'), {}, { items: [null], total: 1, has_more: false }])('isolates attention failures and retries only attention', async failure => {
  const { view, values, api, fetch } = await setup({ 'attention?page=1': failure })
  expect(values()).toEqual(['2', '—'])
  expect(view.get('.dashboard-attention').text()).toContain('Unavailable')
  expect(view.get('.dashboard-runs').text()).toContain('#19')
  api['attention?page=1'] = routes['attention?page=1']
  await view.get('.dashboard-attention button').trigger('click')
  await flushPromises()
  expect(fetch).toHaveBeenCalledTimes(5)
  expect(values()).toEqual(['0', '2', '—'])
})
it('separates missing active, project error and access denied in Russian', async () => {
  const { view, values } = await setup({ projects: null, pipelines: Response.json({}, { status: 403 }), 'pipelines?days=7': empty }, 'ru')
  expect(values()).toEqual(['0', '—'])
  expect(view.get('.dashboard-recent').text()).toContain('Нет доступа')
  expect(view.findAll('[role=alert]')).toHaveLength(3)
  expect(view.findAll('.bar-stack')).toHaveLength(7)
})
it('discards old responses on revision and removes private rows on logout', async () => {
  let finish!: (value: unknown) => void
  const slow = new Promise(resolve => { finish = resolve })
  const { view, api, fetch } = await setup({ pipelines: slow })
  api.pipelines = routes.pipelines
  workspace.projectsRevision++
  await flushPromises()
  finish(empty)
  await flushPromises()
  expect(view.get('.dashboard-runs').text()).toContain('#19')
  expect(fetch.mock.calls.find(([url]) => url.endsWith('/pipelines'))![1].signal?.aborted).toBe(true)
  session.user = null
  await flushPromises()
  expect(view.text()).not.toContain('#19')
})
it('aborts pending requests on unmount', async () => {
  const { fetch } = await setup({ pipelines: new Promise(() => {}) })
  cleanup.pop()!()
  expect(fetch.mock.calls.find(([url]) => url.endsWith('/pipelines'))![1].signal?.aborted).toBe(true)
})
