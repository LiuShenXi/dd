import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import DualCarpoolTermModal from '@/components/admin/user/DualCarpoolTermModal.vue'
import enAdminCarpool from '@/i18n/locales/en/admin/carpool'
import zhAdminCarpool from '@/i18n/locales/zh/admin/carpool'
import type { AdminUser } from '@/types'
import type { CarpoolDualAdminTerm, CarpoolDualPreview, CarpoolPlan } from '@/types/carpool'

const api = vi.hoisted(() => ({
  listPlans: vi.fn(),
  listDualTerms: vi.fn(),
  previewDualTerm: vi.fn(),
  openDualTerm: vi.fn(),
  renewDualTerm: vi.fn(),
  getAll: vi.fn(),
}))
const push = vi.hoisted(() => vi.fn())
const i18nTranslations = vi.hoisted(() => new Map<string, string>())

vi.mock('@/api/admin', () => ({
  adminAPI: {
    dualCarpool: {
      listPlans: api.listPlans,
      listDualTerms: api.listDualTerms,
      previewDualTerm: api.previewDualTerm,
      openDualTerm: api.openDualTerm,
      renewDualTerm: api.renewDualTerm,
    },
    groups: { getAll: api.getAll },
  },
}))

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string, values: Record<string, unknown> = {}) =>
      (i18nTranslations.get(key) ?? key).replace(/\{(\w+)\}/g, (match, name: string) =>
        name in values ? String(values[name]) : match
      ),
  }),
}))
vi.mock('vue-router', () => ({ useRouter: () => ({ push }) }))

const dualFourSeat: CarpoolPlan = {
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
  ...dualFourSeat,
  plan_id: 10,
  code: 'three_seat',
  name: 'pro',
  list_price_cny: '665.00',
  weekly_quota_usd: '500.00000000',
  boost_amount_usd: '50.00000000',
  default_concurrency: 2,
}

const activeDualTerm: CarpoolDualAdminTerm = {
  id: 15,
  user_id: 42,
  user_email: 'dual@example.invalid',
  plan_id: 9,
  plan_snapshot: dualFourSeat,
  gpt_term_id: 101,
  gemini_term_id: 102,
  gpt_group_id: 5,
  gemini_group_id: 6,
  starts_at: '2026-09-01T12:00:00+08:00',
  expires_at: '2026-09-29T12:00:00+08:00',
  status: 'active',
  payment_net_cny: '490.00',
  user_concurrency: 2,
  notes: null,
  created_at: '2026-09-01T12:00:00+08:00',
  gpt_term: {
    id: 101,
    user_id: 42,
    scope_id: 1,
    group_id: 5,
    plan_id: 9,
    plan_snapshot: dualFourSeat,
    starts_at: '2026-09-01T12:00:00+08:00',
    expires_at: '2026-09-29T12:00:00+08:00',
    status: 'active',
    boost_used: 0,
    boost_total: 2,
    boost_remaining: 2,
    history_complete: true,
    statistics_since: '2026-09-01T12:00:00+08:00',
    payment_net_cny: '0.00',
    current_cycle: {
      id: 1001,
      term_id: 101,
      user_id: 42,
      cycle_no: 1,
      starts_at: '2026-09-01T12:00:00+08:00',
      ends_at: '2026-09-08T12:00:00+08:00',
      base_quota_usd: '350.00000000',
      base_balance_usd: '300.00000000',
      boost_balance_usd: '0.00000000',
      manual_balance_usd: '0.00000000',
      available_usd: '300.00000000',
      initial_granted_usd: '350.00000000',
      reset_granted_usd: '0.00000000',
      boost_granted_usd: '0.00000000',
      adjustment_net_usd: '0.00000000',
      used_usd: '50.00000000',
      expired_usd: '0.00000000',
      state: 'active',
      revision: 1,
    },
    created_at: '2026-09-01T12:00:00+08:00',
  },
  gemini_term: {
    id: 102,
    user_id: 42,
    scope_id: 2,
    group_id: 6,
    plan_id: 9,
    plan_snapshot: dualFourSeat,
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
      id: 1002,
      term_id: 102,
      user_id: 42,
      cycle_no: 1,
      starts_at: '2026-09-01T12:00:00+08:00',
      ends_at: '2026-09-08T12:00:00+08:00',
      base_quota_usd: '350.00000000',
      base_balance_usd: '260.00000000',
      boost_balance_usd: '0.00000000',
      manual_balance_usd: '0.00000000',
      available_usd: '260.00000000',
      initial_granted_usd: '350.00000000',
      reset_granted_usd: '0.00000000',
      boost_granted_usd: '0.00000000',
      adjustment_net_usd: '0.00000000',
      used_usd: '90.00000000',
      expired_usd: '0.00000000',
      state: 'active',
      revision: 1,
    },
    created_at: '2026-09-01T12:00:00+08:00',
  },
}

