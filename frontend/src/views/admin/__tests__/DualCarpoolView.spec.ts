import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import DualCarpoolView from '@/views/admin/DualCarpoolView.vue'
import type { CarpoolAdminTerm, CarpoolDualAdminTerm, CarpoolPaymentRecord, CarpoolPlan } from '@/types/carpool'

const SystemDateTimeFormat = Intl.DateTimeFormat
enableAutoUnmount(afterEach)
afterEach(() => { vi.restoreAllMocks() })

const dualAPI = vi.hoisted(() => ({
  listPlans: vi.fn(),
  createPlanVersion: vi.fn(),
  updateUserConcurrency: vi.fn(),
  listDualTerms: vi.fn(),
  renewDualTerm: vi.fn(),
  terminateDualTerm: vi.fn(),
  listDualPayments: vi.fn(),
  addDualPayment: vi.fn(),
}))
const push = vi.hoisted(() => vi.fn())
const routeQuery = vi.hoisted(() => ({ value: {} as Record<string, string> }))
const showSuccess = vi.hoisted(() => vi.fn())
const showError = vi.hoisted(() => vi.fn())
const i18nTranslations = vi.hoisted(() => new Map<string, string>())

vi.mock('@/api/admin', () => ({ adminAPI: { dualCarpool: dualAPI } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess, showError }) }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({
    t: (key: string, values: Record<string, unknown> = {}) =>
      (i18nTranslations.get(key) ?? key).replace(/\{(\w+)\}/g, (match, name: string) =>
        name in values ? String(values[name]) : match
      ),
  }),
}))
vi.mock('vue-router', () => ({
  useRouter: () => ({ push }),
  useRoute: () => ({ query: routeQuery.value }),
}))

const dualPlan: CarpoolPlan = {
  plan_id: 9,
  code: 'four_seat',
  name: 'lite',
  version: 1,
  list_price_cny: '490.00',
  weekly_quota_usd: '350.00000000',
  cycle_5_quota_usd: null,
  duration_days: 28,
  cycle_days: 7,
  reset_mode: 'rolling',
  boost_ratio: '0.10000000',
  boost_amount_usd: '35.00000000',
  boost_count: 2,
  default_concurrency: 2,
  rounding_mode: 'half_up',
  enabled: true,
  is_latest: true,
}

const dualThreeSeat: CarpoolPlan = {
  ...dualPlan,
  plan_id: 10,
  code: 'three_seat',
  name: 'pro',
  list_price_cny: '665.00',
  weekly_quota_usd: '500.00000000',
  boost_amount_usd: '50.00000000',
  default_concurrency: 2,
}

function sideTerm(id: number, userId: number, scopeId: 1 | 2, available: string): CarpoolAdminTerm {
  return {
    id,
    user_id: userId,
    scope_id: scopeId,
    group_id: scopeId === 1 ? 5 : 6,
    plan_id: dualPlan.plan_id,
    plan_snapshot: dualPlan,
    starts_at: '2026-09-01T12:00:00+08:00',
    expires_at: '2026-09-29T12:00:00+08:00',
    status: 'active',
    boost_used: 1,
    boost_total: 2,
    boost_remaining: 1,
    history_complete: true,
    statistics_since: '2026-09-01T12:00:00+08:00',
    payment_net_cny: '0.00',
    current_cycle: {
      id: id * 10,
      term_id: id,
      user_id: userId,
      cycle_no: 1,
      starts_at: '2026-09-01T12:00:00+08:00',
      ends_at: '2026-09-08T12:00:00+08:00',
      base_quota_usd: '350.00000000',
      base_balance_usd: available,
      boost_balance_usd: '0.00000000',
      manual_balance_usd: '0.00000000',
      available_usd: available,
      initial_granted_usd: '350.00000000',
      reset_granted_usd: '0.00000000',
      boost_granted_usd: '0.00000000',
      adjustment_net_usd: '0.00000000',
      used_usd: '0.00000000',
      expired_usd: '0.00000000',
      state: 'active',
      revision: 1,
    },
    created_at: '2026-09-01T12:00:00+08:00',
  }
}

function dualTerm(id: number, userId: number, overrides: Partial<CarpoolDualAdminTerm> = {}): CarpoolDualAdminTerm {
  return {
    id,
    user_id: userId,
    user_email: `dual-${userId}@example.invalid`,
    plan_id: dualPlan.plan_id,
    plan_snapshot: dualPlan,
    gpt_term_id: id * 100 + 1,
    gemini_term_id: id * 100 + 2,
    gpt_group_id: 5,
    gemini_group_id: 6,
    starts_at: '2026-09-01T12:00:00+08:00',
    expires_at: '2026-09-29T12:00:00+08:00',
    status: 'active',
    payment_net_cny: '490.00',
    user_concurrency: 2,
    notes: null,
    created_at: '2026-09-01T12:00:00+08:00',
    gpt_term: sideTerm(id * 100 + 1, userId, 1, '320.50000000'),
    gemini_term: sideTerm(id * 100 + 2, userId, 2, '280.25000000'),
    ...overrides,
  }
}

