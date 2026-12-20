import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import { messages } from '../i18n/messages'
import AuditView from './AuditView.vue'

afterEach(() => vi.unstubAllGlobals())

it('discards a slow project response after switching audit context', async () => {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/projects/:id/audit', component: AuditView }],
  })
  const page = (action: string) => Response.json({ items: [{ id: action, action, result: 'ok' }] })
  let resolveSlow!: (value: Response) => void
  const slow = new Promise<Response>(resolve => { resolveSlow = resolve })
  const fetchMock = vi.fn()
    .mockReturnValueOnce(slow)
    .mockResolvedValueOnce(page('second-project'))
    .mockRejectedValueOnce(new Error('offline'))
  vi.stubGlobal('fetch', fetchMock)
  await router.push('/projects/first/audit')
  const view = mount(AuditView, {
    global: { plugins: [router, createI18n({ legacy: false, locale: 'en', messages })] },
  })
  await router.push('/projects/second/audit')
  await flushPromises()
  resolveSlow(page('first-project'))
  await flushPromises()
  expect(view.text()).toContain('second-project')
  expect(view.text()).not.toContain('first-project')
  await view.get('button[type=button]').trigger('click')
  await flushPromises()
  expect(view.get('[role=alert]').isVisible()).toBe(true)
  view.unmount()
})