const samplePreview: CarpoolDualPreview = {
  calculated_at: '2026-09-01T12:00:00+08:00',
  plan: dualFourSeat,
  starts_at: '2026-09-01T12:00:00+08:00',
  expires_at: '2026-09-29T12:00:00+08:00',
  default_concurrency: 2,
  gpt_preview: {
    calculated_at: '2026-09-01T12:00:00+08:00',
    mode: 'new',
    plan: dualFourSeat,
    starts_at: '2026-09-01T12:00:00+08:00',
    expires_at: '2026-09-29T12:00:00+08:00',
    cycles: [
      {
        cycle_no: 1,
        starts_at: '2026-09-01T12:00:00+08:00',
        ends_at: '2026-09-08T12:00:00+08:00',
        base_quota_usd: '350.00000000',
        initial_action: 'grant',
      },
    ],
    warnings: ['GPT warning preserved'],
  },
  gemini_preview: {
    calculated_at: '2026-09-01T12:00:00+08:00',
    mode: 'new',
    plan: dualFourSeat,
    starts_at: '2026-09-01T12:00:00+08:00',
    expires_at: '2026-09-29T12:00:00+08:00',
    cycles: [
      {
        cycle_no: 1,
        starts_at: '2026-09-01T12:00:00+08:00',
        ends_at: '2026-09-08T12:00:00+08:00',
        base_quota_usd: '350.00000000',
        initial_action: 'future_action',
      },
    ],
    warnings: ['Gemini warning preserved'],
  },
}

const user = { id: 42, email: 'dual@example.invalid' } as AdminUser

const stubs = {
  BaseDialog: { props: ['show'], template: '<div v-if="show"><slot /></div>' },
  LoadingSpinner: true,
  Select: {
    name: 'Select',
    props: ['modelValue', 'options'],
    emits: ['update:modelValue'],
    template: '<span class="select-stub">{{ modelValue }}</span>',
  },
  Icon: true,
}

function button(wrapper: VueWrapper, text: string) {
  const match = wrapper.findAll('button').find((item) => item.text().includes(text))
  if (!match) throw new Error(`button not found: ${text}`)
  return match
}

