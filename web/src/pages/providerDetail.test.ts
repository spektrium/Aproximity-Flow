import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import { afterEach, expect, it, vi } from 'vitest'
import { messages } from '../i18n/messages'
import { useSessionStore } from '../stores/session'
import SecretProviderDetailView from './SecretProviderDetailView.vue'

afterEach(() => vi.unstubAllGlobals())

async function detail(reply: (url: string, method: string) => Response | Promise<Response>) {
  const pinia = createPinia()
  setActivePinia(pinia)
  const session = useSessionStore()
  session.ready = true
  session.user = { id: 'user', username: 'user', email: '', display_name: '', platform_role: '', status: 'active', created_at: '' }
  const router = createRouter({ history: createMemoryHistory(), routes: [
    { path: '/secret-providers/:id?', component: SecretProviderDetailView },
  ] })
  await router.push('/secret-providers/a')
  vi.stubGlobal('fetch', (url: string, init: RequestInit) => reply(url, init.method || 'GET'))
  const wrapper = mount(SecretProviderDetailView, {
    global: { plugins: [pinia, router, createI18n({ legacy: false, locale: 'en', messages })] },
  })
  await flushPromises()
  return { wrapper, router }
}

function read(url: string) {
  return Response.json(url.endsWith('/a') || url.endsWith('/b')
    ? { id: url.slice(-1), name: 'Provider ' + url.slice(-1), enabled: true }
    : { items: [] })
}

it.each([403, 409, 422, 503])('keeps the action failure after GET (%i)', async status => {
  let writes = 0
  const { wrapper } = await detail((url, method) => {
    if (method === 'GET') return read(url)
    writes++
    return Response.json({ message: 'unsafe upstream text' }, { status })
  })
  await wrapper.get('#provider-edit-name').setValue('Unsaved name')
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  expect(wrapper.get('[role=alert]').text()).not.toContain('unsafe upstream text')
  expect(wrapper.get<HTMLInputElement>('#provider-edit-name').element.value).toBe('Unsaved name')
  expect(writes).toBe(1)
  wrapper.unmount()
})

it('drops late requests and rotation input on navigation', async () => {
  let finish!: (response: Response) => void
  const slow = new Promise<Response>(resolve => { finish = resolve })
  const { wrapper, router } = await detail((url) => url.endsWith('/a/external-projects') ? slow : read(url))
  await wrapper.get('#provider-rotate-secret').setValue('discard')
  await router.push('/secret-providers/b')
  await flushPromises()
  finish(Response.json({ items: [{ id: 'old', name: 'Old project' }] }))
  await flushPromises()
  expect(wrapper.get('h1').text()).toBe('Provider b')
  expect(wrapper.get<HTMLInputElement>('#provider-rotate-secret').element.value).toBe('')
  expect(wrapper.text()).not.toContain('Old project')
  wrapper.unmount()
})
