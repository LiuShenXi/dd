import { describe, expect, it } from 'vitest'
import type { HomeProducts } from '@/api/homeProducts'
import { buildCarpoolProducts, carpoolProductRules } from '../carpoolProducts'
import zhLanding from '@/i18n/locales/zh/landing'
import enLanding from '@/i18n/locales/en/landing'

const t = (key: string, params?: Record<string, string | number>) =>
  params && Object.keys(params).length ? `${key}:${JSON.stringify(params)}` : key

function payload(overrides: Partial<HomeProducts> = {}): HomeProducts {
  return {
    gpt_carpool: {
      enabled: true,
      status: 'available',
      rules: [],
      tiers: [
        { code: 'two_seat', name: 'Two-seat', seats: 2, price_cny: '655.00', weekly_quota_usd: '1000.00000000', duration_days: 28, cycle_days: 7, boost_ratio: '0.10000000', boost_count: 2, default_concurrency: 3 },
        { code: 'four_seat', name: 'Four-seat', seats: 4, price_cny: '330.00', weekly_quota_usd: '500.00000000', duration_days: 28, cycle_days: 7, boost_ratio: '0.10000000', boost_count: 2, default_concurrency: 2 }
      ]
    },
    claude_weekly: {
      enabled: true,
      status: 'pilot',
      rules: [],
      plan_id: 3,
      plan_name: '周卡',
      price_cny: 100,
      original_price: null,
      quota_usd: '150.00000000',
      rate_multiplier: 0.2,
      duration_days: 7
    },
    contact: '',
    ...overrides
  }
}