describe('DualCarpoolTermModal', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    i18nTranslations.clear()
    api.listPlans.mockResolvedValue([dualFourSeat, dualThreeSeat])
    api.getAll.mockResolvedValue([
      { id: 5, name: 'GPT Carpool', subscription_type: 'carpool', platform: 'openai', status: 'active' },
      { id: 6, name: 'Gemini Carpool', subscription_type: 'carpool', platform: 'gemini', status: 'active' },
      { id: 7, name: 'GPT Standard', subscription_type: 'standard', platform: 'openai', status: 'active' },
      { id: 8, name: 'Inactive Gemini', subscription_type: 'carpool', platform: 'gemini', status: 'inactive' },
      { id: 9, name: 'Claude Term', subscription_type: 'subscription', platform: 'anthropic', status: 'active' },
    ])
    api.listDualTerms.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20 })
    api.previewDualTerm.mockResolvedValue(samplePreview)
    api.openDualTerm.mockResolvedValue(activeDualTerm)
    api.renewDualTerm.mockResolvedValue(activeDualTerm)
  })

  it('filters GPT/Gemini groups, renders server preview with auto concurrency, and opens dual term with retry key stability', async () => {
    Object.entries(zhAdminCarpool.carpool.preview.initialAction).forEach(([k, v]) =>
      i18nTranslations.set(`admin.carpool.preview.initialAction.${k}`, v)
    )
    api.openDualTerm.mockRejectedValueOnce(new Error('network blip')).mockResolvedValueOnce(activeDualTerm)

    const wrapper = mount(DualCarpoolTermModal, { props: { show: true, user }, global: { stubs } })
    await flushPromises()

    const selects = wrapper.findAllComponents({ name: 'Select' })
    expect(selects[1].props('options')).toEqual([
      { value: 5, label: 'GPT Carpool' },
      { value: 7, label: 'GPT Standard' },
    ])
    expect(selects[2].props('options')).toEqual([{ value: 6, label: 'Gemini Carpool' }])

    await button(wrapper, 'admin.carpool.preview.action').trigger('click')
    await flushPromises()
    expect(api.previewDualTerm).toHaveBeenCalledWith(42, { plan_id: 9, starts_at: null })
    expect(wrapper.get('[data-testid="dual-preview-concurrency"]').text()).toContain('GPT 2 · Gemini 2')
    expect(wrapper.text()).toContain(zhAdminCarpool.carpool.preview.initialAction.grant)
    expect(wrapper.text()).toContain('future_action')
    expect(wrapper.text()).toContain('GPT warning preserved')
    expect(wrapper.text()).toContain('Gemini warning preserved')

    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(api.openDualTerm).toHaveBeenCalledTimes(2)
    expect(api.openDualTerm.mock.calls[0][2]).toBe(api.openDualTerm.mock.calls[1][2])
    expect(api.openDualTerm).toHaveBeenLastCalledWith(
      42,
      {
        plan_id: 9,
        gpt_group_id: 5,
        gemini_group_id: 6,
        starts_at: null,
        notes: null,
        payment: null,
      },
      expect.any(String)
    )
    expect(wrapper.emitted('success')).toHaveLength(1)
  })

  it('tracks dual plan price in payment amount until manually edited', async () => {
    const wrapper = mount(DualCarpoolTermModal, { props: { show: true, user }, global: { stubs } })
    await flushPromises()

    const checkbox = wrapper.findAll('input[type="checkbox"]')[0]
    await checkbox.setValue(true)
    const planSelect = wrapper.findAllComponents({ name: 'Select' })[0]
    await planSelect.vm.$emit('update:modelValue', 10)
    await flushPromises()

    const amount = wrapper.get('input[min="0.01"]')
    expect((amount.element as HTMLInputElement).value).toBe('665.00')

    await amount.setValue('600')
    await planSelect.vm.$emit('update:modelValue', 9)
    await flushPromises()
    expect((amount.element as HTMLInputElement).value).toBe('600')
  })

  it('displays active dual term summary, previews renewal, and renews via renewDualTerm', async () => {
    Object.entries(enAdminCarpool.carpool.preview.initialAction).forEach(([k, v]) =>
      i18nTranslations.set(`admin.carpool.preview.initialAction.${k}`, v)
    )
    api.listDualTerms.mockResolvedValue({ items: [activeDualTerm], total: 1, page: 1, page_size: 20 })
    const wrapper = mount(DualCarpoolTermModal, { props: { show: true, user }, global: { stubs } })
    await flushPromises()

    const summary = wrapper.get('[data-testid="dual-current-term"]')
    expect(summary.text()).toContain('$300.00')
    expect(summary.text()).toContain('2/2')
    expect(summary.text()).toContain('$260.00')
    expect(summary.text()).toContain('1/2')
    expect(summary.text()).toContain('GPT 2 · Gemini 2')
    expect(summary.text()).toContain('¥490.00')

    await button(wrapper, 'admin.carpool.actions.renew').trigger('click')
    await button(wrapper, 'admin.carpool.preview.action').trigger('click')
    await flushPromises()
    expect(api.previewDualTerm).toHaveBeenCalledWith(42, {
      plan_id: 9,
      renew_from_dual_term_id: 15,
      starts_at: activeDualTerm.expires_at,
    })

    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(api.openDualTerm).not.toHaveBeenCalled()
    expect(api.renewDualTerm).toHaveBeenCalledWith(15, { plan_id: 9, notes: null, payment: null }, expect.any(String))
  })

  it('discards stale load, preview, and submit responses when user changes', async () => {
    let resolveLoad!: (value: { items: CarpoolDualAdminTerm[]; total: number; page: number; page_size: number }) => void
    api.listDualTerms
      .mockReturnValueOnce(new Promise((resolve) => { resolveLoad = resolve }))
      .mockResolvedValueOnce({ items: [], total: 0, page: 1, page_size: 20 })

    const wrapper = mount(DualCarpoolTermModal, { props: { show: true, user }, global: { stubs } })
    await wrapper.setProps({ user: { ...user, id: 43, email: 'other@example.invalid' } })
    await flushPromises()

    resolveLoad({ items: [activeDualTerm], total: 1, page: 1, page_size: 20 })
    await flushPromises()
    expect(wrapper.find('[data-testid="dual-current-term"]').exists()).toBe(false)

    let resolvePreview!: (value: CarpoolDualPreview) => void
    api.previewDualTerm.mockReturnValueOnce(new Promise((resolve) => { resolvePreview = resolve }))
    await button(wrapper, 'admin.carpool.preview.action').trigger('click')
    await wrapper.setProps({ user: { ...user, id: 44, email: 'third@example.invalid' } })
    await flushPromises()
    resolvePreview(samplePreview)
    await flushPromises()
    expect(wrapper.find('[data-testid="dual-preview-panel"]').exists()).toBe(false)

    let resolveOpen!: (value: CarpoolDualAdminTerm) => void
    api.openDualTerm.mockReturnValueOnce(new Promise((resolve) => { resolveOpen = resolve }))
    await wrapper.get('form').trigger('submit')
    await wrapper.setProps({ user: { ...user, id: 45, email: 'fourth@example.invalid' } })
    await flushPromises()
    resolveOpen(activeDualTerm)
    await flushPromises()
    expect(wrapper.emitted('success')).toBeUndefined()
  })
})
