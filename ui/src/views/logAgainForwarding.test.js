import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import TodayView from './TodayView.vue'
import HistoryView from './HistoryView.vue'
import MealCard from '../components/MealCard.vue'

const meal = {
  id: 'm1',
  meal_description: 'Oatmeal with berries',
  // Use "today" so it survives both views' date filters.
  eaten_at: new Date().toISOString(),
  status: 'completed',
  nutrition: { calories: 300 },
}

describe('views forward log-again from MealCard', () => {
  it('TodayView re-emits log-again with the description', () => {
    const wrapper = mount(TodayView, { props: { meals: [meal], targets: null } })
    wrapper.findComponent(MealCard).vm.$emit('log-again', meal.meal_description)
    expect(wrapper.emitted('log-again')[0]).toEqual(['Oatmeal with berries'])
  })

  it('HistoryView re-emits log-again with the description', () => {
    const wrapper = mount(HistoryView, { props: { meals: [meal] } })
    wrapper.findComponent(MealCard).vm.$emit('log-again', meal.meal_description)
    expect(wrapper.emitted('log-again')[0]).toEqual(['Oatmeal with berries'])
  })
})
