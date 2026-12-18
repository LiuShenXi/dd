import { describe, expect, it, vi } from 'vitest'
import { mount, RouterLinkStub } from '@vue/test-utils'
import CarpoolProductCard from '../CarpoolProductCard.vue'
import { buildCarpoolProducts } from '@/constants/carpoolProducts'
import type { HomeProducts } from '@/api/homeProducts'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string, params?: Record<string, string | number>) =>
      params && Object.keys(params).length ? `${key}:${JSON.stringify(params)}` : key
  })
}))

const sampleData: HomeProducts = {
  gpt_carpool: {
    enabled: true,
    status: 'available',
    rules: [],
    tiers: [
      {
        code: 'four_seat',
        name: 'Four-seat',
        seats: 4,
        price_cny: '350.00',
        weekly_quota_usd: '500.00000000',
        duration_days: 28,
        cycle_days: 7,
        boost_ratio: '0.10000000',
        boost_count: 2,
        default_concurrency: 2
      }
    ]
  },
  dual_carpool: {
    enabled: true,
    status: 'pilot',
    rules: [],
    tiers: [
      {
        code: 'four_seat',
        name: 'Four-seat',
        seats: 4,
        price_cny: '490.00',
        weekly_quota_usd: '350.00000000',
        duration_days: 28,
        cycle_days: 7,
        boost_ratio: '0.10000000',
        boost_count: 2,
        default_concurrency: 3
      },
      {
        code: 'three_seat',
        name: 'Three-seat',
        seats: 3,
        price_cny: '637.00',
        weekly_quota_usd: '455.00000000',
        duration_days: 28,
        cycle_days: 7,
        boost_ratio: '0.10000000',
        boost_count: 2,
        default_concurrency: 4
      },
      {
        code: 'two_seat',
        name: 'Two-seat',
        seats: 2,
        price_cny: '973.00',
        weekly_quota_usd: '700.00000000',
        duration_days: 28,
        cycle_days: 7,
        boost_ratio: '0.10000000',
        boost_count: 2,
        default_concurrency: 4
      }
    ]
  },
  claude_weekly: {
    enabled: false,
    status: 'pilot',
    rules: [],
    plan_id: 0,
    plan_name: '',
    price_cny: null,
    original_price: null,
    quota_usd: null,
    rate_multiplier: null,
    duration_days: 7
  },
  contact: ''
}

