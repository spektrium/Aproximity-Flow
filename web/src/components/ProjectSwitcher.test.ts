import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import { describe, expect, it } from 'vitest'
import { messages } from '../i18n/messages'
import ProjectSwitcher from './ProjectSwitcher.vue'

const project = {
  id: 'proj-1',
  organization_id: 'org-1',
  organization_name: 'Lab',
  name: 'n100-lab',
  slug: 'n100-lab',
  role: 'admin',
  created_at: '',
}

describe('project switcher', () => {
  it('shows the current project name before the catalog arrives', async () => {
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/projects', component: { template: '<div />' } }] })
    const wrapper = mount(ProjectSwitcher, {
      props: { projectID: project.id, current: project, choices: [], loading: true, failed: false, compact: false },
      attachTo: document.body,
      global: { plugins: [createI18n({ legacy: false, locale: 'en', messages }), router] },
    })
    expect(wrapper.get('.project-switcher-trigger').text()).toContain('n100-lab')
    expect(wrapper.get('.project-switcher-trigger').text()).not.toBe('')
    await wrapper.get('.project-switcher-trigger').trigger('click')
    await wrapper.vm.$nextTick()
    expect(document.body.textContent).toContain('n100-lab')
    wrapper.unmount()
  })

  it('explains a failed catalog instead of leaving an empty control', () => {
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/projects', component: { template: '<div />' } }] })
    const wrapper = mount(ProjectSwitcher, {
      props: { projectID: 'missing', choices: [], loading: false, failed: true, compact: false },
      global: { plugins: [createI18n({ legacy: false, locale: 'en', messages }), router] },
    })
    expect(wrapper.get('.project-switcher-trigger').text()).toContain('Projects could not be loaded.')
  })
})
