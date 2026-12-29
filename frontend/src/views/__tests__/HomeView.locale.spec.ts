import { enableAutoUnmount, flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { getHomeModelEstimates, getHomeProducts, type HomeProducts } from '@/api/homeProducts'
import { i18n, loadLocaleMessages } from '@/i18n'
import HomeView from '../HomeView.vue'

vi.mock('@/api/homeProducts', () => ({ getHomeProducts: vi.fn(), getHomeModelEstimates: vi.fn() }))
const app = vi.hoisted(() => ({ cachedPublicSettings: {}, publicSettingsLoaded: true }))
vi.mock('@/stores/app', () => ({ useAppStore: () => app }))
vi.mock('@/stores', () => ({
  useAppStore: () => app,
  useAuthStore: () => ({ isAuthenticated: false, checkAuth: vi.fn() })
}))

const copy = {
  hero_subtitle: '大模型 200 美元档位订阅拼车平台',
  title: '开始您的旅途',
  subtitle: '🎄🎄圣诞促销，所有套餐 9.5 折🎄🎄'
}
const products: HomeProducts = {
  copy,
  contact: '',
  gpt_carpool: {
    enabled: true, status: 'available', rules: [],
    tiers: [{
      code: 'four_seat', name: 'pro（4人车，约 5x）', seats: 4,
      price_cny: '350', weekly_quota_usd: '500', duration_days: 28,
      cycle_days: 7, boost_ratio: '0.1', boost_count: 2
    }]
  },
  claude_weekly: {
    enabled: false, status: 'pilot', rules: [], plan_id: 0, plan_name: '',
    price_cny: null, original_price: null, quota_usd: null, rate_multiplier: null, duration_days: 7
  }
}

async function mountHome(settings: HomeProducts) {
  app.cachedPublicSettings = { invite_boost_enabled: true }
  i18n.global.locale.value = 'en'
  vi.mocked(getHomeProducts).mockResolvedValueOnce(settings)
  vi.mocked(getHomeModelEstimates).mockResolvedValueOnce({
    budget_usd: 500, models: [{ model: 'gpt-6.2-sol', estimated_tokens: 1_200_000_000 }]
  })
  const wrapper = mount(HomeView, {
    global: {
      plugins: [createPinia(), i18n],
      stubs: { RouterLink: RouterLinkStub, LocaleSwitcher: true, Icon: true }
    }
  })
  await flushPromises()
  return wrapper
}

enableAutoUnmount(afterEach)

describe('HomeView locale', () => {
  beforeAll(async () => {
    await Promise.all([loadLocaleMessages('en'), loadLocaleMessages('zh')])
  })

  it('shows two monthly ChatGPT reset counts, including zero, in the active locale', async () => {
    const home = await mountHome({
      ...products, gpt_reset_counts: { previous_month: 8, current_month: 0 }
    })
    const note = home.get('[data-testid="home-gpt-resets"]')
    expect(note.get('h2').text()).toBe('ChatGPT')
    expect(note.findAll('dt').map(row => row.text())).toEqual(['Resets last month', 'Resets this month'])
    expect(note.findAll('dd').map(row => row.text())).toEqual(['8', '0'])

    i18n.global.locale.value = 'zh'
    await flushPromises()
    expect(note.findAll('dt').map(row => row.text())).toEqual(['上月重置次数：', '本月已重置：'])
    expect(note.findAll('dd').map(row => row.text())).toEqual(['8 次', '0 次'])
  })

  it('explains the full-use rate for the two-seat offer independently of observed resets', async () => {
    const home = await mountHome({
      ...products, gpt_reset_counts: { previous_month: 0, current_month: 9 },
      gpt_carpool: {
        ...products.gpt_carpool,
        tiers: [...products.gpt_carpool.tiers, {
          code: 'two_seat', name: 'Ultra', seats: 2, price_cny: '690.00',
          weekly_quota_usd: '1000', duration_days: 28, cycle_days: 7, boost_ratio: '0.10', boost_count: 2
        }]
      }
    })
    const details = home.get('[data-testid="home-gpt-resets"] details')
    expect(details.get('summary').text()).toContain('Full-use rate as low as')
    expect(details.get('strong').text()).toBe('0.075')
    expect(details.text()).toContain('¥690 ÷ $9,200 = 0.075')
    i18n.global.locale.value = 'zh'
    await flushPromises()
    expect(details.get('summary').text()).toContain('满额使用折算倍率低至')
    expect(details.text()).toContain('5 次额外重置 + 3 次自然补额')
    expect(details.text()).toContain('额外重置次数不固定')
  })

  it('points new visitors to self-service activation and explains when to redeem', async () => {
    const home = await mountHome(products)
    const entry = home.findAllComponents(RouterLinkStub).find(link => link.props('to') === '/redeem')
    expect(entry?.text()).toBe('Get a pass')

    i18n.global.locale.value = 'zh'
    await flushPromises()
    expect(entry?.text()).toBe('自助开通')
    expect(home.get('#pass-activation-hint').text()).toContain('选购拼车月卡，付款后回站兑码开通')
  })

  it('retires the expired Christmas sale in both languages and preserves tier details and estimates', async () => {
    const home = await mountHome(products)
    const estimates = home.get('[aria-labelledby="model-estimates-title"]')
    const plans = home.get('#plans')
    expect(estimates.text()).toContain('past 7 days')
    expect(home.get('h1 + p').text()).toContain('$200')
    expect(plans.get('h2').text()).toMatch(/journey|trip|voyage/i)
    expect(plans.find('h2 + p').exists()).toBe(false)
    expect(plans.text()).not.toMatch(/Christmas|圣诞/)
    expect(plans.get('tbody td').text()).toContain('Pro (4 seats, ~5×)')

    i18n.global.locale.value = 'zh'
    await flushPromises()
    expect(estimates.text()).toContain('基于过去 7 天数据估算')
    expect(home.get('h1 + p').text()).toBe(copy.hero_subtitle)
    expect(plans.get('h2').text()).toBe(copy.title)
    expect(plans.find('h2 + p').exists()).toBe(false)
    expect(plans.text()).not.toContain('圣诞')
    expect(plans.get('tbody td').text()).toBe(products.gpt_carpool.tiers[0].name)
  })

  it('renders invitation totals and current terms in both languages without hiding a new promo', async () => {
    const home = await mountHome({
      ...products,
      copy: { ...copy, subtitle: '新年优惠' },
      invite_boost: {
        free_trial_quota_usd: '5', card_count: 2, trial_total_usd: '60', monthly_min_usd: '100', monthly_max_usd: '200'
      }
    })
    const banner = home.get('[aria-labelledby="home-boost-title"]')
    expect(home.get('#plans-title + p').text()).toBe('新年优惠')
    expect(banner.text()).toContain('New user offer')
    expect(banner.text()).toContain('$5 free credit')
    expect(banner.text()).toContain('first monthly pass takes effect')
    expect(banner.text()).not.toMatch(/paid monthly pass/i)
    expect(banner.text()).toContain('2 boost cards')
    expect(banner.get('a').text()).toBe('Invite now')
    i18n.global.locale.value = 'zh'
    await flushPromises()
    expect(banner.text()).toContain('新用户可领')
    expect(banner.text()).toContain('$5 免费额度')
    expect(banner.get('dl').text()).not.toContain('$5')
    expect(banner.text()).toContain('首张正式月卡生效')
    expect(banner.text()).not.toContain('付费月卡')
    expect(banner.text()).toContain('2 张加油卡')
    expect(banner.get('a').text()).toBe('立即邀请')
    const [trial, monthly] = banner.findAll('dd')
    expect(trial.text()).toBe('$60')
    expect(monthly.findAll('strong').map(amount => amount.text())).toEqual(['$100', '$200'])
    expect(monthly.text()).toContain('至少')
    expect(monthly.text()).toContain('最高')
    expect(home.get('#plans-title + p').text()).toBe('新年优惠')
  })

  it('respects intentionally hidden page and product fields in English', async () => {
    const home = await mountHome({
      ...products,
      copy: { hero_subtitle: '', title: '', subtitle: '' },
      gpt_carpool: { ...products.gpt_carpool, copy: { view_rules: '' } }
    })
    expect(home.find('h1 + p').exists()).toBe(false)
    const plans = home.get('#plans')
    expect(plans.find('h2').exists()).toBe(false)
    expect(plans.text()).not.toContain(i18n.global.t('home.products.subtitle'))
    expect(plans.get('article').find('a').exists()).toBe(false)
  })

  it('preserves custom contact details and interpolates custom rules in English', async () => {
    const home = await mountHome({
      ...products,
      contact: 'support@example.com',
      gpt_carpool: { ...products.gpt_carpool, rules: ['Seats expire after {days} days'] }
    })
    const plans = home.get('#plans')
    expect(plans.text()).toContain('support@example.com')
    expect(plans.findAllComponents(RouterLinkStub).map(link => link.props('to'))).toEqual([
      '/plans/gpt-carpool', '/redeem?scope_id=1'
    ])
    expect(plans.get('article ul').text()).toContain('Seats expire after 28 days')
  })
})
