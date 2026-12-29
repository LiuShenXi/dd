import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import ProductConfigView from '@/views/admin/ProductConfigView.vue'
import type { CarpoolPlan } from '@/types/carpool'

enableAutoUnmount(afterEach)

const carpool = vi.hoisted(() => ({ listPlans: vi.fn(), createPlanVersion: vi.fn(), createPlan: vi.fn(), deletePlan: vi.fn() }))
const geminiCarpool = vi.hoisted(() => ({ listPlans: vi.fn(), createPlanVersion: vi.fn(), createPlan: vi.fn(), deletePlan: vi.fn() }))
const dualCarpool = vi.hoisted(() => ({ listPlans: vi.fn(), createPlanVersion: vi.fn(), createPlan: vi.fn(), deletePlan: vi.fn() }))
const trial = vi.hoisted(() => ({ getFreeTrialSettings: vi.fn(), updateFreeTrialSettings: vi.fn() }))
const inviteBoost = vi.hoisted(() => ({ getSettings: vi.fn(), updateSettings: vi.fn() }))
const groups = vi.hoisted(() => ({ getAll: vi.fn(), update: vi.fn() }))
const payment = vi.hoisted(() => ({ getPlans: vi.fn(), updatePlan: vi.fn(), createPlan: vi.fn() }))
const publicPages = vi.hoisted(() => ({ getAdminPublicPages: vi.fn(), savePublicPage: vi.fn() }))
const homeProducts = vi.hoisted(() => ({
  getHomeProductsSettings: vi.fn(), updateHomeProductsSettings: vi.fn(),
  getHomeEstimateSettings: vi.fn(), getHomeEstimateHistory: vi.fn(),
  getHomeEstimateModels: vi.fn(), updateHomeEstimateSettings: vi.fn()
}))
const toast = vi.hoisted(() => ({
  showSuccess: vi.fn(), showError: vi.fn(),
  cachedPublicSettings: { affiliate_enabled: false, invite_boost_enabled: false }
}))

vi.mock('@/api/inviteBoost', () => ({ inviteBoostAPI: inviteBoost }))
vi.mock('@/api/redeem', () => ({ redeemAPI: trial }))
vi.mock('@/api/admin', () => ({ default: { carpool, geminiCarpool, dualCarpool, groups } }))
vi.mock('@/api/admin/payment', () => ({ adminPaymentAPI: payment }))
vi.mock('@/api/publicPages', () => publicPages)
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
  plan_id: 90, code: 'four_seat', name: 'lite', version: 1, list_price_cny: '490.00', weekly_quota_usd: '350.00000000',
  duration_days: 28, cycle_days: 7, boost_ratio: '0.10000000', boost_amount_usd: '35.00000000', boost_count: 2,
  default_concurrency: 2, rounding_mode: 'half_up', enabled: true, is_latest: true
}
const dualThreeSeatNoConcurrency: CarpoolPlan = {
  plan_id: 91, code: 'three_seat', name: 'pro', version: 1, list_price_cny: '665.00', weekly_quota_usd: '500.00000000',
  duration_days: 28, cycle_days: 7, boost_ratio: '0.10000000', boost_amount_usd: '50.00000000', boost_count: 2,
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
  publicPages.getAdminPublicPages.mockResolvedValue([])
  homeProducts.getHomeEstimateSettings.mockResolvedValue({ automatic: true, models: [] })
  homeProducts.getHomeEstimateModels.mockResolvedValue(['model-a', 'model-b', 'unranked'])
  homeProducts.getHomeEstimateHistory.mockResolvedValue({
    dates: Array.from({ length: 7 }, (_, i) => '2026-12-' + (25 - i)),
    estimates: { unranked: [null, 412345678, 400000000, 300000000, 400000000, null, null] },
    automatic: ['model-a', 'model-b', 'c', 'd', 'e'].map(model => ({ model, estimated_tokens: 1000 }))
  })
  homeProducts.updateHomeEstimateSettings.mockImplementation(async settings => settings)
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
  trial.getFreeTrialSettings.mockResolvedValue({ enabled: false, quota_usd: 5, group_id: 0, validity_days: 7 })
  trial.updateFreeTrialSettings.mockImplementation(async settings => settings)
  toast.cachedPublicSettings.invite_boost_enabled = false
  inviteBoost.getSettings.mockResolvedValue({ enabled: false, card_count: 2, min_amount_usd: 50, trial_amount_usd: 30 })
  inviteBoost.updateSettings.mockImplementation(async settings => settings)
  payment.getPlans.mockResolvedValue({ data: [termPlan] })
})

