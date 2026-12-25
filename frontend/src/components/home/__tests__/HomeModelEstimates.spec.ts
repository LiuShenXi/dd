import { flushPromises, mount } from '@vue/test-utils'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { getHomeModelEstimates } from '@/api/homeProducts'
import { i18n, loadLocaleMessages } from '@/i18n'
import HomeModelEstimates from '../HomeModelEstimates.vue'

vi.mock('@/api/homeProducts', () => ({ getHomeModelEstimates: vi.fn() }))

const mountCard = () => mount(HomeModelEstimates, { global: { plugins: [i18n] } })

describe('HomeModelEstimates', () => {
  beforeAll(async () => {
    await Promise.all([loadLocaleMessages('zh'), loadLocaleMessages('en')])
    i18n.global.locale.value = 'zh'
  })

  it('keeps request order while comparing the token estimates for the same budget', async () => {
    vi.mocked(getHomeModelEstimates).mockResolvedValueOnce({
      budget_usd: 500,
      models: [
        { model: 'gpt-6.3-astra', estimated_tokens: 300_000_000 },
        { model: 'gpt-6.2-sol', estimated_tokens: 1_200_000_000 },
        { model: '<b>new-model</b>', estimated_tokens: null }
      ]
    })
    const card = mountCard()
    expect(card.attributes('aria-busy')).toBe('true')
    await flushPromises()
    expect(card.get('h2').text()).toBe('$500 额度能用多少 Token？')
    const rows = card.findAll('li')
    expect(rows).toHaveLength(3)
    expect(rows[0].text()).toContain('gpt-6.3-astra')
    expect(rows[0].text()).toContain('3亿')
    expect(rows[0].get('[style*="width"]').attributes('style')).toContain('25%')
    expect(rows[1].text()).toContain('12亿')
    expect(rows[1].get('[style*="width"]').attributes('style')).toContain('100%')
    expect(rows[2].text()).toContain('样本不足')
    expect(rows[2].text()).toContain('<b>new-model</b>')
    expect(rows[2].find('b').exists()).toBe(false)
    expect(card.find('button, select, input').exists()).toBe(false)
    i18n.global.locale.value = 'en'
    await flushPromises()
    expect(card.get('h2').text()).toContain('$500')
    expect(rows[1].text()).toContain('1.2B')
    card.unmount()
  })

  it('shows saved figures in order without describing them as recent usage', async () => {
    i18n.global.locale.value = 'zh'
    vi.mocked(getHomeModelEstimates).mockResolvedValueOnce({
      budget_usd: 500, manual: true,
      models: [
        { model: 'my-model', estimated_tokens: 440_000_000 },
        { model: 'my-second-model', estimated_tokens: 880_000_000 }
      ]
    })
    const card = mountCard()
    await flushPromises()
    expect(card.get('li').text()).toContain('my-model')
    expect(card.get('li').text()).toContain('4.4亿')
    expect(card.get('li div[style*="width"]').attributes('style')).toContain('50%')
    expect(card.text()).toContain('参考估算')
    expect(card.text()).not.toContain('过去 7 天')
    expect(card.find('button, select, input').exists()).toBe(false)
    card.unmount()
  })

  it('recovers from a failed request and never shows a made-up estimate for an empty day', async () => {
    i18n.global.locale.value = 'zh'
    vi.mocked(getHomeModelEstimates)
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce({ budget_usd: 500, models: [] })
    const card = mountCard()
    await flushPromises()
    expect(card.get('[role="status"]').text()).toContain('暂时无法获取估算')
    await card.get('button').trigger('click')
    await flushPromises()
    expect(card.get('[role="status"]').text()).toContain('暂无可用的模型估算')
    expect(card.find('li').exists()).toBe(false)
    card.unmount()
  })
})
