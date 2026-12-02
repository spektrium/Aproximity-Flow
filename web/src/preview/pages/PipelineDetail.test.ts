import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { describe, expect, it } from 'vitest'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import PipelineDetail from './PipelineDetail.vue'
import { messages } from '../i18n'
import { usePreviewStore } from '../store'

async function mountDetail() {
  const pinia = createPinia()
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/pipelines/:id', component: PipelineDetail }],
  })
  await router.push('/pipelines/1487')
  await router.isReady()
  const wrapper = mount(PipelineDetail, {
    global: {
      plugins: [
        pinia,
        router,
        createI18n({ legacy: false, locale: 'en', fallbackLocale: 'en', messages }),
      ],
    },
  })
  await flushPromises()
  return { wrapper, store: usePreviewStore(pinia) }
}

describe('pipeline detail preview', () => {
  it('hides write actions for a reader and keeps log text inert', async () => {
    const { wrapper, store } = await mountDetail()
    const job = store.run.jobs.find((item) => item.id === 'test')
    expect(job).toBeDefined()
    if (job) job.log = '<img src=x onerror=alert(1)>'
    await flushPromises()
    expect(wrapper.get('.log-view').text()).toContain('<img src=x onerror=alert(1)>')
    expect(wrapper.find('img').exists()).toBe(false)
    store.setRole('reader')
    await flushPromises()
    expect(wrapper.text()).not.toContain('Retry')
    expect(wrapper.text()).not.toContain('Run manual')
    wrapper.unmount()
  })
})
