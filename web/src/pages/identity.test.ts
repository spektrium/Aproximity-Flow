import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory } from 'vue-router'
import { messages } from '../i18n/messages'
import LoginView from '../pages/LoginView.vue'
import SetupView from '../pages/SetupView.vue'
import { createAppRouter } from '../router'
import { useSessionStore } from '../stores/session'

function install() {
  const pinia = createPinia()
  setActivePinia(pinia)
  const session = useSessionStore()
  session.csrf = 'csrf-token'
  session.ready = true
  session.bootstrapRequired = true
  session.bootstrapConfigured = true
  return { pinia, session }
}

async function mountPage(component: object) {
  const { pinia } = install()
  const router = createAppRouter(createMemoryHistory())
  const wrapper = mount(component, {
    global: {
      plugins: [
        pinia,
        router,
        createI18n({ legacy: false, locale: 'en', fallbackLocale: 'en', messages }),
      ],
    },
  })
  await flushPromises()
  return wrapper
}

describe('identity screens', () => {
  it('reports a generic login failure', async () => {
    const fetchMock = vi.fn(async (_input: RequestInfo | URL, init?: RequestInit) => {
      if (!init?.headers) throw new Error('missing headers')
      return new Response(JSON.stringify({
        code: 'invalid_credentials',
        message: 'The username or password was not accepted.',
        request_id: 'req',
      }), { status: 401, headers: { 'Content-Type': 'application/json' } })
    })
    vi.stubGlobal('fetch', fetchMock)
    const wrapper = await mountPage(LoginView)
    await wrapper.get('#username').setValue('ada')
    await wrapper.get('#password').setValue('wrong-password-1')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    const init = fetchMock.mock.calls[0]?.[1]
    expect(new Headers(init?.headers).get('X-CSRF-Token')).toBe('csrf-token')
    expect(wrapper.text()).toContain('The username or password was not accepted.')
    expect(wrapper.text().toLowerCase()).not.toContain('git')
    wrapper.unmount()
    vi.unstubAllGlobals()
  })

  it('keeps git out of first run', async () => {
    const wrapper = await mountPage(SetupView)
    expect(wrapper.text()).not.toContain('Git')
    expect(wrapper.get('#confirmation').attributes('autocomplete')).toBe('new-password')
    expect(wrapper.find('input[name="repository"]').exists()).toBe(false)
    expect(wrapper.find('input[name="git"]').exists()).toBe(false)
    wrapper.unmount()
  })
})
