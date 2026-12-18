import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import { getHomeProducts } from '@/api/homeProducts'
import zh from '@/i18n/locales/zh/landing'
import PlanRulesView from '../PlanRulesView.vue'

vi.mock('@/api/homeProducts', () => ({ getHomeProducts: vi.fn() }))
vi.mock('vue-router', () => ({ useRoute: () => ({ params: { productId: 'claude-weekly' } }) }))

async function mountRules(hidden = false) {
  vi.mocked(getHomeProducts).mockResolvedValueOnce({
    gpt_carpool: { enabled: false, status: 'available', rules: [], tiers: [] },
    claude_weekly: {
      enabled: true,
      status: 'pilot',
      plan_id: 3,
      plan_name: 'Weekly',
      price_cny: 99,
      original_price: null,
      quota_usd: '120.00000000',
      rate_multiplier: 0.2,
      duration_days: 7,
      copy: hidden ? { name: '', tagline: '' } : { name: '体验周卡', tagline: '限时开放' },
      rules: hidden ? [] : ['每周 ${quota} 额度', '{rate} 倍率'],
      hide_rules: hidden
    },
    contact: ''
  })
  const wrapper = mount(PlanRulesView, {
    global: {
      plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh } })],
      stubs: { RouterLink: RouterLinkStub, Icon: true, LocaleSwitcher: true }
    }
  })
  await flushPromises()
  return wrapper
}

describe('PlanRulesView', () => {
  it('renders the card copy and resolves rule variables from the linked plan', async () => {
    const wrapper = await mountRules()
    expect(wrapper.get('h1').text()).toBe('体验周卡')
    expect(wrapper.text()).toContain('限时开放')
    expect(wrapper.findAll('li').map((item) => item.text())).toEqual(['每周 $120 额度', '0.2 倍率'])
  })

  it('hides explicitly cleared content without falling back to the default copy', async () => {
    const wrapper = await mountRules(true)
    expect(wrapper.find('h1, section').exists()).toBe(false)
    expect(wrapper.text()).not.toContain(zh.home.products.claudeWeekly.tagline)
    expect(wrapper.get('[data-testid="plan-rules-pending"]').text()).toBe(zh.home.products.docPending)
  })
})