describe('buildCarpoolProducts', () => {
  it('uses real plan prices and quotas', () => {
    const products = buildCarpoolProducts(payload())
    const [gpt, weekly] = products
    expect(gpt.priceCny).toBe(330)
    expect(gpt.tiers?.map((tier) => [tier.name, tier.priceCny, tier.weeklyQuotaUsd])).toEqual([
      ['Four-seat', 330, 500],
      ['Two-seat', 655, 1000]
    ])
    expect(gpt.highlight).toEqual({ quota: 1000 })
    expect(gpt.ruleParams).toEqual({ days: 28, cycle: 7, boosts: 2, percent: 10 })
    expect(weekly.priceCny).toBe(100)
    expect(weekly.highlight).toEqual({ quota: 150, rate: 0.2 })
    expect(products.map((p) => p.id)).toEqual(['gpt-carpool', 'claude-weekly'])
  })

  it('shows TBD when the weekly card has no linked plan and omits the removed Kiro tokens rule', () => {
    const weekly = buildCarpoolProducts(
      payload({ claude_weekly: { ...payload().claude_weekly, price_cny: null, quota_usd: null, rate_multiplier: null } })
    )[1]
    expect(weekly.priceCny).toBeNull()
    expect(weekly.highlight).toBeUndefined()
    expect(carpoolProductRules(weekly, t)).toEqual([
      'home.products.claudeWeekly.rules.term',
      'home.products.claudeWeekly.rules.models'
    ])
    expect(weekly.ruleKeys).toEqual(['quota', 'term', 'models', 'rate'])
    expect('tokens' in zhLanding.home.products.claudeWeekly.rules).toBe(false)
    expect('tokens' in enLanding.home.products.claudeWeekly.rules).toBe(false)
  })

  it('hides disabled products and falls back to TBD cards in exact order without data', () => {
    const ids = buildCarpoolProducts(payload({ gpt_carpool: { ...payload().gpt_carpool, enabled: false } })).map((p) => p.id)
    expect(ids).toEqual(['claude-weekly'])

    const fallback = buildCarpoolProducts(null)
    expect(fallback.map((p) => p.id)).toEqual([
      'gpt-carpool',
      'gemini-carpool',
      'dual-carpool',
      'claude-weekly'
    ])
    expect(fallback.every((p) => p.priceCny === null)).toBe(true)
  })

  it('orders GPT, Gemini, Dual and Claude Weekly, hides Claude Monthly, and parses dual tiers', () => {
    const data = payload()
    const gemini = {
      ...data.gpt_carpool,
      status: 'pilot' as const,
      tiers: [{ ...data.gpt_carpool.tiers[1], price_cny: '355.00', default_concurrency: 2 }]
    }
    const dual = {
      enabled: true,
      status: 'pilot' as const,
      rules: [],
      tiers: [
        { code: 'tier_custom', name: 'ultra', seats: 0, price_cny: '1320.50', weekly_quota_usd: '1000.00000000', duration_days: 28, cycle_days: 7, boost_ratio: '0.10000000', boost_count: 2, default_concurrency: 3 },
        { code: 'two_seat', name: 'max', seats: 2, price_cny: '864.50', weekly_quota_usd: '650.00000000', duration_days: 28, cycle_days: 7, boost_ratio: '0.10000000', boost_count: 2, default_concurrency: 3 },
        { code: 'three_seat', name: 'pro', seats: 3, price_cny: '665.00', weekly_quota_usd: '500.00000000', duration_days: 28, cycle_days: 7, boost_ratio: '0.10000000', boost_count: 2, default_concurrency: 2 },
        { code: 'four_seat', name: 'lite', seats: 4, price_cny: '490.00', weekly_quota_usd: '350.00000000', duration_days: 28, cycle_days: 7, boost_ratio: '0.10000000', boost_count: 2, default_concurrency: 2 }
      ]
    }
    const products = buildCarpoolProducts({ ...data, gemini_carpool: gemini, dual_carpool: dual })
    expect(products.map((p) => p.id)).toEqual([
      'gpt-carpool',
      'gemini-carpool',
      'dual-carpool',
      'claude-weekly'
    ])
    expect(products[0].priceCny).toBe(330)
    expect(products[1]).toMatchObject({ priceCny: 355, status: 'pilot', accent: 'gemini' })
    expect(products[1].ruleKeys).toEqual(['term', 'refill', 'boost', 'agyOnly', 'noCarry'])
    expect('independent' in zhLanding.home.products.gemini.rules).toBe(false)
    expect(zhLanding.home.products.gemini.rules.agyOnly).toBe('只能在 AGY CLI 中使用')
    expect(enLanding.home.products.gemini.rules.agyOnly).toBe('Available only in AGY CLI')
    expect(zhLanding.home.products.subtitle).toBe('同时开通任意两订阅享 95 折优惠')
    expect(enLanding.home.products.subtitle).toBe('5% off when subscribing to any two plans together')

    expect(products[2]).toMatchObject({
      id: 'dual-carpool',
      i18nKey: 'dual',
      priceCny: 490,
      status: 'pilot',
      accent: 'dual',
      quotaFormat: 'dual',
      highlight: { quota: 1000 }
    })
    expect(products[2].tiers?.map((tier) => [tier.name, tier.priceCny, tier.weeklyQuotaUsd])).toEqual([
      ['lite', 490, 350],
      ['pro', 665, 500],
      ['max', 864.5, 650],
      ['ultra', 1320.5, 1000]
    ])
    expect(carpoolProductRules(products[2], t)).toEqual([
      'home.products.dual.rules.term:{"days":28,"cycle":7,"boosts":2,"percent":10}',
      'home.products.dual.rules.refill:{"days":28,"cycle":7,"boosts":2,"percent":10}',
      'home.products.dual.rules.boost:{"days":28,"cycle":7,"boosts":2,"percent":10}',
      'home.products.dual.rules.agyOnly:{"days":28,"cycle":7,"boosts":2,"percent":10}',
      'home.products.dual.rules.noCarry:{"days":28,"cycle":7,"boosts":2,"percent":10}'
    ])
    expect(
      buildCarpoolProducts({ ...data, gemini_carpool: { ...gemini, enabled: false }, dual_carpool: { ...dual, enabled: false } })
    ).toHaveLength(2)
  })

  it('keeps edited rule templates dynamic and skips only lines with unavailable plan data', () => {
    const data = payload()
    data.gpt_carpool.rules = [
      '{days} 天内每 {cycle} 天补满',
      '{boosts} 次加油，每次 {percent}%',
      '每周最高 ${quota}，补满后仍为 ${quota}',
      '不结转'
    ]
    expect(carpoolProductRules(buildCarpoolProducts(data)[0], t)).toEqual([
      '28 天内每 7 天补满', '2 次加油，每次 10%', '每周最高 $1000，补满后仍为 $1000', '不结转'
    ])
    data.gpt_carpool.tiers = []
    expect(carpoolProductRules(buildCarpoolProducts(data)[0], t)).toEqual(['不结转'])
    data.gpt_carpool.hide_rules = true
    expect(carpoolProductRules(buildCarpoolProducts(data)[0], t)).toEqual([])
  })

  it('prefers admin-configured rules over defaults', () => {
    const gpt = buildCarpoolProducts(payload({ gpt_carpool: { ...payload().gpt_carpool, rules: ['自定义规则'] } }))[0]
    expect(carpoolProductRules(gpt, t)).toEqual(['自定义规则'])
  })
})
