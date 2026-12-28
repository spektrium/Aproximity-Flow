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
    expect(wrapper.get('.app-select').attributes('aria-label')).toBe('Graph status')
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
    wrapper.getComponent({ name: 'AppSelect' }).vm.$emit('update:modelValue', 'manual')
    await wrapper.vm.$nextTick()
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

it('keeps a five-job chain at actual size when the viewport is narrower than the board', async () => {
  sessionStorage.clear()
  const width = Object.getOwnPropertyDescriptor(Element.prototype, 'clientWidth')
  const height = Object.getOwnPropertyDescriptor(Element.prototype, 'clientHeight')
  Object.defineProperty(Element.prototype, 'clientWidth', {
    configurable: true,
    get() { return (this as HTMLElement).classList?.contains('graph-viewport') ? 420 : 0 },
  })
  Object.defineProperty(Element.prototype, 'clientHeight', {
    configurable: true,
    get() { return (this as HTMLElement).classList?.contains('graph-viewport') ? 280 : 0 },
  })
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
    attachTo: document.body,
    global: { plugins: [createI18n({ legacy: false, locale: 'en', messages })] },
  })
  try {
    await wrapper.vm.$nextTick()
    expect(wrapper.get('.graph-zoom').text()).toBe('100%')
  } finally {
    wrapper.unmount()
    if (width) Object.defineProperty(Element.prototype, 'clientWidth', width)
    if (height) Object.defineProperty(Element.prototype, 'clientHeight', height)
  }
})

it('keeps a five-job chain at a readable width on a wide canvas', async () => {
  sessionStorage.clear()
  const width = Object.getOwnPropertyDescriptor(Element.prototype, 'clientWidth')
  Object.defineProperty(Element.prototype, 'clientWidth', {
    configurable: true,
    get() { return (this as HTMLElement).classList?.contains('graph-viewport') ? 1600 : 0 },
  })
  const chain = ['step-1', 'step-2', 'step-3', 'step-4', 'step-5'].map((name, index, names) => {
    const item = job(name, 'succeeded')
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
    props: { stages: ['build'], jobs: chain, selected: 'step-1', writable: false, pending: false, now: 0 },
    attachTo: document.body,
    global: { plugins: [createI18n({ legacy: false, locale: 'en', messages })] },
  })
  try {
    await wrapper.vm.$nextTick()
    const stage = Number.parseFloat((wrapper.get('.graph-stage').attributes('style') || '').replace(/[^\d.]/g, ''))
    expect(stage).toBeGreaterThanOrEqual(148)
    expect(stage).toBeLessThanOrEqual(220)
  } finally {
    wrapper.unmount()
    if (width) Object.defineProperty(Element.prototype, 'clientWidth', width)
  }
})

it('shrinks a five-job chain to the viewport without dropping below a readable width', async () => {
  sessionStorage.clear()
  const width = Object.getOwnPropertyDescriptor(Element.prototype, 'clientWidth')
  Object.defineProperty(Element.prototype, 'clientWidth', {
    configurable: true,
    get() { return (this as HTMLElement).classList?.contains('graph-viewport') ? 900 : 0 },
  })
  const wrapper = mount(PipelineGraph, {
    props: { stages: ['build'], jobs: chainJobs(5), selected: 'n-1', writable: false, pending: false, now: 0 },
    attachTo: document.body,
    global: { plugins: [createI18n({ legacy: false, locale: 'en', messages })] },
  })
  try {
    await wrapper.vm.$nextTick()
    const stage = Number.parseFloat((wrapper.get('.graph-stage').attributes('style') || '').replace(/[^\d.]/g, ''))
    expect(stage).toBeGreaterThanOrEqual(148)
    expect(stage).toBeLessThan(188)
    const board = Number.parseFloat((wrapper.get('.graph-board').attributes('style') || '').match(/width:\s*([\d.]+)px/)?.[1] || '0')
    expect(board).toBeLessThanOrEqual(900)
    expect(wrapper.get('.graph-zoom').text()).toBe('100%')
  } finally {
    wrapper.unmount()
    if (width) Object.defineProperty(Element.prototype, 'clientWidth', width)
  }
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
  expect(Number.parseFloat(stage.replace(/[^\d.]/g, ''))).toBeGreaterThanOrEqual(132)
})

