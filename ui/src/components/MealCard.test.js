import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import MealCard from './MealCard.vue'

const meal = {
  id: 'm1',
  meal_description: 'Grilled chicken with broccoli',
  eaten_at: '2026-08-03T12:00:00.000Z',
  status: 'completed',
  nutrition: { calories: 400 },
}

// The actions live inside the expanded details, revealed by clicking the card.
const expand = async (wrapper) => {
  await wrapper.get('.meal').trigger('click')
}

describe('MealCard log-again', () => {
  it('emits log-again with the meal description when "Log again" is clicked', async () => {
    const wrapper = mount(MealCard, { props: { meal } })
    await expand(wrapper)

    const logAgain = wrapper.findAll('button').find((b) => b.text() === 'Log again')
    expect(logAgain).toBeTruthy()
    await logAgain.trigger('click')

    expect(wrapper.emitted('log-again')).toBeTruthy()
    expect(wrapper.emitted('log-again')[0]).toEqual(['Grilled chicken with broccoli'])
  })

  it('offers "Log again" even for a failed meal', async () => {
    const failed = { ...meal, status: 'failed', error_message: 'boom' }
    const wrapper = mount(MealCard, { props: { meal: failed } })
    await expand(wrapper)

    const labels = wrapper.findAll('button').map((b) => b.text())
    expect(labels).toContain('Log again')
  })
})
