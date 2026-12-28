import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import LogViewer from '../components/LogViewer.vue'
import { messages } from '../i18n/messages'
import { parseAnsi } from './ansi'

const i18n = createI18n({ legacy: false, locale: 'en', messages })

describe('log text', () => {
  it('keeps markup as text and allows only color codes', () => {
    const spans = parseAnsi('\u001b[31m<script>alert(1)</script>\u001b[0m')
    expect(spans[0]?.classes).toContain('ansi-fg-31')
    expect(spans.map((span) => span.text).join('')).toContain('<script>')
    const wrapper = mount(LogViewer, {
      global: { plugins: [i18n] },
      props: {
        lines: [{ number: 1, text: '<img src=x onerror=alert(1)>', gap: false }],
        follow: false, jobName: 'fixture', copying: false,
      },
    })
    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.text()).toContain('<img src=x onerror=alert(1)>')
  })

  it('shows a missing sequence as a gap', () => {
    const wrapper = mount(LogViewer, {
      global: { plugins: [i18n] },
      props: {
        lines: [
          { number: 1, text: 'first', gap: false },
          { number: 3, text: '', gap: true },
        ],
        follow: false, jobName: 'fixture', copying: false,
      },
    })
    expect(wrapper.text()).toContain('missing')
  })
})

it('allows bright backgrounds and resets foreground independently', () => {
  const spans = parseAnsi('\x1b[1;32;104mok\x1b[39m!\x1b[0m plain')
  expect(spans.map(s => s.classes)).toEqual([['ansi-bold', 'ansi-fg-32', 'ansi-bg-104'], ['ansi-bold', 'ansi-bg-104'], []])
  expect(spans.map(s => s.text).join('')).toBe('ok! plain')
})