it('keeps a long chain on a readable node width instead of a single clipped strip', () => {
  sessionStorage.clear()
  const chain = Array.from({ length: 20 }, (_, index) => {
    const item = job('n-' + (index + 1), 'queued')
    item.stage = 'build'
    item.group = ''
    item.logical_name = ''
    item.display_name = ''
    item.matrix = {}
    item.manual = false
    item.optional = false
    item.needs = index ? ['n-' + index] : []
    return item
  })
  const wrapper = mount(PipelineGraph, {
    props: { stages: ['build'], jobs: chain, selected: 'n-1', writable: false, pending: false, now: 0 },
    global: { plugins: [createI18n({ legacy: false, locale: 'en', messages })] },
  })
  expect(wrapper.findAll('.graph-job')).toHaveLength(20)
  expect(wrapper.findAll('.graph-edges > path')).toHaveLength(19)
  const stage = wrapper.get('.graph-stage').attributes('style') || ''
  expect(Number.parseFloat(stage.replace(/[^\d.]/g, ''))).toBeGreaterThanOrEqual(176)
})

it('keeps folded connectors inside the board and on each row', async () => {
  sessionStorage.clear()
  const width = Object.getOwnPropertyDescriptor(Element.prototype, 'clientWidth')
  Object.defineProperty(Element.prototype, 'clientWidth', {
    configurable: true,
    get() { return (this as HTMLElement).classList?.contains('graph-viewport') ? 640 : 0 },
  })
  const chain = Array.from({ length: 20 }, (_, index) => {
    const item = job('n-' + (index + 1), 'queued')
    item.stage = 'build'
    item.group = ''
    item.logical_name = ''
    item.display_name = ''
    item.matrix = {}
    item.manual = false
    item.optional = false
    item.needs = index ? ['n-' + index] : []
    return item
  })
  const wrapper = mount(PipelineGraph, {
    props: { stages: ['build'], jobs: chain, selected: 'n-1', writable: false, pending: false, now: 0 },
    attachTo: document.body,
    global: { plugins: [createI18n({ legacy: false, locale: 'en', messages })] },
  })
  try {
    await wrapper.vm.$nextTick()
    expect(wrapper.get('.graph-columns').attributes('data-folded')).toBe('true')
    const boardHeight = Number.parseFloat((wrapper.get('.graph-board').attributes('style') || '').match(/min-height:\s*([\d.]+)px/)?.[1] || '0')
    const paths = wrapper.findAll('.graph-edges > path').map(node => node.attributes('d') || '')
    expect(paths).toHaveLength(19)
    const anchors = paths.map(path => [...path.matchAll(/[ ,](\d+(?:\.\d+)?),(\d+(?:\.\d+)?)/g)].map(match => Number(match[2])))
    const ys = anchors.flat()
    expect(Math.max(...ys)).toBeLessThanOrEqual(boardHeight)
    const rowCenters = [...new Set(ys.map(value => Math.round(value)))].sort((a, b) => a - b)
    expect(rowCenters[0]).toBe(56)
    expect(rowCenters[1] - rowCenters[0]).toBe(100)
  } finally {
    wrapper.unmount()
    if (width) Object.defineProperty(Element.prototype, 'clientWidth', width)
  }
})

function chainJobs(count: number) {
  return Array.from({ length: count }, (_, index) => {
    const item = job('n-' + (index + 1), 'queued')
    item.stage = 'build'
    item.group = ''
    item.logical_name = ''
    item.display_name = ''
    item.matrix = {}
    item.manual = false
    item.optional = false
    item.needs = index ? ['n-' + index] : []
    return item
  })
}

