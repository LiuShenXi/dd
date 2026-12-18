import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import ProductConfigView from '@/views/admin/ProductConfigView.vue'
import type { CarpoolPlan } from '@/types/carpool'

enableAutoUnmount(afterEach)

const carpool = vi.hoisted(() => ({ listPlans: vi.fn(), createPlanVersion: vi.fn() }))
const geminiCarpool = vi.hoisted(() => ({ listPlans: vi.fn(), createPlanVersion: vi.fn() }))
const dualCarpool = vi.hoisted(() => ({ listPlans: vi.fn(), createPlanVersion: vi.fn() }))
const groups = vi.hoisted(() => ({ getAll: vi.fn(), update: vi.fn() }))
const payment = vi.hoisted(() => ({ getPlans: vi.fn(), updatePlan: vi.fn(), createPlan: vi.fn() }))
const homeProducts = vi.hoisted(() => ({ getHomeProductsSettings: vi.fn(), updateHomeProductsSettings: vi.fn() }))
const toast = vi.hoisted(() => ({ showSuccess: vi.fn(), showError: vi.fn() }))

vi.mock('@/api/admin', () => ({ default: { carpool, geminiCarpool, dualCarpool, groups } }))
vi.mock('@/api/admin/payment', () => ({ adminPaymentAPI: payment }))
vi.mock('@/api/homeProducts', () => homeProducts)
vi.mock('@/stores/app', () => ({ useAppStore: () => toast }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ t: (key: string, values: Record<string, unknown> = {}) => `${key}${Object.keys(values).length ? JSON.stringify(values) : ''}` })
}))

const stubs = {
  AppLayout: { template: '<main><slot /></main>' },
  Icon: true,
  RouterLink: { template: '<a><slot /></a>' },
  ConfirmDialog: {
    props: ['show', 'message'],
    emits: ['confirm', 'cancel'],
    template: '<div v-if="show" class="confirm">{{ message }}<button class="do-confirm" @click="$emit(\'confirm\')">ok</button></div>'
  }
}

const fourSeat: CarpoolPlan = {
  plan_id: 16, code: 'four_seat', name: 'Four-seat', version: 5, list_price_cny: '330.00', weekly_quota_usd: '500.00000000',
  duration_days: 28, cycle_days: 7, boost_ratio: '0.10000000', boost_amount_usd: '50.00000000', boost_count: 2,
  default_concurrency: 2, rounding_mode: 'half_up', enabled: true, is_latest: true
}
const dualFourSeat: CarpoolPlan = {
  plan_id: 90, code: 'four_seat', name: 'Four-seat', version: 1, list_price_cny: '490.00', weekly_quota_usd: '350.00000000',
  duration_days: 28, cycle_days: 7, boost_ratio: '0.10000000', boost_amount_usd: '35.00000000', boost_count: 2,
  default_concurrency: 3, rounding_mode: 'half_up', enabled: true, is_latest: true
}
const dualThreeSeatNoConcurrency: CarpoolPlan = {
  plan_id: 91, code: 'three_seat', name: 'Three-seat', version: 1, list_price_cny: '637.00', weekly_quota_usd: '455.00000000',
  duration_days: 28, cycle_days: 7, boost_ratio: '0.10000000', boost_amount_usd: '45.50000000', boost_count: 2,
  rounding_mode: 'half_up', enabled: true, is_latest: true
}
const termGroup = { id: 7, name: 'Claude 周卡', platform: 'anthropic', subscription_quota_mode: 'term', rate_multiplier: 0.2 }
const termPlan = { id: 3, group_id: 7, name: '周卡', price: 100, default_quota_usd: '150.00000000', quota_mode: 'term', validity_days: 7, validity_unit: 'days', features: [], for_sale: false, sort_order: 0, description: '' }

function button(wrapper: VueWrapper, text: string) {
  const match = wrapper.findAll('button').find((b) => b.text().includes(text))
  if (!match) throw new Error(`button not found: ${text}`)
  return match
}

