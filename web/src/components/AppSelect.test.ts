import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import AppSelect from './AppSelect.vue'

describe('app select', () => {
  it('does not become the implicit submit control of a form', async () => {
    const wrapper = mount({
      components: { AppSelect },
      template: `
        <form @submit.prevent="submitted = true">
          <input id="name" />
          <AppSelect model-value="member" label="Role" :options="[{ value: 'member', label: 'Member' }]" />
          <button type="submit">Create</button>
          <output>{{ submitted }}</output>
        </form>
      `,
      data: () => ({ submitted: false }),
    }, { attachTo: document.body })
    expect(wrapper.get('.app-select').attributes('type')).toBe('button')
    await wrapper.get('#name').trigger('keydown.enter')
    wrapper.get('form').element.requestSubmit()
    await wrapper.vm.$nextTick()
    expect(wrapper.get('output').text()).toBe('true')
    wrapper.unmount()
  })
})
