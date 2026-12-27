import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { describe, expect, it } from 'vitest'
import type { JobRun } from '../api/engine'
import { messages } from '../i18n/messages'
import PipelineGraph from './PipelineGraph.vue'

function job(name: string, status: JobRun['status'], manual = false): JobRun {
  return {
    id: name,
    name,
    stage: 'deploy',
    status,
    manual,
    optional: manual,
    allow_failure: false,
    needs: [],
    cancel_requested: false,
    attempts: [],
    group: 'stands',
    logical_name: 'deploy',
    instance_key: name.replace('deploy-', ''),
    display_name: `deploy / ${name.replace('deploy-', '')}`,
    matrix: { stand: name.replace('deploy-', '') },
  }
}

const jobs = [
  job('deploy-test-01', 'succeeded'),
  job('deploy-test-02', 'manual', true),
  job('deploy-test-03', 'manual', true),
]

function graph(writable = true) {
  return mount(PipelineGraph, {
    props: { stages: ['deploy'], jobs, selected: '', writable, pending: false, now: 0, storageKey: 'graph-test' },
    global: {
      plugins: [createI18n({ legacy: false, locale: 'en', messages })],
    },
  })
}

describe('pipeline graph groups', () => {
  it('collapses a matrix, filters one instance, and queues every manual member', async () => {
    sessionStorage.clear()
    const wrapper = graph()
    expect(wrapper.get('input').attributes('aria-label')).toBe('Search the graph')
    expect(wrapper.get('select').attributes('aria-label')).toBe('Graph status')
    expect(wrapper.text()).toContain('stands')
    expect(wrapper.text()).toContain('2 optional')
    expect(wrapper.text()).not.toContain('test-02')

    await wrapper.get('button[aria-label="Expand stands"]').trigger('click')
    expect(wrapper.text()).toContain('test-02')

    await wrapper.get('input').setValue('test-02')
    expect(wrapper.text()).toContain('test-02')
    expect(wrapper.text()).toContain('stands')
    expect(wrapper.text()).toContain('test-01')
    expect(wrapper.findAll('.graph-member')).toHaveLength(3)
    expect(wrapper.findAll('.graph-member[data-dimmed="true"]').map(node => node.text()).join(' ')).toContain('test-01')
    expect(wrapper.findAll('.graph-member').find(node => node.text().includes('test-02'))?.attributes('data-dimmed')).not.toBe('true')

    await wrapper.get('input').setValue('')
    await wrapper.get('select').setValue('manual')
    expect(wrapper.get('[data-dimmed="true"]').text()).toContain('test-01')
    expect(wrapper.text()).toContain('stands')

    await wrapper.get('input').setValue('')
    await wrapper.get('button[aria-label="Run manual jobs in stands"]').trigger('click')
    const emitted = wrapper.emitted('playGroup') ?? []
    expect(emitted).toHaveLength(1)
    const payload = emitted[0]?.[0] as { name: string; ids: string[] }
    expect(payload.name).toBe('stands')
    expect(payload.ids).toEqual(['deploy-test-02', 'deploy-test-03'])
  })
})

it('excludes restricted members and keeps disclosure across status refreshes', async () => {
  sessionStorage.clear()
  const wrapper = graph()
  await wrapper.get('button[aria-label="Expand stands"]').trigger('click')
  await wrapper.setProps({ jobs: jobs.map(item => item.id === 'deploy-test-02' ? { ...item, play_blocked: 'forbidden' as const } : item) })
  expect(wrapper.get('button[aria-label="No permission to run this job"]').attributes('disabled')).toBeDefined()
  await wrapper.get('button[aria-label="Run manual jobs in stands"]').trigger('click')
  expect(wrapper.emitted('playGroup')).toEqual([[{ name: 'stands', ids: ['deploy-test-03'] }]])
  await wrapper.setProps({ writable: false })
  expect(wrapper.findAll('.graph-play')).toHaveLength(0)
})

it('keeps a five-job chain readable with full names', () => {
  sessionStorage.clear()
  const chain = ['preflight', 'plan', 'apply', 'inventory', 'configure-after-apply'].map((name, index, names) => {
    const item = job(name, 'queued')
    item.stage = 'build'
    item.group = ''
    item.logical_name = ''
    item.display_name = ''
    item.matrix = {}
    item.manual = false
    item.optional = false
    item.needs = index ? [names[index - 1]] : []
    return item
  })
  const wrapper = mount(PipelineGraph, {
    props: { stages: ['build'], jobs: chain, selected: 'preflight', writable: false, pending: false, now: 0 },
    global: { plugins: [createI18n({ legacy: false, locale: 'en', messages })] },
  })
  expect(wrapper.findAll('.graph-job')).toHaveLength(5)
  expect(wrapper.text()).toContain('configure-after-apply')
  expect(wrapper.findAll('.graph-edges > path')).toHaveLength(4)
  const stage = wrapper.get('.graph-stage').attributes('style') || ''
  expect(Number.parseFloat(stage.replace(/[^\d.]/g, ''))).toBeGreaterThanOrEqual(188)
})

it('shows the server queue reason beside a waiting job', () => {
  sessionStorage.clear()
  const waiting = job('build-1', 'queued')
  waiting.stage = 'build'
  waiting.group = ''
  waiting.logical_name = ''
  waiting.display_name = ''
  waiting.matrix = {}
  waiting.manual = false
  waiting.optional = false
  waiting.queue_reason = 'runner_tags_mismatch'
  const wrapper = mount(PipelineGraph, {
    props: { stages: ['build'], jobs: [waiting], selected: '', writable: false, pending: false, now: 0 },
    global: { plugins: [createI18n({ legacy: false, locale: 'en', messages })] },
  })
  expect(wrapper.text()).toContain('Queued · A runner with the required tags')
  expect(wrapper.text()).not.toContain('slot')
})
