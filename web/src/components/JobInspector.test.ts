import { mount, flushPromises } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import { describe, expect, it, vi } from 'vitest'
import type { JobRun } from '../api/engine'
import { messages } from '../i18n/messages'
import JobInspector from './JobInspector.vue'

vi.mock('../api/deployments', async () => {
  const actual = await vi.importActual<typeof import('../api/deployments')>('../api/deployments')
  return {
    ...actual,
    jobContext: vi.fn(async () => ({
      status: 200,
      body: {
        approval: {
          id: 'approval-1',
          pipeline_id: 'run-1',
          job_id: 'job-1',
          environment_id: 'env-1',
          environment_name: 'review',
          status: 'expired',
          required_count: 2,
          received_count: 0,
          can_approve: false,
          can_reject: false,
          deny_reason: 'expired',
          expires_at: '2026-12-27T00:00:00Z',
          payload_digest: 'abc',
          commit_sha: 'def',
        },
      },
    })),
  }
})

const job: JobRun = {
  id: 'job-1',
  name: 'publish',
  stage: 'deploy',
  status: 'approval_expired',
  manual: false,
  optional: false,
  allow_failure: false,
  needs: ['plan'],
  cancel_requested: false,
  attempts: [],
}

describe('job inspector approval context', () => {
  it('opens the approval tab for an expired approval gate', async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/jobs/:id', name: 'job', component: { template: '<div />' } }],
    })
    const wrapper = mount(JobInspector, {
      props: { job, projectId: 'project-1', writable: true, pending: false, now: 0 },
      global: {
        plugins: [createI18n({ legacy: false, locale: 'en', messages }), createPinia(), router],
      },
    })
    await flushPromises()
    expect(wrapper.get('[role="tab"][aria-selected="true"]').text()).toContain('Approval')
    expect(wrapper.text()).toContain('review')
    expect(wrapper.text()).toContain('0 / 2')
    await wrapper.setProps({ focusLogs: true })
    await wrapper.setProps({ job: { ...job, status: 'awaiting_approval' } })
    expect(wrapper.get('[role="tab"][aria-selected="true"]').text()).toContain('Logs')
    await flushPromises()
    expect(wrapper.emitted('reconcile')).toEqual([['job-1', 'expired']])
    await wrapper.setProps({ job: { ...job, status: 'awaiting_approval' } })
    expect(wrapper.emitted('reconcile')).toHaveLength(1)
    wrapper.unmount()
  })
})