it('keeps a long chain readable until the user asks to fit the graph', async () => {
  sessionStorage.clear()
  const width = Object.getOwnPropertyDescriptor(Element.prototype, 'clientWidth')
  const height = Object.getOwnPropertyDescriptor(Element.prototype, 'clientHeight')
  Object.defineProperty(Element.prototype, 'clientWidth', {
    configurable: true,
    get() { return (this as HTMLElement).classList?.contains('graph-viewport') ? 640 : 0 },
  })
  Object.defineProperty(Element.prototype, 'clientHeight', {
    configurable: true,
    get() { return (this as HTMLElement).classList?.contains('graph-viewport') ? 280 : 0 },
  })
  const wrapper = mount(PipelineGraph, {
    props: { stages: ['build'], jobs: chainJobs(50), selected: 'n-1', writable: false, pending: false, now: 0 },
    attachTo: document.body,
    global: { plugins: [createI18n({ legacy: false, locale: 'en', messages })] },
  })
  try {
    await wrapper.vm.$nextTick()
    expect(wrapper.get('.graph-zoom').text()).toBe('100%')
    expect(wrapper.find('.graph-minimap').exists()).toBe(true)
    expect(wrapper.get('.graph-columns').attributes('data-folded')).toBe('true')
    const paths = wrapper.findAll('.graph-edges > path').map(node => node.attributes('d') || '')
    expect(paths.some(path => path.includes(' V') && path.split(' H').length >= 3)).toBe(true)
    const stageBefore = Number.parseFloat((wrapper.get('.graph-stage').attributes('style') || '').replace(/[^\d.]/g, ''))
    await wrapper.get('button[aria-label="Fit graph"]').trigger('click')
    await wrapper.vm.$nextTick()
    await wrapper.vm.$nextTick()
    const fitted = Number.parseInt(wrapper.get('.graph-zoom').text(), 10)
    expect(fitted).toBeLessThan(100)
    expect(fitted).toBeGreaterThanOrEqual(12)
    const stageAfter = Number.parseFloat((wrapper.get('.graph-stage').attributes('style') || '').replace(/[^\d.]/g, ''))
    expect(stageAfter).toBeLessThan(stageBefore)
    expect(stageAfter).toBeLessThanOrEqual(132)
    expect(wrapper.get('.graph-viewport').attributes('data-fitting')).toBe('true')
    const board = wrapper.get('.graph-board').attributes('style') || ''
    const boardHeight = Number.parseFloat(board.match(/min-height:\s*([\d.]+)px/)?.[1] || '0')
    expect(boardHeight * (fitted / 100)).toBeLessThanOrEqual(280)
    const boardWidth = Number.parseFloat(board.match(/width:\s*([\d.]+)px/)?.[1] || '0')
    expect(boardWidth * (fitted / 100)).toBeGreaterThan(280)
  } finally {
    wrapper.unmount()
    if (width) Object.defineProperty(Element.prototype, 'clientWidth', width)
    if (height) Object.defineProperty(Element.prototype, 'clientHeight', height)
  }
})

it('fits a five-job chain when the readable board is wider than the viewport', async () => {
  sessionStorage.clear()
  const width = Object.getOwnPropertyDescriptor(Element.prototype, 'clientWidth')
  const height = Object.getOwnPropertyDescriptor(Element.prototype, 'clientHeight')
  Object.defineProperty(Element.prototype, 'clientWidth', {
    configurable: true,
    get() { return (this as HTMLElement).classList?.contains('graph-viewport') ? 824 : 0 },
  })
  Object.defineProperty(Element.prototype, 'clientHeight', {
    configurable: true,
    get() { return (this as HTMLElement).classList?.contains('graph-viewport') ? 420 : 0 },
  })
  const wrapper = mount(PipelineGraph, {
    props: { stages: ['build'], jobs: chainJobs(5), selected: 'n-1', writable: false, pending: false, now: 0 },
    attachTo: document.body,
    global: { plugins: [createI18n({ legacy: false, locale: 'en', messages })] },
  })
  try {
    await wrapper.vm.$nextTick()
    expect(wrapper.get('.graph-columns').attributes('data-folded')).toBe('true')
    await wrapper.get('button[aria-label="Fit graph"]').trigger('click')
    await wrapper.vm.$nextTick()
    await wrapper.vm.$nextTick()
    const fitted = Number.parseInt(wrapper.get('.graph-zoom').text(), 10)
    expect(fitted).toBeGreaterThanOrEqual(12)
    expect(fitted).toBeLessThanOrEqual(100)
    const board = wrapper.get('.graph-board').attributes('style') || ''
    const boardWidth = Number.parseFloat(board.match(/width:\s*([\d.]+)px/)?.[1] || '0')
    expect(boardWidth * (fitted / 100)).toBeLessThanOrEqual(824)
  } finally {
    wrapper.unmount()
    if (width) Object.defineProperty(Element.prototype, 'clientWidth', width)
    if (height) Object.defineProperty(Element.prototype, 'clientHeight', height)
  }
})