describe('ProductConfigView', () => {
  const guide = {
    path: '/guides/example', kind: 'article', title: 'Guide title', description: 'Guide summary', visible: false,
    sections: [{ heading: 'Heading', paragraphs: ['Paragraph'], steps: ['Step'] }]
  }
  const index = { ...guide, kind: 'index', path: '/guides', title: 'Guide index', sections: [] }
  const pagesView = () => mount(ProductConfigView, { global: { stubs: { ...stubs, teleport: true } } })

  it('publishes one entrance only after an explicit save and leaves the related article private', async () => {
    publicPages.getAdminPublicPages.mockResolvedValueOnce([index, guide])
    publicPages.savePublicPage.mockResolvedValueOnce([{ ...index, visible: true }, guide])
    const view = pagesView()
    await flushPromises()
    const row = view.get('[data-page="/guides"]')
    expect(row.text()).toContain('home.resources.guides')
    expect(row.text()).toContain('pages.private')
    expect(row.get('a').attributes('to')).toBe(index.path)
    await row.get('button').trigger('click')
    const toggle = view.get('#pc-page-visible')
    expect(toggle.attributes('aria-checked')).toBe('false')
    await toggle.trigger('click')
    expect(publicPages.savePublicPage).not.toHaveBeenCalled()
    const save = view.get('[data-testid="pc-page-save"]')
    expect(save.text()).toContain('pages.publish')
    await save.trigger('click')
    await flushPromises()
    expect(publicPages.savePublicPage).toHaveBeenCalledWith({
      path: index.path, visible: true, title: index.title, description: index.description, sections: []
    })
    expect(view.get('[data-page="/guides"]').text()).toContain('pages.published')
    expect(view.get('[data-page="/guides/example"]').text()).toContain('pages.private')
  })

  it('revokes approval on editing, retains drafts on errors and saves ordered steps without publishing', async () => {
    publicPages.getAdminPublicPages.mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce([{ ...guide, visible: true }])
    publicPages.savePublicPage.mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce([guide])
    const view = pagesView()
    await flushPromises()
    const panel = view.get('[aria-labelledby="pc-pages-title"]')
    expect(panel.text()).toContain('pages.loadFailed')
    await panel.get('button').trigger('click')
    await flushPromises()
    await panel.get('[data-page] button').trigger('click')
    const dialog = view.get('[role="dialog"]')
    const toggle = dialog.get('#pc-page-visible')
    expect(toggle.attributes('aria-checked')).toBe('true')
    const save = dialog.get('[data-testid="pc-page-save"]')
    await dialog.get('[data-testid="page-title"]').setValue('')
    expect(save.attributes('disabled')).toBeDefined()
    await dialog.get('[data-testid="page-title"]').setValue('New title')
    expect(toggle.attributes('aria-checked')).toBe('false')
    await toggle.trigger('click')
    await dialog.findAll('textarea')[2].setValue('New step')
    expect(toggle.attributes('aria-checked')).toBe('false')
    expect(save.text()).toContain('pages.unpublish')
    await save.trigger('click')
    await flushPromises()
    expect(view.get('[role="dialog"] [role="alert"]').text()).toContain('offline')
    expect(panel.get('[data-page]').text()).toContain('pages.published')
    expect(guide.sections[0].steps).toEqual(['Step'])
    await view.get('[data-testid="pc-page-save"]').trigger('click')
    await flushPromises()
    expect(publicPages.savePublicPage).toHaveBeenLastCalledWith({
      path: guide.path, visible: false, title: 'New title', description: guide.description,
      sections: [{ heading: 'Heading', paragraphs: ['Paragraph'], steps: ['New step'] }]
    })
    expect(panel.get('[data-page]').text()).toContain('pages.private')
  })

  it('seeds five rows from automatic results and saves precise history choices and free text independently', async () => {
    const view = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()
    const toggle = view.get('#pc-auto-estimates')
    expect(toggle.attributes('aria-checked')).toBe('true')
    expect(homeProducts.getHomeEstimateHistory).not.toHaveBeenCalled()
    await toggle.trigger('click')
    await flushPromises()
    const fields = view.findAll<HTMLInputElement>('input[role=combobox]')
    expect(fields).toHaveLength(10)
    expect(fields[0].element.value).toBe('model-a')
    await fields[0].setValue('Unrank')
    await view.get('#pc-estimate-model-0-list [role=option]').trigger('click')
    expect(fields[1].element.value).toBe('')
    await fields[1].trigger('focus')
    const choices = view.findAll('#pc-estimate-tokens-0-list [role=option]')
    expect(choices).toHaveLength(7)
    expect(choices[0].attributes('aria-disabled')).toBe('true')
    expect(choices[1].text()).toContain('2026-12-24')
    await choices[1].trigger('click')
    await fields[2].setValue(' custom-model ')
    await fields[3].setValue('4.4亿')
    await fields[5].setValue('5.001万')
    await fields[7].setValue('1.234B')
    await fields[9].setValue('109,000')
    // Returning to manual refreshes the rolling dates without replacing edits.
    await toggle.trigger('click')
    await toggle.trigger('click')
    await flushPromises()
    expect(homeProducts.getHomeEstimateHistory).toHaveBeenCalledTimes(2)
    expect(homeProducts.getHomeEstimateModels).toHaveBeenCalledTimes(2)
    await view.get('[data-testid="pc-estimate-save"]').trigger('click')
    await flushPromises()
    expect(homeProducts.updateHomeEstimateSettings).toHaveBeenCalledWith({
      automatic: false,
      models: [
        { model: 'unranked', estimated_tokens: 412345678 },
        { model: 'custom-model', estimated_tokens: 440000000 },
        { model: 'c', estimated_tokens: 50010 },
        { model: 'd', estimated_tokens: 1234000000 },
        { model: 'e', estimated_tokens: 109000 }
      ]
    })
    expect(homeProducts.updateHomeProductsSettings).not.toHaveBeenCalled()
    expect(carpool.createPlanVersion).not.toHaveBeenCalled()
  })

  it('restores saved rows even without suggestions, rejects incomplete edits and can return to automatic', async () => {
    const models = ['a', 'b', 'c', 'd', 'custom'].map(model => ({ model, estimated_tokens: 567 }))
    homeProducts.getHomeEstimateSettings.mockResolvedValueOnce({ automatic: false, models })
    homeProducts.getHomeEstimateHistory.mockRejectedValueOnce(new Error('offline'))
    const view = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()
    expect(view.text()).toContain('admin.productConfig.estimates.optionsFailed')
    const input = view.get<HTMLInputElement>('#pc-estimate-tokens-4')
    const save = view.get('[data-testid="pc-estimate-save"]')
    expect(input.element.value).toBe('567')
    for (const invalid of ['', '0', '-10', '1.23456万', '5.7', '9007199254740992']) {
      await input.setValue(invalid)
      await save.trigger('click')
      expect(input.attributes('aria-invalid')).toBe('true')
    }
    expect(homeProducts.updateHomeEstimateSettings).not.toHaveBeenCalled()
    await input.setValue('1234')
    homeProducts.updateHomeEstimateSettings.mockRejectedValueOnce(new Error('offline'))
    await save.trigger('click')
    await flushPromises()
    expect(toast.showError).toHaveBeenCalledWith('admin.productConfig.estimates.saveFailed')
    expect(input.element.value).toBe('1234')
    await view.get('#pc-auto-estimates').trigger('click')
    await save.trigger('click')
    await flushPromises()
    expect(homeProducts.updateHomeEstimateSettings).toHaveBeenLastCalledWith({ automatic: true, models: [] })
    expect(view.find('#pc-estimate-tokens-4').exists()).toBe(false)
  })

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
    expect((wrapper.get('[data-testid="pc-concurrency-dual-three_seat"]').element as HTMLInputElement).value).toBe('2')

    const row = wrapper.get('[data-testid="pc-tier-dual-four_seat"]')
    const [price, quota] = row.findAll('input[inputmode="decimal"]')
    const concurrency = row.get('[data-testid="pc-concurrency-dual-four_seat"]')
    expect((concurrency.element as HTMLInputElement).value).toBe('2')
    expect(concurrency.attributes('aria-label')).toContain('admin.productConfig.dualConcurrency')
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
        name: 'lite',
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
    await row.get('#pc-name-gemini-four_seat').setValue(' pro（4人车，约 5x） ')
    await row.get('input[inputmode="decimal"]').setValue('355')
    await row.get('button').trigger('click')
    expect(wrapper.get('.confirm').text()).not.toContain('admin.productConfig.syncNotice')
    await wrapper.get('.do-confirm').trigger('click')
    await flushPromises()
    expect(geminiCarpool.createPlanVersion).toHaveBeenCalledWith(50, expect.objectContaining({ name: 'pro（4人车，约 5x）', list_price_cny: '355' }), expect.any(String))
    expect(carpool.createPlanVersion).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="pc-tier-gemini-four_seat"]').text()).toContain('v6')
    expect(wrapper.get('[data-testid="pc-tier-four_seat"]').text()).toContain('v5')
  })

  it('creates a dual tier after confirmation, reuses the key on retry and resorts by saved price', async () => {
    dualCarpool.createPlan.mockRejectedValueOnce(new Error('timeout')).mockResolvedValueOnce({
      ...dualFourSeat, name: 'custom', code: 'tier_123', plan_id: 123, list_price_cny: '550', weekly_quota_usd: '390'
    })
    const wrapper = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()
    const add = wrapper.get('[data-testid="pc-add-dual"]')
    await add.trigger('click')
    expect(add.attributes('disabled')).toBeDefined()
    const draft = wrapper.get('[data-testid="pc-tier-dual-draft"]')
    const [price, quota] = draft.findAll('input[inputmode="decimal"]')
    await price.setValue('550')
    await quota.setValue('390')
    await draft.get('#pc-name-dual-draft').setValue(' ')
    await draft.get('button').trigger('click')
    expect(wrapper.find('.confirm').exists()).toBe(false)
    expect(toast.showError).toHaveBeenCalledWith('admin.productConfig.invalidCarpool')

    await draft.get('#pc-name-dual-draft').setValue(' custom ')
    await draft.get('button').trigger('click')
    expect(wrapper.get('.confirm').text()).toContain('custom')
    expect(dualCarpool.createPlan).not.toHaveBeenCalled()
    await wrapper.get('.do-confirm').trigger('click')
    await flushPromises()
    expect(dualCarpool.createPlan).toHaveBeenCalledWith({
      name: 'custom', list_price_cny: '550', weekly_quota_usd: '390', default_concurrency: 2,
      boost_ratio: '0.10000000', boost_count: 2, enabled: true
    }, expect.any(String))
    expect(carpool.createPlan).not.toHaveBeenCalled()
    expect(dualCarpool.createPlanVersion).not.toHaveBeenCalled()
    expect(add.attributes('disabled')).toBeDefined()
    await draft.get('button').trigger('click')
    await wrapper.get('.do-confirm').trigger('click')
    await flushPromises()
    expect(dualCarpool.createPlan.mock.calls[1]).toEqual(dualCarpool.createPlan.mock.calls[0])
    expect(wrapper.findAll('[data-testid="product-config-dual"] tbody tr').map(row => row.attributes('data-testid'))).toEqual([
      'pc-tier-dual-four_seat', 'pc-tier-dual-tier_123', 'pc-tier-dual-three_seat'
    ])
    expect(add.attributes('disabled')).toBeUndefined()
  })

  it('supports adding the first tier, cancelling a draft locally and assigning a fresh key after edits', async () => {
    carpool.listPlans.mockResolvedValueOnce([])
    carpool.createPlan.mockRejectedValueOnce(new Error('timeout')).mockResolvedValueOnce(fourSeat)
    const wrapper = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()
    const add = wrapper.get('[data-testid="pc-add-gpt"]')
    await add.trigger('click')
    await wrapper.get('[data-testid="pc-delete-gpt-draft"]').trigger('click')
    expect(carpool.deletePlan).not.toHaveBeenCalled()
    expect(wrapper.find('#pc-name-gpt-draft').exists()).toBe(false)
    await add.trigger('click')
    const draft = wrapper.get('[data-testid="pc-tier-draft"]')
    const [price, quota] = draft.findAll('input[inputmode="decimal"]')
    await price.setValue('330')
    await quota.setValue('500')
    for (const name of ['First', 'Four-seat']) {
      await draft.get('#pc-name-gpt-draft').setValue(name)
      await draft.get('button').trigger('click')
      await wrapper.get('.do-confirm').trigger('click')
      await flushPromises()
    }
    expect(carpool.createPlan.mock.calls[0][1]).not.toEqual(carpool.createPlan.mock.calls[1][1])
    expect(wrapper.get('#pc-name-gpt-four_seat').element).toHaveProperty('value', 'Four-seat')
  })

  it('deletes only the confirmed persisted tier, leaving the row on failure and keeping other pools', async () => {
    geminiCarpool.deletePlan.mockRejectedValueOnce(new Error('timeout')).mockResolvedValueOnce({ enabled: false })
    const wrapper = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()
    const remove = wrapper.get('[data-testid="pc-delete-gemini-four_seat"]')
    await wrapper.get('#pc-name-gemini-four_seat').setValue('unsaved')
    await remove.trigger('click')
    expect(wrapper.get('.confirm').text()).toContain('Four-seat')
    expect(wrapper.get('.confirm').text()).not.toContain('unsaved')
    expect(geminiCarpool.deletePlan).not.toHaveBeenCalled()
    await wrapper.get('.do-confirm').trigger('click')
    await flushPromises()
    expect(geminiCarpool.deletePlan).toHaveBeenCalledWith(50, expect.any(String))
    expect(wrapper.find('#pc-name-gemini-four_seat').exists()).toBe(true)
    await remove.trigger('click')
    await wrapper.get('.do-confirm').trigger('click')
    await flushPromises()
    expect(geminiCarpool.deletePlan.mock.calls[1]).toEqual(geminiCarpool.deletePlan.mock.calls[0])
    expect(wrapper.find('#pc-name-gemini-four_seat').exists()).toBe(false)
    expect(wrapper.find('#pc-name-gpt-four_seat').exists()).toBe(true)
    expect(carpool.deletePlan).not.toHaveBeenCalled()
    expect(dualCarpool.deletePlan).not.toHaveBeenCalled()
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

    expect(wrapper.find('#pc-tier_concurrency, #pc-seats').exists()).toBe(false)
    await wrapper.get('#pc-subtitle').setValue('限时 95 折')
    await wrapper.get('#pc-gpt-name').setValue('周末专车')
    await wrapper.get('#pc-gemini-tagline').setValue('')
    await wrapper.get('#pc-dual-rules').setValue('每 {cycle} 天补满\n共 {boosts} 次')
    await wrapper.get('#pc-claude-rules').setValue('')
    await wrapper.get('#pc-contact').setValue('')
    const saved = await save()
    expect(saved.copy).toEqual({ subtitle: '限时 95 折' })
    expect(saved.gpt_carpool.copy).toEqual({ name: '周末专车' })
    expect(saved.gemini_carpool.copy).toEqual({ tagline: '' })
    expect(saved.dual_carpool.rules).toEqual(['每 {cycle} 天补满', '共 {boosts} 次'])
    expect(saved.claude_weekly).toMatchObject({ hide_rules: true, rules: [] })
    expect(saved.hide_contact).toBe(true)
    expect(value('claude-rules')).toBe('')
    expect(value('contact')).toBe('')

    for (const id of ['subtitle', 'gpt-name', 'claude-rules', 'contact']) {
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

  it('opens and focuses each detailed rules editor from a visible shortcut without saving', async () => {
    const wrapper = mount(ProductConfigView, { attachTo: document.body, global: { stubs } })
    await flushPromises()
    for (const product of ['gpt', 'gemini', 'dual', 'claude']) {
      const panel = wrapper.get<HTMLDetailsElement>(`[data-testid="pc-${product}-editor"]`)
      const shortcut = wrapper.get(`button[aria-controls="pc-${product}-document"]`)
      expect(panel.element.open).toBe(false)
      expect(shortcut.isVisible()).toBe(true)
      await shortcut.trigger('click')
      expect(panel.element.open).toBe(true)
      expect(document.activeElement).toBe(panel.get('textarea[id$="-document"]').element)
    }
    expect(homeProducts.updateHomeProductsSettings).not.toHaveBeenCalled()
  })

  it('previews Markdown per product, saves independently of summaries and can clear the published text', async () => {
    homeProducts.updateHomeProductsSettings.mockImplementation(async (s) => s)
    const wrapper = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()
    const gpt = wrapper.get('[data-testid="pc-gpt-editor"]')
    const markdown = '## 开通说明\n\n- **第一步**\n\n<script>bad()</script>'
    await gpt.get('#pc-gpt-document').setValue(markdown)
    await wrapper.get('#pc-claude-document').setValue('## 周卡')
    expect(gpt.get('article h2').text()).toBe('开通说明')
    expect(gpt.get('article li strong').text()).toBe('第一步')
    expect(gpt.find('script').exists()).toBe(false)
    expect(wrapper.get('[data-testid="pc-claude-editor"] article h2').text()).toBe('周卡')
    expect(homeProducts.updateHomeProductsSettings).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="pc-display-save"]').trigger('click')
    await flushPromises()
    expect(homeProducts.updateHomeProductsSettings.mock.lastCall?.[0]).toMatchObject({
      gpt_carpool: { rules_markdown: markdown, rules: [] },
      claude_weekly: { rules_markdown: '## 周卡' }
    })
    await gpt.get('#pc-gpt-document').setValue('')
    await wrapper.get('[data-testid="pc-display-save"]').trigger('click')
    await flushPromises()
    expect(homeProducts.updateHomeProductsSettings.mock.lastCall?.[0]).toMatchObject({
      gpt_carpool: { rules_markdown: '' },
      claude_weekly: { rules_markdown: '## 周卡' }
    })
    expect(gpt.text()).toContain('home.products.docPending')
    expect(carpool.createPlanVersion).not.toHaveBeenCalled()
  })

  it('formats the selected text in the document editor', async () => {
    const wrapper = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()
    const editor = wrapper.get<HTMLTextAreaElement>('#pc-gpt-document')
    await editor.setValue('第一步')
    editor.element.setSelectionRange(0, 3)
    await button(wrapper, 'admin.productConfig.documentTools.bold').trigger('click')
    await flushPromises()
    expect(editor.element.value).toBe('**第一步**')
    expect(wrapper.get('[data-testid="pc-gpt-editor"] article strong').text()).toBe('第一步')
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


describe('referral boost settings', () => {
  it('validates each pass amount independently and never enables cash rebates', async () => {
    const view = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()
    const count = view.get('#pc-invite-boost-count')
    const amount = view.get('#pc-invite-boost-min')
    const trialAmount = view.get<HTMLInputElement>('#pc-invite-boost-trial')
    expect(trialAmount.element.value).toBe('30')
    const form = view.get('form:has(#pc-invite-boost-count)')
    await view.get('#pc-invite-boost-enabled').trigger('click')
    for (const value of ['', '1', '2.5', '101']) {
      await count.setValue(value)
      await form.trigger('submit')
    }
    await count.setValue('3')
    for (const value of ['', '49.99', '50.001', '1000000.01']) {
      await amount.setValue(value)
      await form.trigger('submit')
    }
    await amount.setValue('50.25')
    expect(trialAmount.element.value).toBe('30')
    for (const value of ['', '0', '-1', '0.001', '12.345', '1000000.01']) {
      await trialAmount.setValue(value)
      await form.trigger('submit')
    }
    expect(inviteBoost.updateSettings).not.toHaveBeenCalled()
    expect(toast.showError).toHaveBeenLastCalledWith('admin.productConfig.inviteBoost.invalidTrialAmount')
    await trialAmount.setValue('24.50')
    await form.trigger('submit')
    await flushPromises()
    expect(inviteBoost.updateSettings).toHaveBeenCalledWith({
      enabled: true, card_count: 3, min_amount_usd: 50.25, trial_amount_usd: 24.5
    })
    expect(toast.cachedPublicSettings).toEqual({ affiliate_enabled: false, invite_boost_enabled: true })
    expect(trial.updateFreeTrialSettings).not.toHaveBeenCalled()
    expect(homeProducts.updateHomeProductsSettings).not.toHaveBeenCalled()
  })

  it.each([0.01, 1000000])('allows a trial reward of %s without changing the monthly minimum', async value => {
    const view = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()
    await view.get('#pc-invite-boost-trial').setValue(String(value))
    await view.get('form:has(#pc-invite-boost-count)').trigger('submit')
    await flushPromises()
    expect(inviteBoost.updateSettings).toHaveBeenCalledWith({
      enabled: false, card_count: 2, min_amount_usd: 50, trial_amount_usd: value
    })
  })

  it('keeps the rest of product configuration available if rewards fail to load', async () => {
    inviteBoost.getSettings.mockRejectedValueOnce(new Error('offline'))
    const view = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()
    expect(view.find('[data-testid="pc-invite-boost-save"]').exists()).toBe(false)
    expect(view.find('[data-testid="pc-free-trial-save"]').exists()).toBe(true)
    await view.get('section[aria-labelledby="pc-invite-boost-title"] button').trigger('click')
    await flushPromises()
    expect(view.get('#pc-invite-boost-enabled').attributes('aria-checked')).toBe('false')
  })
})

describe('GPT trial settings', () => {
  const group = {
    id: 3, platform: 'openai', name: 'GPT', status: 'active',
    subscription_type: 'subscription', subscription_quota_mode: 'windows'
  }
  const save = '[data-testid="pc-free-trial-save"]'
  it('limits group choices and saves numeric settings separately from homepage and group changes', async () => {
    groups.getAll.mockResolvedValue([
      group, termGroup, { ...group, id: 4, status: 'inactive' },
      { ...group, id: 5, subscription_type: 'standard' }, { ...group, id: 6, subscription_quota_mode: 'term' }
    ])
    const view = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()
    expect(view.get('#pc-free-trial-enabled').attributes('aria-checked')).toBe('false')
    expect(view.findAll('#pc-free-trial-group option').map(o => o.attributes('value'))).toEqual(['0', '3'])
    await view.get('#pc-free-trial-enabled').trigger('click')
    await view.get(save).trigger('click')
    expect(trial.updateFreeTrialSettings).not.toHaveBeenCalled()
    await view.get('#pc-free-trial-group').setValue('3')
    await view.get('#pc-free-trial-quota').setValue('15.09')
    const days = view.get<HTMLInputElement>('#pc-free-trial-days')
    expect(days.element.value).toBe('7')
    await days.setValue('28')
    expect(days.element.checkValidity()).toBe(true)
    await view.get(save).trigger('click')
    await flushPromises()
    expect(trial.updateFreeTrialSettings).toHaveBeenCalledWith({
      enabled: true, group_id: 3, quota_usd: 15.09, validity_days: 28
    })
    expect(days.element.value).toBe('28')
    expect(homeProducts.updateHomeProductsSettings).not.toHaveBeenCalled()
    expect(groups.update).not.toHaveBeenCalled()
  })

  it('prevents over-limit grants but still allows disabling them', async () => {
    groups.getAll.mockResolvedValue([{ ...group, weekly_limit_usd: 5 }])
    trial.getFreeTrialSettings.mockResolvedValue({ enabled: true, group_id: 3, quota_usd: 5, validity_days: 7 })
    const view = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()
    expect(view.get(save).attributes('disabled')).toBeUndefined()
    await view.get('#pc-free-trial-quota').setValue('5.01')
    expect(view.get(save).attributes('disabled')).toBeDefined()
    await view.get('#pc-free-trial-enabled').trigger('click')
    await view.get(save).trigger('click')
    expect(trial.updateFreeTrialSettings).toHaveBeenCalledWith({
      enabled: false, group_id: 3, quota_usd: 5.01, validity_days: 7
    })
  })

  it('rejects out-of-range amounts and days, and fractional cents', async () => {
    const view = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()
    for (const quota of ['', '0', '0.001', '5.999', '1000000.01']) {
      await view.get('#pc-free-trial-quota').setValue(quota)
      await view.get(save).trigger('click')
    }
    await view.get('#pc-free-trial-quota').setValue('0.01')
    for (const days of ['', '-1', '0', '1.5', '36501']) {
      await view.get('#pc-free-trial-days').setValue(days)
      await view.get(save).trigger('click')
      expect(toast.showError).toHaveBeenLastCalledWith('admin.productConfig.errors.FREE_TRIAL_INVALID_DAYS')
    }
    expect(trial.updateFreeTrialSettings).not.toHaveBeenCalled()
    for (const days of [1, 8, 45, 36500]) {
      await view.get('#pc-free-trial-days').setValue(String(days))
      await view.get(save).trigger('click')
      await flushPromises()
      expect(trial.updateFreeTrialSettings).toHaveBeenLastCalledWith({
        enabled: false, group_id: 0, quota_usd: 0.01, validity_days: days
      })
    }
  })

  it('does not overwrite saved settings with defaults if only trial loading fails', async () => {
    trial.getFreeTrialSettings.mockRejectedValueOnce(new Error('offline'))
    const view = mount(ProductConfigView, { global: { stubs } })
    await flushPromises()
    expect(view.find(save).exists()).toBe(false)
    expect(view.find('[data-testid="pc-display-save"]').exists()).toBe(true)
    await view.get('[data-testid="free-trial-config"] button').trigger('click')
    await flushPromises()
    expect(view.find(save).exists()).toBe(true)
  })
})