const stubs = {
  AppLayout: { template: '<main><slot /></main>' },
  BaseDialog: { props: ['show'], emits: ['close'], template: '<section v-if="show" class="dialog"><slot /></section>' },
  EmptyState: { props: ['title'], template: '<div class="empty-state">{{ title }}</div>' },
  LoadingSpinner: true,
  Pagination: true,
  Icon: true,
  Select: {
    name: 'Select',
    props: ['modelValue', 'options'],
    emits: ['update:modelValue'],
    template: '<span class="select-stub">{{ modelValue }}</span>',
  },
}

function button(wrapper: VueWrapper, text: string, index = 0) {
  const matches = wrapper.findAll('button').filter((item) => item.text().includes(text))
  if (!matches[index]) throw new Error(`button not found: ${text} at ${index}`)
  return matches[index]
}

async function mountView() {
  const wrapper = mount(DualCarpoolView, { global: { stubs } })
  await flushPromises()
  return wrapper
}

describe('DualCarpoolView', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    routeQuery.value = {}
    i18nTranslations.clear()
    vi.spyOn(Intl, 'DateTimeFormat').mockImplementation((locales, options) => new SystemDateTimeFormat(locales ?? 'en-US', options))
    dualAPI.listPlans.mockResolvedValue([dualPlan, dualThreeSeat])
    dualAPI.listDualTerms.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20 })
    dualAPI.updateUserConcurrency.mockResolvedValue({ user_id: 42, scope_id: 3, concurrency: 4 })
    dualAPI.renewDualTerm.mockResolvedValue(dualTerm(2, 42))
    dualAPI.terminateDualTerm.mockResolvedValue(dualTerm(1, 42, { status: 'terminated' }))
    dualAPI.listDualPayments.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 50 })
    dualAPI.addDualPayment.mockResolvedValue({})
    dualAPI.createPlanVersion.mockResolvedValue({ ...dualPlan, plan_id: 11, version: 2 })
  })

  it('renders dual terms with GPT/Gemini quota, concurrency, and quick navigation links', async () => {
    dualAPI.listDualTerms.mockResolvedValue({
      items: [dualTerm(1, 42)],
      total: 1,
      page: 1,
      page_size: 20,
    })
    const wrapper = await mountView()
    expect(wrapper.text()).toContain('dual-42@example.invalid')
    expect(wrapper.text()).toContain('#42')
    expect(wrapper.text()).toContain('$320.50')
    expect(wrapper.text()).toContain('$280.25')
    expect(wrapper.text()).toContain('1/2')
    const limits = wrapper.get('[data-testid="dual-term-concurrency"]')
    expect(limits.text()).toContain('GPT 2')
    expect(limits.text()).toContain('Gemini 2')
    expect(wrapper.text()).toContain('¥490.00')

    await wrapper.get('[data-testid="dual-open-users"]').trigger('click')
    expect(push).toHaveBeenCalledWith('/admin/users?carpool=dual')

    await wrapper.get('[data-testid="dual-link-gpt"]').trigger('click')
    expect(push).toHaveBeenCalledWith({ path: '/admin/carpool', query: { user_id: '42' } })

    await wrapper.get('[data-testid="dual-link-gemini"]').trigger('click')
    expect(push).toHaveBeenCalledWith({ path: '/admin/gemini-carpool', query: { user_id: '42' } })
  })

  it('edits dual concurrency (>= 1) and ignores stale responses when switching targets', async () => {
    dualAPI.listDualTerms.mockResolvedValue({
      items: [dualTerm(1, 42, { user_concurrency: 3 }), dualTerm(2, 43, { user_concurrency: 4 })],
      total: 2,
      page: 1,
      page_size: 20,
    })
    let rejectFirst!: (reason: unknown) => void
    dualAPI.updateUserConcurrency
      .mockReturnValueOnce(new Promise((_resolve, reject) => { rejectFirst = reject }))
      .mockResolvedValueOnce({ user_id: 43, scope_id: 3, concurrency: 5 })

    const wrapper = await mountView()
    const btns = wrapper.findAll('[data-testid="dual-concurrency-btn"]')
    await btns[0].trigger('click')
    await wrapper.get('[data-testid="dual-concurrency-input"]').setValue('0')
    expect(wrapper.get('[data-testid="dual-concurrency-form"] button[type="submit"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="dual-concurrency-form"]').trigger('submit')
    expect(dualAPI.updateUserConcurrency).not.toHaveBeenCalled()

    await wrapper.get('[data-testid="dual-concurrency-input"]').setValue('6')
    await wrapper.get('[data-testid="dual-concurrency-form"]').trigger('submit')

    // Switch to second row before first request fails
    await btns[1].trigger('click')
    rejectFirst(new Error('stale dual concurrency error'))
    await flushPromises()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="dual-concurrency-form"]').exists()).toBe(true)

    await wrapper.get('[data-testid="dual-concurrency-input"]').setValue('5')
    await wrapper.get('[data-testid="dual-concurrency-form"]').trigger('submit')
    await flushPromises()
    expect(dualAPI.updateUserConcurrency).toHaveBeenLastCalledWith(43, 5)
    expect(showSuccess).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="dual-concurrency-form"]').exists()).toBe(false)
  })

  it('renews a dual term with latest enabled matching tier, handles disabled tier safely, and rotates key on edit', async () => {
    dualAPI.listPlans.mockResolvedValue([{ ...dualPlan, plan_id: 12, version: 2 }, dualThreeSeat])
    dualAPI.listDualTerms.mockResolvedValue({ items: [dualTerm(7, 42)], total: 1, page: 1, page_size: 20 })
    dualAPI.renewDualTerm.mockRejectedValueOnce(new Error('retry me')).mockResolvedValueOnce(dualTerm(8, 42))

    const wrapper = await mountView()
    await wrapper.get('[data-testid="dual-renew-btn"]').trigger('click')
    const select = wrapper.get('.dialog').findComponent({ name: 'Select' })
    expect(select.props('modelValue')).toBe(12)

    await wrapper.get('[data-testid="dual-renew-form"]').trigger('submit')
    await flushPromises()
    await wrapper.get('[data-testid="dual-renew-form"]').trigger('submit')
    await flushPromises()
    expect(dualAPI.renewDualTerm).toHaveBeenCalledTimes(2)
    expect(dualAPI.renewDualTerm.mock.calls[1][2]).toBe(dualAPI.renewDualTerm.mock.calls[0][2])
    expect(dualAPI.renewDualTerm).toHaveBeenLastCalledWith(7, { plan_id: 12, notes: null, payment: null }, expect.any(String))

    // Disabled original tier must not silently select another tier
    dualAPI.listPlans.mockResolvedValue([{ ...dualPlan, enabled: false }, dualThreeSeat])
    const wrapperDisabled = await mountView()
    await wrapperDisabled.get('[data-testid="dual-renew-btn"]').trigger('click')
    expect(wrapperDisabled.get('.dialog').findComponent({ name: 'Select' }).props('modelValue')).toBeNull()
  })

  it('records dual payments and terminates a dual term with idempotency keys', async () => {
    const history: CarpoolPaymentRecord = {
      id: 31,
      term_id: 7,
      amount_cny: '490.00',
      payment_kind: 'payment',
      paid_at: '2026-09-02T10:00:00+08:00',
      channel: 'wechat',
      external_order_no: 'WX-1',
      notes: null,
      recorded_by: 1,
      recorded_at: '2026-09-02T10:00:00+08:00',
    }
    dualAPI.listDualTerms.mockResolvedValue({ items: [dualTerm(7, 42)], total: 1, page: 1, page_size: 20 })
    dualAPI.listDualPayments.mockResolvedValue({ items: [history], total: 1, page: 1, page_size: 50 })

    const wrapper = await mountView()
    await wrapper.get('[data-testid="dual-payment-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('.dialog').text()).toContain('wechat')
    await wrapper.get('.dialog input[type="number"]').setValue('100')
    await wrapper.get('.dialog input[type="datetime-local"]').setValue('2026-09-05T12:00')
    await wrapper.get('[data-testid="dual-payment-form"]').trigger('submit')
    await flushPromises()
    expect(dualAPI.addDualPayment).toHaveBeenCalledWith(
      7,
      expect.objectContaining({ amount_cny: '100', payment_kind: 'payment', channel: 'manual' }),
      expect.any(String)
    )

    await wrapper.get('[data-testid="dual-terminate-btn"]').trigger('click')
    await wrapper.get('.dialog textarea').setValue('member refund')
    await wrapper.get('[data-testid="dual-terminate-form"]').trigger('submit')
    await flushPromises()
    expect(dualAPI.terminateDualTerm).toHaveBeenCalledWith(7, 'member refund', expect.any(String))
  })

  it('renders dual plans tab and creates a new dual plan version with default_concurrency', async () => {
    const wrapper = await mountView()
    await button(wrapper, 'admin.carpool.tabs.plans').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('$350.00 × 2')
    expect(wrapper.text()).toContain('four_seat')
    await wrapper.get('[data-testid="dual-edit-plan-btn"]').trigger('click')
    await wrapper.get('[data-testid="dual-plan-default-concurrency"]').setValue('5')
    await wrapper.get('[data-testid="dual-plan-form"]').trigger('submit')
    await flushPromises()

    expect(dualAPI.createPlanVersion).toHaveBeenCalledWith(
      9,
      {
        name: 'lite',
        list_price_cny: '490.00',
        weekly_quota_usd: '350.00000000',
        boost_ratio: '0.10000000',
        boost_count: 2,
        default_concurrency: 5,
        enabled: true,
      },
      expect.any(String)
    )
  })
})
