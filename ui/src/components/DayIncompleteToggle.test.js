import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import DayIncompleteToggle from './DayIncompleteToggle.vue'

describe('DayIncompleteToggle', () => {
  it('offers to mark the day incomplete when off, and emits true', async () => {
    const wrapper = mount(DayIncompleteToggle, { props: { incomplete: false } })
    const btn = wrapper.get('button')

    expect(btn.text()).toBe('Mark incomplete')
    expect(btn.classes()).not.toContain('on')
    expect(btn.attributes('aria-pressed')).toBe('false')

    await btn.trigger('click')
    expect(wrapper.emitted('toggle')).toEqual([[true]])
  })

  it('shows the incomplete state when on, and emits false', async () => {
    const wrapper = mount(DayIncompleteToggle, { props: { incomplete: true } })
    const btn = wrapper.get('button')

    expect(btn.text()).toBe('Incomplete ✓')
    expect(btn.classes()).toContain('on')
    expect(btn.attributes('aria-pressed')).toBe('true')

    await btn.trigger('click')
    expect(wrapper.emitted('toggle')).toEqual([[false]])
  })
})
