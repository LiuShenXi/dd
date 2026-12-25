import { enableAutoUnmount, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import HomeEstimateInput from '../HomeEstimateInput.vue'

enableAutoUnmount(afterEach)

const props = {
  id: 'model-1', label: '模型 1', placeholder: '选择或输入模型', modelValue: 'astra', filter: true,
  options: [{ label: 'Astra', value: 'astra' }, { label: 'Gemini', value: 'gemini' }]
}

describe('HomeEstimateInput', () => {
  it('opens the full list, searches while typing and preserves custom text on Enter, Tab and blur', async () => {
    const wrapper = mount(HomeEstimateInput, { props })
    const input = wrapper.get('input')
    await input.trigger('focus')
    expect(wrapper.findAll('[role=option]')).toHaveLength(2)
    await input.setValue('GeM')
    expect(wrapper.get('[role=listbox]').text()).toBe('Gemini')
    await input.trigger('keydown', { key: 'Enter' })
    expect(input.element.value).toBe('GeM')
    await input.setValue('新模型')
    expect(input.attributes('aria-expanded')).toBe('false')
    await input.trigger('keydown', { key: 'Tab' })
    await input.trigger('blur')
    expect(wrapper.emitted('update:modelValue')).toEqual([['GeM'], ['新模型']])
    await input.trigger('click')
    expect(wrapper.findAll('[role=option]')).toHaveLength(2)
    await wrapper.get('button').trigger('click')
    expect(input.attributes('aria-expanded')).toBe('false')
  })

  it('keeps equal estimates on separate dates and skips missing values for clicks and keyboard navigation', async () => {
    const wrapper = mount(HomeEstimateInput, { props: {
      ...props, filter: false, modelValue: '',
      options: [
        { label: '12-25 暂无样本', value: '', disabled: true },
        { label: '12-24 4亿', value: '400000000' },
        { label: '12-23 4亿', value: '400000000' }
      ]
    } })
    const input = wrapper.get('input')
    await input.setValue('5.2亿')
    const options = wrapper.findAll('[role=option]')
    expect(options).toHaveLength(3)
    await options[0].trigger('click')
    expect(input.element.value).toBe('5.2亿')
    await input.trigger('keydown', { key: 'ArrowDown' })
    expect(input.attributes('aria-activedescendant')).toBe(options[1].attributes('id'))
    await input.trigger('keydown', { key: 'ArrowUp' })
    expect(input.attributes('aria-activedescendant')).toBe(options[2].attributes('id'))
    await input.trigger('keydown', { key: 'Enter' })
    expect(input.element.value).toBe('400000000')
    expect(wrapper.find('[role=listbox]').exists()).toBe(false)
  })

  it('respects IME composition, Escape and a disabled input', async () => {
    const wrapper = mount(HomeEstimateInput, { props })
    const input = wrapper.get('input')
    await wrapper.get('button').trigger('click')
    await input.trigger('keydown', { key: 'ArrowUp' })
    await input.trigger('keydown', { key: 'Enter', isComposing: true })
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    expect(input.attributes('aria-expanded')).toBe('true')
    await input.trigger('keydown', { key: 'Escape' })
    expect(input.attributes('aria-expanded')).toBe('false')
    await input.trigger('click')
    await wrapper.findAll('[role=option]')[1].trigger('click')
    expect(wrapper.emitted('update:modelValue')).toEqual([['gemini']])
    await input.trigger('click')
    await wrapper.setProps({ disabled: true })
    expect(input.element.disabled).toBe(true)
    expect(wrapper.find('[role=listbox]').exists()).toBe(false)
  })
})
