import { describe, expect, it, vi } from 'vitest'
import { mount, RouterLinkStub } from '@vue/test-utils'
import CarpoolProductCard from '../CarpoolProductCard.vue'
import { buildCarpoolProducts } from '@/constants/carpoolProducts'
import type { HomeProducts } from '@/api/homeProducts'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    locale: { value: 'zh' },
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
        name: 'pro（4人车，约 5x）',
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
        name: 'lite',
        seats: 4,
        price_cny: '490.00',
        weekly_quota_usd: '350.00000000',
        duration_days: 28,
        cycle_days: 7,
        boost_ratio: '0.10000000',
        boost_count: 2,
        default_concurrency: 2
      },
      {
        code: 'three_seat',
        name: 'pro',
        seats: 3,
        price_cny: '665.00',
        weekly_quota_usd: '500.00000000',
        duration_days: 28,
        cycle_days: 7,
        boost_ratio: '0.10000000',
        boost_count: 2,
        default_concurrency: 2
      },
      {
        code: 'two_seat',
        name: 'max',
        seats: 2,
        price_cny: '864.50',
        weekly_quota_usd: '650.00000000',
        duration_days: 28,
        cycle_days: 7,
        boost_ratio: '0.10000000',
        boost_count: 2,
        default_concurrency: 3
      },
      {
        code: 'tier_custom',
        name: 'ultra',
        seats: 0,
        price_cny: '1320.50',
        weekly_quota_usd: '1000.00000000',
        duration_days: 28,
        cycle_days: 7,
        boost_ratio: '0.10000000',
        boost_count: 2,
        default_concurrency: 3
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
    expect(wrapper.text()).toContain('单边最高 $1000，每 7 天重置')
    expect(wrapper.findAll('th').map((cell) => cell.text())).toEqual(['座位', '总价', '周额度'])
    expect(wrapper.findAll('tbody tr:first-child td').map((cell) => cell.text())).toEqual(['lite', '¥490', '$350 × 2'])
    expect(wrapper.get('li').text()).toBe('每期加油 2 次')
    expect(wrapper.getComponent(RouterLinkStub).props('to')).toBe('/plans/dual-carpool')
    expect(wrapper.getComponent(RouterLinkStub).text()).toBe('了解套餐')
  })

  it('keeps the name, price and quota when all column headings are hidden', () => {
    const product = buildCarpoolProducts({
      ...sampleData,
      copy: { seats: '', tier_seats: '', tier_price: '', tier_quota: '', tier_concurrency: '' },
      gpt_carpool: {
        ...sampleData.gpt_carpool,
        copy: { mark: '', name: '', tagline: '', status_label: '', price_unit: '', highlight: '', view_rules: '' },
        hide_rules: true
      }
    })[0]
    const wrapper = mount(CarpoolProductCard, { props: { product }, global })
    expect(wrapper.find('h3, p, ul, thead, a').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('home.products.')
    expect(wrapper.findAll('td').map((cell) => cell.text())).toEqual(['pro（4人车，约 5x）', '¥350', '$500'])
  })

  it('renders arbitrary tier names literally in price order and ignores legacy seat and concurrency options', () => {
    const base = sampleData.gpt_carpool
    const product = buildCarpoolProducts({
      ...sampleData,
      copy: { seats: '{n}人', tier_concurrency: '并发数' },
      gpt_carpool: { ...base, tiers: [
        ...base.tiers,
        ...Array.from({ length: 4 }, (_, n) => ({
          ...base.tiers[0], code: `custom_${n}`, name: `<em>档位${n}</em>`, seats: 0, price_cny: String(310 - n)
        }))
      ] }
    })[0]
    const wrapper = mount(CarpoolProductCard, { props: { product }, global })
    expect(wrapper.findAll('th')).toHaveLength(3)
    expect(wrapper.find('em').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('并发数')
    expect(wrapper.findAll('tbody tr td:first-child').map(cell => cell.text())).toEqual([
      '<em>档位3</em>', '<em>档位2</em>', '<em>档位1</em>', '<em>档位0</em>', 'pro（4人车，约 5x）'
    ])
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
    expect(dualWrapper.findAll('tbody tr').map(row => row.findAll('td').map(cell => cell.text()))).toEqual([
      ['lite', '¥490', '$350 × 2'],
      ['pro', '¥665', '$500 × 2'],
      ['max', '¥864.5', '$650 × 2'],
      ['ultra', '¥1320.5', '$1000 × 2']
    ])
    expect(dualText).toContain('home.products.dual.highlight:{"quota":1000}')
    expect(dualText).toContain('home.products.dual.rules.agyOnly')
    expect(dualWrapper.get('th:last-child').text()).toBe('home.products.tierQuota')
    expect(dualWrapper.findAll('th')).toHaveLength(3)
    dualWrapper.unmount()

    const gptWrapper = mount(CarpoolProductCard, {
      props: { product: gpt },
      global
    })
    expect(gptWrapper.text()).toContain('$500')
    expect(gptWrapper.text()).not.toContain('× 2')
    expect(gptWrapper.get('tbody td:last-child').text()).toBe('$500')
    gptWrapper.unmount()
  })
})
