import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import DayCompleteToggle from './DayCompleteToggle.vue'

describe('DayCompleteToggle', () => {
  it('offers to mark the day complete when off, and emits true', async () => {
    const wrapper = mount(DayCompleteToggle, { props: { complete: false } })
    const btn = wrapper.get('button')

    expect(btn.text()).toBe('Mark complete')
    expect(btn.classes()).not.toContain('on')
    expect(btn.attributes('aria-pressed')).toBe('false')

    await btn.trigger('click')
    expect(wrapper.emitted('toggle')).toEqual([[true]])
  })

  it('shows the complete state when on, and emits false', async () => {
    const wrapper = mount(DayCompleteToggle, { props: { complete: true } })
    const btn = wrapper.get('button')

    expect(btn.text()).toBe('Complete ✓')
    expect(btn.classes()).toContain('on')
    expect(btn.attributes('aria-pressed')).toBe('true')

    await btn.trigger('click')
    expect(wrapper.emitted('toggle')).toEqual([[false]])
  })
})
