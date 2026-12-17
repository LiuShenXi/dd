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
  it('renders dual-carpool tiers with × 2 per-side weekly quota format and single-side GPT tiers without × 2', () => {
    const products = buildCarpoolProducts(sampleData)
    const gpt = products.find((p) => p.id === 'gpt-carpool')!
    const dual = products.find((p) => p.id === 'dual-carpool')!

    const dualWrapper = mount(CarpoolProductCard, {
      props: { product: dual },
      global: { stubs: { RouterLink: RouterLinkStub, Icon: true } }
    })
    const dualText = dualWrapper.text()
    expect(dualText).toContain('$350 × 2')
    expect(dualText).toContain('$455 × 2')
    expect(dualText).toContain('$700 × 2')
    expect(dualText).toContain('home.products.dual.highlight:{"quota":700}')
    expect(dualText).toContain('home.products.dual.rules.agyOnly')
    dualWrapper.unmount()

    const gptWrapper = mount(CarpoolProductCard, {
      props: { product: gpt },
      global: { stubs: { RouterLink: RouterLinkStub, Icon: true } }
    })
    expect(gptWrapper.text()).toContain('$500')
    expect(gptWrapper.text()).not.toContain('× 2')
    gptWrapper.unmount()
  })
})