describe('CarpoolProductCard', () => {
  const global = { stubs: { RouterLink: RouterLinkStub, Icon: true } }

  it('renders card and table overrides as text with real tier data and a stable rules link', () => {
    const product = buildCarpoolProducts({
      ...sampleData,
      copy: { tier_seats: '座位', tier_price: '总价', tier_quota: '周额度', tier_concurrency: '任务数', seats: '{n} 人组' },
      dual_carpool: {
        ...sampleData.dual_carpool!,
        copy: {
          mark: 'AB',
          name: '<b>双拼</b>',
          tagline: '两个号池',
          status_label: '开放中',
          price_unit: '起 / {days} 天',
          highlight: '单边最高 ${quota}，每 {cycle} 天重置',
          view_rules: '了解套餐'
        },
        rules: ['每期加油 {boosts} 次']
      }
    })[1]
    const wrapper = mount(CarpoolProductCard, { props: { product }, global })
    expect(wrapper.text()).toContain('AB')
    expect(wrapper.find('svg').exists()).toBe(false)
    expect(wrapper.get('h3').text()).toBe('<b>双拼</b>')
    expect(wrapper.find('b').exists()).toBe(false)
    expect(wrapper.text()).toContain('两个号池')
    expect(wrapper.text()).toContain('开放中')
    expect(wrapper.text()).toContain('起 / 28 天')
    expect(wrapper.text()).toContain('单边最高 $700，每 7 天重置')
    expect(wrapper.findAll('th').map((cell) => cell.text())).toEqual(['座位', '总价', '周额度', '任务数'])
    expect(wrapper.findAll('tbody tr:first-child td').map((cell) => cell.text())).toEqual(['4 人组', '¥490', '$350 × 2', '3'])
    expect(wrapper.get('li').text()).toBe('每期加油 2 次')
    expect(wrapper.getComponent(RouterLinkStub).props('to')).toBe('/plans/dual-carpool')
    expect(wrapper.getComponent(RouterLinkStub).text()).toBe('了解套餐')
  })

  it('removes empty elements, the seat column and all headers while keeping prices and quotas', () => {
    const product = buildCarpoolProducts({
      ...sampleData,
      copy: { seats: '', tier_price: '', tier_quota: '', tier_concurrency: '' },
      gpt_carpool: {
        ...sampleData.gpt_carpool,
        copy: { mark: '', name: '', tagline: '', status_label: '', price_unit: '', highlight: '', view_rules: '' },
        hide_rules: true
      }
    })[0]
    const wrapper = mount(CarpoolProductCard, { props: { product }, global })
    expect(wrapper.find('h3, p, ul, thead, a').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('home.products.')
    expect(wrapper.findAll('td').map((cell) => cell.text())).toEqual(['¥350', '$500'])
  })

  it('uses configured values without doubling shared slots or guessing missing limits', async () => {
    const dual = buildCarpoolProducts(sampleData).find(p => p.id === 'dual-carpool')!
    const tiers = dual.tiers!.map(tier => ({ ...tier, defaultConcurrency: undefined }))
    const wrapper = mount(CarpoolProductCard, { props: { product: { ...dual, tiers } }, global })
    expect(wrapper.findAll('th')).toHaveLength(3)
    await wrapper.setProps({ product: { ...dual, tiers: [tiers[0], { ...tiers[1], defaultConcurrency: 7 }] } })
    expect(wrapper.findAll('tbody tr td:last-child').map(cell => cell.text())).toEqual(['—', '7'])
  })

  it('uses the configured pending copy until the weekly plan is linked', () => {
    const weekly = { ...sampleData.claude_weekly, enabled: true, copy: { highlight_pending: '即将上线' } }
    const product = buildCarpoolProducts({ ...sampleData, copy: { price_tbd: '待公布' }, claude_weekly: weekly })[2]
    const wrapper = mount(CarpoolProductCard, { props: { product }, global })
    expect(wrapper.text()).toContain('待公布')
    expect(wrapper.text()).toContain('即将上线')
    expect(wrapper.text()).toContain('home.products.claudeWeekly.name')
  })

  it('renders dual-carpool tiers with × 2 per-side weekly quota format and single-side GPT tiers without × 2', () => {
    const products = buildCarpoolProducts(sampleData)
    const gpt = products.find((p) => p.id === 'gpt-carpool')!
    const dual = products.find((p) => p.id === 'dual-carpool')!

    const dualWrapper = mount(CarpoolProductCard, {
      props: { product: dual },
      global
    })
    const dualText = dualWrapper.text()
    expect(dualText).toContain('$350 × 2')
    expect(dualText).toContain('$455 × 2')
    expect(dualText).toContain('$700 × 2')
    expect(dualText).toContain('home.products.dual.highlight:{"quota":700}')
    expect(dualText).toContain('home.products.dual.rules.agyOnly')
    expect(dualWrapper.get('th:last-child').text()).toBe('home.products.tierConcurrency')
    expect(dualWrapper.findAll('tbody tr td:last-child').map(cell => cell.text())).toEqual(['3', '4', '4'])
    dualWrapper.unmount()

    const gptWrapper = mount(CarpoolProductCard, {
      props: { product: gpt },
      global
    })
    expect(gptWrapper.text()).toContain('$500')
    expect(gptWrapper.text()).not.toContain('× 2')
    expect(gptWrapper.get('tbody td:last-child').text()).toBe('2')
    gptWrapper.unmount()
  })
})