beforeEach(() => {
  vi.clearAllMocks()
  homeProducts.getHomeProductsSettings.mockResolvedValue({
    gpt_carpool: { enabled: true, status: 'available', rules: [] },
    gemini_carpool: { enabled: true, status: 'pilot', rules: [] },
    dual_carpool: { enabled: true, status: 'pilot', rules: [] },
    claude_weekly: { enabled: true, status: 'pilot', plan_id: 0, rules: [] },
    contact: ''
  })
  carpool.listPlans.mockResolvedValue([fourSeat])
  geminiCarpool.listPlans.mockResolvedValue([{ ...fourSeat, plan_id: 50 }])
  dualCarpool.listPlans.mockResolvedValue([dualFourSeat, dualThreeSeatNoConcurrency])
  groups.getAll.mockResolvedValue([termGroup])
  payment.getPlans.mockResolvedValue({ data: [termPlan] })
})

describe('ProductConfigView', () => {
  it('saves a GPT tier as a new real carpool plan version with default_concurrency after confirmation', async () => {
    carpool.createPlanVersion.mockResolvedValue({
      ...fourSeat,
      version: 6,
      list_price_cny: '350.00',
      weekly_quota_usd: '520.00000000',
      default_concurrency: 3,
      synced_user_count: 2
    })
    const wrapper = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()

    const row = wrapper.get('[data-testid="pc-tier-four_seat"]')
    const [price, quota] = row.findAll('input[inputmode="decimal"]')
    const concurrency = row.get('[data-testid="pc-concurrency-gpt-four_seat"]')
    expect((concurrency.element as HTMLInputElement).value).toBe('2')
    await price.setValue('350')
    await quota.setValue('520')
    await concurrency.setValue('3')
    await row.get('button').trigger('click')
    expect(wrapper.get('.confirm').text()).toContain('admin.productConfig.syncNotice')
    expect(carpool.createPlanVersion).not.toHaveBeenCalled()
    expect(wrapper.get('.confirm').text()).toContain('"concurrency":3')

    await wrapper.get('.do-confirm').trigger('click')
    await flushPromises()
    expect(carpool.createPlanVersion).toHaveBeenCalledWith(
      16,
      {
        name: 'Four-seat',
        list_price_cny: '350',
        weekly_quota_usd: '520',
        default_concurrency: 3,
        boost_ratio: '0.10000000',
        boost_count: 2,
        enabled: true
      },
      expect.any(String)
    )
    expect(toast.showSuccess).toHaveBeenCalledWith('admin.productConfig.synced{"count":2}')
    expect(row.text()).toContain('v6')
  })

  it('renders the Dual carpool section, initializes fallback default_concurrency, and saves dual plan versions', async () => {
    dualCarpool.createPlanVersion.mockResolvedValue({
      ...dualFourSeat,
      plan_id: 92,
      version: 2,
      list_price_cny: '510.00',
      weekly_quota_usd: '360.00000000',
      default_concurrency: 5
    })
    const wrapper = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()

    expect(wrapper.find('[data-testid="product-config-dual"]').exists()).toBe(true)
    expect((wrapper.get('[data-testid="pc-concurrency-dual-three_seat"]').element as HTMLInputElement).value).toBe('4')

    const row = wrapper.get('[data-testid="pc-tier-dual-four_seat"]')
    const [price, quota] = row.findAll('input[inputmode="decimal"]')
    const concurrency = row.get('[data-testid="pc-concurrency-dual-four_seat"]')
    expect((concurrency.element as HTMLInputElement).value).toBe('3')
    await price.setValue('510')
    await quota.setValue('360')
    await concurrency.setValue('5')
    await row.get('button').trigger('click')
    expect(wrapper.get('.confirm').text()).toContain('admin.productConfig.confirmCarpoolDual')
    expect(wrapper.get('.confirm').text()).toContain('"concurrency":5')

    await wrapper.get('.do-confirm').trigger('click')
    await flushPromises()
    expect(dualCarpool.createPlanVersion).toHaveBeenCalledWith(
      90,
      {
        name: 'Four-seat',
        list_price_cny: '510',
        weekly_quota_usd: '360',
        default_concurrency: 5,
        boost_ratio: '0.10000000',
        boost_count: 2,
        enabled: true
      },
      expect.any(String)
    )
    expect(carpool.createPlanVersion).not.toHaveBeenCalled()
    expect(geminiCarpool.createPlanVersion).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="pc-tier-dual-four_seat"]').text()).toContain('v2')
  })

  it('rejects non-positive or non-integer default_concurrency before opening confirmation', async () => {
    const wrapper = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()

    const row = wrapper.get('[data-testid="pc-tier-dual-four_seat"]')
    await row.get('[data-testid="pc-concurrency-dual-four_seat"]').setValue('0')
    await row.get('button').trigger('click')
    expect(toast.showError).toHaveBeenCalledWith('admin.productConfig.invalidCarpool')
    expect(wrapper.find('.confirm').exists()).toBe(false)
    expect(dualCarpool.createPlanVersion).not.toHaveBeenCalled()
  })

  it('updates the Gemini plan without touching the matching GPT tier', async () => {
    geminiCarpool.createPlanVersion.mockResolvedValue({ ...fourSeat, plan_id: 51, version: 6, list_price_cny: '355' })
    const wrapper = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()
    const row = wrapper.get('[data-testid="pc-tier-gemini-four_seat"]')
    await row.get('input').setValue('355')
    await row.get('button').trigger('click')
    expect(wrapper.get('.confirm').text()).not.toContain('admin.productConfig.syncNotice')
    await wrapper.get('.do-confirm').trigger('click')
    await flushPromises()
    expect(geminiCarpool.createPlanVersion).toHaveBeenCalledWith(50, expect.objectContaining({ list_price_cny: '355' }), expect.any(String))
    expect(carpool.createPlanVersion).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="pc-tier-gemini-four_seat"]').text()).toContain('v6')
    expect(wrapper.get('[data-testid="pc-tier-four_seat"]').text()).toContain('v5')
  })

  it('writes Claude price/quota to the subscription plan and rate to the group', async () => {
    payment.updatePlan.mockResolvedValue({ data: { ...termPlan, price: 120, default_quota_usd: '180.00000000' } })
    groups.update.mockResolvedValue({ ...termGroup, rate_multiplier: 0.25 })
    const wrapper = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()

    await wrapper.get('#pc-claude-price').setValue('120')
    await wrapper.get('#pc-claude-quota').setValue('180')
    await wrapper.get('#pc-claude-rate').setValue('0.25')
    await wrapper.get('[data-testid="pc-claude-save"]').trigger('click')
    await wrapper.get('.do-confirm').trigger('click')
    await flushPromises()

    expect(payment.updatePlan).toHaveBeenCalledWith(3, { price: 120, default_quota_usd: '180' })
    expect(groups.update).toHaveBeenCalledWith(7, { rate_multiplier: 0.25 })
  })

  it('only touches the group when just the rate changes', async () => {
    groups.update.mockResolvedValue({ ...termGroup, rate_multiplier: 0.3 })
    const wrapper = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()

    await wrapper.get('#pc-claude-rate').setValue('0.3')
    await wrapper.get('[data-testid="pc-claude-save"]').trigger('click')
    await wrapper.get('.do-confirm').trigger('click')
    await flushPromises()

    expect(payment.updatePlan).not.toHaveBeenCalled()
    expect(groups.update).toHaveBeenCalledWith(7, { rate_multiplier: 0.3 })
  })

  it('creates an unlisted 7-day term plan when none exists and links it', async () => {
    payment.getPlans.mockResolvedValueOnce({ data: [] }).mockResolvedValue({ data: [termPlan] })
    payment.createPlan.mockResolvedValue({ data: termPlan })
    homeProducts.updateHomeProductsSettings.mockImplementation(async (s) => s)
    const wrapper = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()

    await button(wrapper, 'admin.productConfig.createPlan').trigger('click')
    await flushPromises()

    expect(payment.createPlan).toHaveBeenCalledWith(
      expect.objectContaining({ group_id: 7, price: 100, default_quota_usd: '150', validity_days: 7, validity_unit: 'days', for_sale: false })
    )
    expect(homeProducts.updateHomeProductsSettings).toHaveBeenCalledWith(
      expect.objectContaining({ claude_weekly: expect.objectContaining({ plan_id: 3 }) })
    )
  })

  it('exposes editable defaults, saves only overrides and supports clearing and resetting fields', async () => {
    homeProducts.updateHomeProductsSettings.mockImplementation(async (s) => s)
    const wrapper = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()
    const value = (id: string) => wrapper.get<HTMLInputElement>(`#pc-${id}`).element.value
    const save = async () => {
      await wrapper.get('[data-testid="pc-display-save"]').trigger('click')
      await flushPromises()
      return homeProducts.updateHomeProductsSettings.mock.lastCall?.[0]
    }
    expect(value('subtitle')).toContain('home.products.subtitle')
    expect(value('gpt-rules')).toContain('home.products.gpt.rules.term')
    expect(value('claude-rules')).toContain('home.products.claudeWeekly.rules.models')
    expect(value('dual-name')).toContain('home.products.dual.name')
    expect(value('gemini-status_label')).toContain('home.products.status.pilot')
    await wrapper.get('#pc-gemini-status').setValue('sold_out')
    expect(value('gemini-status_label')).toContain('home.products.status.sold_out')

    await wrapper.get('#pc-tier_concurrency').setValue('并行数')
    await wrapper.get('#pc-subtitle').setValue('限时 95 折')
    await wrapper.get('#pc-gpt-name').setValue('周末专车')
    await wrapper.get('#pc-gemini-tagline').setValue('')
    await wrapper.get('#pc-dual-rules').setValue('每 {cycle} 天补满\n共 {boosts} 次')
    await wrapper.get('#pc-claude-rules').setValue('')
    await wrapper.get('#pc-contact').setValue('')
    const saved = await save()
    expect(saved.copy).toEqual({ subtitle: '限时 95 折', tier_concurrency: '并行数' })
    expect(saved.gpt_carpool.copy).toEqual({ name: '周末专车' })
    expect(saved.gemini_carpool.copy).toEqual({ tagline: '' })
    expect(saved.dual_carpool.rules).toEqual(['每 {cycle} 天补满', '共 {boosts} 次'])
    expect(saved.claude_weekly).toMatchObject({ hide_rules: true, rules: [] })
    expect(saved.hide_contact).toBe(true)
    expect(value('claude-rules')).toBe('')
    expect(value('contact')).toBe('')

    for (const id of ['subtitle', 'tier_concurrency', 'gpt-name', 'claude-rules', 'contact']) {
      await wrapper.get(`[data-testid="pc-${id}-reset"]`).trigger('click')
    }
    const reset = await save()
    expect(reset.copy).toEqual({})
    expect(reset.gpt_carpool.copy).toEqual({})
    expect(reset.gemini_carpool.copy).toEqual({ tagline: '' })
    expect(reset.claude_weekly).toMatchObject({ hide_rules: false, rules: [] })
    expect(reset.hide_contact).toBe(false)
    expect(value('subtitle')).toContain('home.products.subtitle')
    expect(value('claude-rules')).toContain('home.products.claudeWeekly.rules.models')
    expect(value('contact')).toContain('home.products.contact')
    expect(carpool.createPlanVersion).not.toHaveBeenCalled()
    expect(payment.updatePlan).not.toHaveBeenCalled()
    expect(groups.update).not.toHaveBeenCalled()
  })

  it('saves display settings separately', async () => {
    homeProducts.updateHomeProductsSettings.mockImplementation(async (s) => s)
    const wrapper = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()

    await wrapper.get('#pc-contact').setValue('微信 abc')
    await wrapper.get('[data-testid="pc-display-save"]').trigger('click')
    await flushPromises()

    expect(homeProducts.updateHomeProductsSettings).toHaveBeenCalledWith(
      expect.objectContaining({
        contact: '微信 abc',
        dual_carpool: expect.objectContaining({ enabled: true, status: 'pilot' }),
        claude_weekly: expect.objectContaining({ plan_id: 3 })
      })
    )
    expect(carpool.createPlanVersion).not.toHaveBeenCalled()
    expect(payment.updatePlan).not.toHaveBeenCalled()
  })
})
