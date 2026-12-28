import { mount } from '@vue/test-utils'
import { defineComponent, h, nextTick, ref, type Ref } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { JobRun } from '../api/engine'
import { defaults, pickJob, readPrefs, useWorkspace } from './runWorkspace'

afterEach(() => {
  vi.restoreAllMocks()
  localStorage.clear()
})

function mountWorkspace(user: Ref<string>) {
  let workspace!: ReturnType<typeof useWorkspace>
  const wrapper = mount(defineComponent({ setup() {
    workspace = useWorkspace(user, ref('overview'))
    return () => h('div')
  } }))
  return { wrapper, workspace }
}

describe('run preferences', () => {
  it('only migrates a valid legacy side width, without switching layout', () => {
    expect(readPrefs('a')).toEqual(defaults())
    for (const value of ['', 'null', '0', '28px', 'Infinity', '80']) {
      localStorage.setItem('aflow.pipeline.inspectorSize', value)
      expect(readPrefs('a')).toEqual(defaults())
    }
    localStorage.setItem('aflow.pipeline.inspectorSize', '41')
    expect(readPrefs('a')).toEqual({ ...defaults(), right: 41 })
  })

  it('ignores broken, unknown and inaccessible data and clamps each axis separately', () => {
    for (const value of ['{', 'null', '{"version":3,"side":true}']) {
      localStorage.setItem('a', value)
      expect(readPrefs('a')).toEqual(defaults())
    }
    localStorage.setItem('a', '{"version":1,"side":"yes","right":90,"jobs":1,"bottom":null,"query":"private"}')
    expect(readPrefs('a')).toEqual({ ...defaults(), right: 56, jobs: 23 })
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => { throw new Error() })
    expect(readPrefs('a')).toEqual(defaults())
  })

  it('migrates display settings before organization selection and restores them on account return', async () => {
    const user = ref('a')
    localStorage.setItem('aflow.workspace.a', JSON.stringify({ version: 2, terminal: 'dark', query: 'private' }))
    const { wrapper, workspace } = mountWorkspace(user)
    expect(workspace.prefs.value.terminal).toBe('dark')
    localStorage.setItem('aflow.workspace.a', 'org-1')
    workspace.prefs.value.side = true
    await nextTick()
    user.value = 'b'
    expect(workspace.prefs.value).toEqual(defaults())
    user.value = 'a'
    expect(workspace.prefs.value).toEqual({ ...defaults(), side: true, terminal: 'dark' })
    expect(localStorage.getItem('aflow.workspace.a')).toBe('org-1')
    expect(localStorage.getItem('aflow.runWorkspace.a')).not.toContain('private')
    wrapper.unmount()
  })

  it('keeps the side preference across narrow fallback and resets for another account', async () => {
    const user = ref('a')
    const { wrapper, workspace } = mountWorkspace(user)
    workspace.prefs.value.side = true
    expect(workspace.layout.value).toBe('bottom')
    await nextTick()
    expect(readPrefs('aflow.runWorkspace.a').side).toBe(true)
    expect(localStorage.getItem('aflow.workspace.a')).toBeNull()
    user.value = 'b'
    expect(workspace.prefs.value).toEqual(defaults())
    const handle = { setPointerCapture: vi.fn(), hasPointerCapture: () => true, releasePointerCapture: vi.fn() }
    const event = { button: 0, pointerId: 9, currentTarget: handle } as unknown as PointerEvent
    workspace.start(event)
    workspace.stop(event)
    workspace.start(event)
    wrapper.unmount()
    expect(handle.releasePointerCapture).toHaveBeenCalledTimes(2)
  })
})

it('prefers valid links then stable selection, gates, faults, running and playable jobs', () => {
  const jobs = ['pending','manual','running','failed','awaiting_approval'].map(status => ({ id: status, status } as JobRun))
  expect(pickJob(jobs, 'manual', 'failed')?.id).toBe('manual')
  expect(pickJob(jobs, undefined, 'running')?.id).toBe('running')
  for (let i = jobs.length; i > 0; i--) expect(pickJob(jobs.slice(0, i), 'other', 'removed')).toBe(jobs[i-1])
  expect(pickJob([jobs[0], { ...jobs[1], play_blocked: 'forbidden' }], null)).toBe(jobs[0])
  expect(pickJob([], undefined)).toBeUndefined()
})

it('migrates v1 display settings without copying unknown data and validates terminal overrides', () => {
  const previous = { side: true, right: 42, jobs: 28, bottom: 37, stages: true, wrapped: true, numbered: false, timestamps: true, follow: false }
  localStorage.setItem('a', JSON.stringify({ ...previous, version: 1, terminal: 'dark', search: 'sensitive' }))
  expect(readPrefs('a')).toEqual({ ...defaults(), ...previous, terminal: 'app', version: 2 })
  for (const terminal of ['dark', 'light', 'system', null, 1]) {
    localStorage.setItem('a', JSON.stringify({ version: 2, terminal }))
    expect(readPrefs('a').terminal).toBe(terminal === 'dark' || terminal === 'light' ? terminal : 'app')
  }
})
