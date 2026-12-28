import { mount } from '@vue/test-utils'
import { ref } from 'vue'
import { createI18n } from 'vue-i18n'
import { expect, it } from 'vitest'
import { defaults, workspacePrefs } from '../features/runWorkspace'
import { messages } from '../i18n/messages'
import LogViewer from './LogViewer.vue'

it('keeps a bounded DOM for 10k ANSI lines and persists only display options', async () => {
  const prefs = ref(defaults())
  const lines = Array.from({ length: 10000 }, (_, number) => ({ number, gap: false, text: '\x1b[32m<img>\x1b[0m' + 'x'.repeat(300) }))
  const wrapper = mount(LogViewer, {
    props: { lines, follow: false, jobName: 'test', copying: false },
    global: { provide: { [workspacePrefs]: prefs }, plugins: [createI18n({ legacy: false, locale: 'en', messages })] },
  })
  expect(wrapper.findAll('.log-line').length).toBeLessThan(100)
  expect(wrapper.get('.log-line').text()).toContain('<img>')
  expect(wrapper.find('img').exists()).toBe(false)
  await wrapper.get('.log-search').setValue('private')
  await wrapper.get('[aria-label="Wrap lines"]').trigger('click')
  expect(prefs.value).toEqual({ ...defaults(), wrapped: true })
  wrapper.unmount()
})
