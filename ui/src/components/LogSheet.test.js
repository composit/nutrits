import { describe, it, expect, vi } from 'vitest'
import { mount } from '@vue/test-utils'

// Isolate the sheet from the network layer; submit is not exercised here.
vi.mock('../services/api', () => ({
  submitMealForAnalysis: vi.fn(),
}))

import LogSheet from './LogSheet.vue'

describe('LogSheet initialDescription', () => {
  it('seeds the description textarea from the initialDescription prop', () => {
    const wrapper = mount(LogSheet, {
      props: { initialDescription: 'Grilled chicken with broccoli' },
    })
    const textarea = wrapper.get('#log-description')
    expect(textarea.element.value).toBe('Grilled chicken with broccoli')
  })

  it('enables Analyze when prefilled and the sheet is idle', () => {
    const wrapper = mount(LogSheet, {
      props: { initialDescription: 'Grilled chicken with broccoli' },
    })
    // The primary action is the last BaseButton; it should not be disabled.
    const buttons = wrapper.findAllComponents({ name: 'BaseButton' })
    const analyze = buttons[buttons.length - 1]
    expect(analyze.props('disabled')).toBe(false)
  })

  it('defaults to an empty textarea when no prop is given', () => {
    const wrapper = mount(LogSheet)
    expect(wrapper.get('#log-description').element.value).toBe('')
  })
})
