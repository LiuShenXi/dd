import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import { getPublicPages } from '@/api/publicPages'
import { pages } from '@/__tests__/publicPageFixtures'
import { getHomeProducts } from '@/api/homeProducts'
import zh from '@/i18n/locales/zh/landing'
import common from '@/i18n/locales/zh/common'
import PlanRulesView from '../PlanRulesView.vue'

vi.mock('@/api/publicPages', () => ({ getPublicPages: vi.fn().mockResolvedValue([]) }))
vi.mock('@/stores', () => ({ useAuthStore: () => ({ isAdmin: false, isAuthenticated: false }) }))
vi.mock('@/api/homeProducts', () => ({ getHomeProducts: vi.fn() }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ cachedPublicSettings: { site_name: '海上列车' } }) }))
vi.mock('vue-router', () => ({ useRoute: () => ({ params: { productId: 'claude-weekly' } }) }))

async function mountRules(hidden = false, markdown?: string) {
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
      rules_markdown: markdown,
      hide_rules: hidden
    },
    contact: ''
  })
  const wrapper = mount(PlanRulesView, {
    global: {
      plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { ...zh, ...common } } })],
      stubs: { RouterLink: RouterLinkStub, Icon: true, LocaleSwitcher: true }
    }
  })
  await flushPromises()
  return wrapper
}

describe('PlanRulesView', () => {
  it('requests detailed rules and renders safe Markdown with tables, links and images', async () => {
    const wrapper = await mountRules(false, [
      '## 开通流程',
      '- **步骤一**',
      '',
      '| 车型 | 额度 |',
      '| --- | --- |',
      '| pro | 500 |',
      '',
      '![图解](https://example.org/a.png)',
      '[说明](https://example.org/rules)',
      '[危险](javascript:alert(1))',
      '![危险](data:text/html,evil)',
      '',
      '<img onerror="bad()" src="/evil"><script>bad()</script>'
    ].join('\n'))
    expect(getHomeProducts).toHaveBeenLastCalledWith({ includeRules: true })
    expect(wrapper.find('[data-testid="plan-rules-pending"]').exists()).toBe(false)
    const doc = wrapper.get('article')
    expect(doc.get('h2').text()).toBe('开通流程')
    expect(doc.get('li strong').text()).toBe('步骤一')
    expect(doc.get('table td').text()).toBe('pro')
    expect(doc.findAll('img').map(img => img.attributes('src'))).toEqual(['https://example.org/a.png'])
    expect(doc.findAll('a[href]').map(a => a.attributes('href'))).toEqual(['https://example.org/rules'])
    expect(doc.find('script,[onerror]').exists()).toBe(false)
  })

  it('renders the card copy and resolves rule variables from the linked plan', async () => {
    vi.mocked(getPublicPages).mockResolvedValueOnce(pages)
    const wrapper = await mountRules()
    expect(wrapper.get('h1').text()).toBe('体验周卡')
    expect(wrapper.text()).toContain('限时开放')
    expect(wrapper.text()).toContain('¥99')
    expect(wrapper.text()).toContain('7 天')
    const links = wrapper.findAllComponents(RouterLinkStub).map(link => link.props('to'))
    expect(links).toEqual(expect.arrayContaining(['/', '/pricing', '/guides/claude-weekly-billing']))
    expect(wrapper.findAll('li').map((item) => item.text())).toEqual(['每周 $120 额度', '0.2 倍率'])
  })

  it('keeps product rules visible without suggesting unpublished guides', async () => {
    const wrapper = await mountRules()
    expect(wrapper.get('h1').text()).toBe('体验周卡')
    expect(wrapper.find('aside').exists()).toBe(false)
    expect(wrapper.findAllComponents(RouterLinkStub).map(link => link.props('to'))).toEqual(['/'])
  })

  it('hides explicitly cleared content without falling back to the default copy', async () => {
    const wrapper = await mountRules(true)
    expect(wrapper.find('h1, section').exists()).toBe(false)
    expect(wrapper.text()).not.toContain(zh.home.products.claudeWeekly.tagline)
    expect(wrapper.get('[data-testid="plan-rules-pending"]').text()).toBe(zh.home.products.docPending)
  })
})