it('keeps Fit at actual size when the graph already fits the viewport', async () => {
  sessionStorage.clear()
  const width = Object.getOwnPropertyDescriptor(Element.prototype, 'clientWidth')
  const height = Object.getOwnPropertyDescriptor(Element.prototype, 'clientHeight')
  Object.defineProperty(Element.prototype, 'clientWidth', {
    configurable: true,
    get() { return (this as HTMLElement).classList?.contains('graph-viewport') ? 1200 : 0 },
  })
  Object.defineProperty(Element.prototype, 'clientHeight', {
    configurable: true,
    get() { return (this as HTMLElement).classList?.contains('graph-viewport') ? 420 : 0 },
  })
  const wrapper = mount(PipelineGraph, {
    props: { stages: ['build'], jobs: chainJobs(5), selected: 'n-1', writable: false, pending: false, now: 0 },
    attachTo: document.body,
    global: { plugins: [createI18n({ legacy: false, locale: 'en', messages })] },
  })
  try {
    await wrapper.vm.$nextTick()
    expect(wrapper.get('.graph-zoom').text()).toBe('100%')
    await wrapper.get('button[aria-label="Fit graph"]').trigger('click')
    await wrapper.vm.$nextTick()
    await wrapper.vm.$nextTick()
    expect(wrapper.get('.graph-zoom').text()).toBe('100%')
  } finally {
    wrapper.unmount()
    if (width) Object.defineProperty(Element.prototype, 'clientWidth', width)
    if (height) Object.defineProperty(Element.prototype, 'clientHeight', height)
  }
})

it('shrinks a five-job chain so a medium canvas keeps four readable jobs on the first row', async () => {
  sessionStorage.clear()
  const width = Object.getOwnPropertyDescriptor(Element.prototype, 'clientWidth')
  Object.defineProperty(Element.prototype, 'clientWidth', {
    configurable: true,
    get() { return (this as HTMLElement).classList?.contains('graph-viewport') ? 740 : 0 },
  })
  const wrapper = mount(PipelineGraph, {
    props: { stages: ['build'], jobs: chainJobs(5), selected: 'n-1', writable: false, pending: false, now: 0 },
    attachTo: document.body,
    global: { plugins: [createI18n({ legacy: false, locale: 'en', messages })] },
  })
  try {
    await wrapper.vm.$nextTick()
    expect(wrapper.get('.graph-columns').attributes('data-folded')).toBe('true')
    expect(wrapper.get('.graph-zoom').text()).toBe('100%')
    const board = Number.parseFloat((wrapper.get('.graph-board').attributes('style') || '').match(/width:\s*([\d.]+)px/)?.[1] || '0')
    expect(board).toBeLessThanOrEqual(700)
    expect(board).toBeGreaterThan(148 * 3)
  } finally {
    wrapper.unmount()
    if (width) Object.defineProperty(Element.prototype, 'clientWidth', width)
  }
})

it('reflows a five-job chain on a narrow canvas instead of clipping the last jobs', async () => {
  sessionStorage.clear()
  const width = Object.getOwnPropertyDescriptor(Element.prototype, 'clientWidth')
  Object.defineProperty(Element.prototype, 'clientWidth', {
    configurable: true,
    get() { return (this as HTMLElement).classList?.contains('graph-viewport') ? 420 : 0 },
  })
  const wrapper = mount(PipelineGraph, {
    props: { stages: ['build'], jobs: chainJobs(5), selected: 'n-1', writable: false, pending: false, now: 0 },
    attachTo: document.body,
    global: { plugins: [createI18n({ legacy: false, locale: 'en', messages })] },
  })
  try {
    await wrapper.vm.$nextTick()
    expect(wrapper.get('.graph-columns').attributes('data-folded')).toBe('true')
    expect(wrapper.get('.graph-zoom').text()).toBe('100%')
    const board = Number.parseFloat((wrapper.get('.graph-board').attributes('style') || '').match(/width:\s*([\d.]+)px/)?.[1] || '0')
    expect(board).toBeLessThanOrEqual(420)
  } finally {
    wrapper.unmount()
    if (width) Object.defineProperty(Element.prototype, 'clientWidth', width)
  }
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
  expect(wrapper.get('.graph-select small').text()).toBe('Queued')
  expect(wrapper.get('.graph-select').attributes('aria-description')).toBe('Queued · A runner with the required tags')
  expect(wrapper.get('.graph-select small').attributes('title')).toBe('Queued · A runner with the required tags')
  expect(wrapper.text()).not.toContain('slot')
})

it('keeps explicit graph zoom and group disclosure scoped to the run', async () => {
  sessionStorage.clear()
  const first = graph()
  await first.get('button[aria-label="Expand stands"]').trigger('click')
  await first.get('button[aria-label="Zoom in"]').trigger('click')
  first.unmount()
  const again = graph()
  await again.vm.$nextTick()
  expect(again.get('.graph-zoom').text()).toBe('115%')
  expect(again.findAll('.graph-member')).toHaveLength(3)
  expect(again.get('.graph-group-head .status-icon svg').attributes('width')).toBe('16')
  again.unmount()
})
