import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import CarpoolView from '@/views/admin/CarpoolView.vue'
import enAdminCarpool from '@/i18n/locales/en/admin/carpool'
import zhAdminCarpool from '@/i18n/locales/zh/admin/carpool'
import type { CarpoolAdminTerm, CarpoolLedgerEntry, CarpoolPaymentRecord, CarpoolPlan, CarpoolResetBatch, CarpoolResetObservation } from '@/types/carpool'

const SystemDateTimeFormat = Intl.DateTimeFormat
enableAutoUnmount(afterEach)
afterEach(() => { vi.restoreAllMocks() })

const api = vi.hoisted(() => ({
  listPlans: vi.fn(), listTerms: vi.fn(), listCycles: vi.fn(), listLedger: vi.fn(), listBillingExceptions: vi.fn(),
  listResetBatches: vi.fn(), listResetObservations: vi.fn(), listPayments: vi.fn(), addPayment: vi.fn(),
  renewTerm: vi.fn(), grantBoosts: vi.fn(), terminateTerm: vi.fn(), adjustCycle: vi.fn(), reconcileBillingException: vi.fn(),
  registerResetQualification: vi.fn(), scheduleResetBatch: vi.fn(), createPlanVersion: vi.fn(),
  executeOfficialReset: vi.fn(), updateUserConcurrency: vi.fn(),
}))
const geminiAPI = vi.hoisted(() => ({ listPlans: vi.fn(), listTerms: vi.fn(), grantBoosts: vi.fn(), updateUserConcurrency: vi.fn() }))
const push = vi.hoisted(() => vi.fn())
const routeQuery = vi.hoisted(() => ({ value: {} as Record<string, string> }))
const showSuccess = vi.hoisted(() => vi.fn())
const listUsers = vi.hoisted(() => vi.fn())
const i18nTranslations = vi.hoisted(() => new Map<string, string>())

vi.mock('@/api/admin', () => ({ adminAPI: { carpool: api, geminiCarpool: geminiAPI, users: { list: listUsers } } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess, showError: vi.fn() }) }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string, values: Record<string, unknown> = {}) => (i18nTranslations.get(key) ?? key).replace(/\{(\w+)\}/g, (match, name: string) => name in values ? String(values[name]) : match) }),
}))
vi.mock('vue-router', () => ({ useRouter: () => ({ push }), useRoute: () => ({ query: routeQuery.value }) }))

const plan: CarpoolPlan = {
  plan_id: 3, code: 'four-seat', name: 'Four-seat', version: 1, list_price_cny: '330.00', weekly_quota_usd: '550.00000000',
  cycle_5_quota_usd: null, duration_days: 28, cycle_days: 7, boost_ratio: '0.10000000', boost_amount_usd: '55.00000000',
  reset_mode: 'rolling', boost_count: 3, rounding_mode: 'half_up', enabled: true, is_latest: true,
}

function term(id: number, userId: number): CarpoolAdminTerm {
  return {
    id, user_id: userId, scope_id: 1, group_id: 8, plan_id: plan.plan_id, plan_snapshot: plan,
    starts_at: '2026-09-01T12:00:00+08:00', expires_at: '2026-09-29T12:00:00+08:00', next_natural_reset_at: '2026-09-08T12:00:00+08:00', status: 'active',
    boost_used: 0, boost_remaining: 3, history_complete: true, statistics_since: '2026-09-01T12:00:00+08:00',
    payment_net_cny: '0.00', current_cycle: null, created_at: '2026-09-01T12:00:00+08:00',
  }
}

const stubs = {
  AppLayout: { template: '<main><slot /></main>' },
  BaseDialog: { props: ['show'], emits: ['close'], template: '<section v-if="show" class="dialog"><slot /></section>' },
  EmptyState: true, LoadingSpinner: true, Pagination: true, Icon: true,
  Select: { name: 'Select', props: ['modelValue', 'options'], emits: ['update:modelValue'], template: '<span class="select-stub">{{ modelValue }}</span>' },
}

function button(wrapper: VueWrapper, text: string, index = 0) {
  const matches = wrapper.findAll('button').filter((item) => item.text().includes(text))
  if (!matches[index]) throw new Error(`button not found: ${text} at ${index}`)
  return matches[index]
}

async function mountTermsView() {
  const wrapper = mount(CarpoolView, { global: { stubs } })
  await flushPromises()
  return wrapper
}

async function mountResetsView() {
  const wrapper = mount(CarpoolView, { global: { stubs } })
  await flushPromises()
  await button(wrapper, 'admin.carpool.tabs.resets').trigger('click')
  await flushPromises()
  return wrapper
}

describe('CarpoolView async identity guards', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    routeQuery.value = {}
    // Keep the browser locale deterministic across Windows and Linux runners.
    vi.spyOn(Intl, 'DateTimeFormat').mockImplementation((locales, options) => new SystemDateTimeFormat(locales ?? 'en-US', options))
    i18nTranslations.clear()
    listUsers.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20 })
    api.listPlans.mockResolvedValue([plan])
    api.listTerms.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20 })
    api.listCycles.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20 })
    api.listLedger.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20 })
    api.listBillingExceptions.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20 })
    api.listResetBatches.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20 })
    api.listResetObservations.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20 })
    api.listPayments.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 50 })
    api.addPayment.mockResolvedValue({})
    api.renewTerm.mockResolvedValue({})
    api.terminateTerm.mockResolvedValue({})
    api.executeOfficialReset.mockResolvedValue({ id: 9, target_count: 3 })
    api.updateUserConcurrency.mockResolvedValue({ user_id: 101, scope_id: 1, concurrency: 2 })
    geminiAPI.updateUserConcurrency.mockResolvedValue({ user_id: 101, scope_id: 2, concurrency: 3 })
  })

  it('cancels an official reset without mutation', async () => {
    const wrapper = await mountResetsView()
    await wrapper.get('[data-testid="official-reset-open"]').trigger('click')
    expect(wrapper.find('.dialog').exists()).toBe(true)

    await button(wrapper, 'common.cancel').trigger('click')
    expect(api.executeOfficialReset).not.toHaveBeenCalled()
    expect(wrapper.find('.dialog').exists()).toBe(false)
  })

  it('defaults to membership overview without loading a migration user roster', async () => {
    api.listTerms.mockResolvedValue({ items: [{ ...term(1, 101), user_email: 'member@example.invalid' }], total: 1, page: 1, page_size: 20 })
    const wrapper = await mountTermsView()
    expect(wrapper.get('[role="tab"][aria-selected="true"]').text()).toBe('admin.carpool.tabs.terms')
    expect(wrapper.findAll('[role="tab"]')).toHaveLength(6)
    expect(wrapper.text()).not.toContain('admin.carpool.tabs.users')
    expect(wrapper.text()).not.toContain('admin.carpool.columns.ordinaryBalance')
    expect(wrapper.text()).toContain('member@example.invalid')
    expect(wrapper.text()).toContain('#101')
    expect(listUsers).not.toHaveBeenCalled()
    expect(api.listTerms).toHaveBeenCalledTimes(1)
    expect(api.listTerms).toHaveBeenCalledWith({ page: 1, page_size: 20, user_id: undefined, status: undefined })
  })

  it.each([
    { locale: 'zh', messages: zhAdminCarpool },
    { locale: 'en', messages: enAdminCarpool },
  ])('shows expired funds separately from spendable balances and actual usage in $locale', async ({ messages }) => {
    const labels = messages.carpool.cycleAmounts
    Object.entries(labels).forEach(([key, value]) => i18nTranslations.set(`admin.carpool.cycleAmounts.${key}`, value))
    const membership = term(38, 101)
    api.listTerms.mockResolvedValue({ items: [membership], total: 1 })
    const common = {
      term_id: membership.id, starts_at: membership.starts_at, ends_at: membership.expires_at,
      base_quota_usd: '500', available_usd: '0', used_usd: '0', expired_usd: '0',
    }
    const items = [
      { state: 'active', available_usd: '490.34', used_usd: '9.66' },
      { state: 'closed', expired_usd: '500' },
      { state: 'closed', expired_usd: '483.89141372', used_usd: '16.10858628' },
      { state: 'closed', expired_usd: '204.45447524', used_usd: '295.54552476' },
      { state: 'closed', expired_usd: '0', used_usd: '500' },
      { state: 'closing', available_usd: '433.56', used_usd: '66.44' },
      { state: 'scheduled' },
      { state: 'missed' },
    ].map((item, i) => ({ ...common, id: i + 1, cycle_no: i + 1, ...item }))
    api.listCycles.mockResolvedValue({ items, total: items.length })

    const wrapper = await mountTermsView()
    await wrapper.get('[aria-label="admin.carpool.actions.expand"]').trigger('click')
    await flushPromises()
    expect(api.listCycles).toHaveBeenCalledWith(expect.objectContaining({ term_id: membership.id }))
    const cards = wrapper.findAll('[data-testid="carpool-term-cycle"]')
    expect(cards.map(card => card.findAll('dt').map(label => label.text()))).toEqual([
      [labels.available, labels.used], [labels.expired, labels.used], [labels.expired, labels.used],
      [labels.expired, labels.used], [labels.expired, labels.used], [labels.closing, labels.used],
      [labels.planned], [labels.planned],
    ])
    expect(cards.map(card => card.findAll('dd').map(value => value.text()))).toEqual([
      ['$490.34', '$9.66'], ['$500.00', '$0.00'], ['$483.89', '$16.11'], ['$204.45', '$295.55'],
      ['$0.00', '$500.00'], ['$433.56', '$66.44'], ['$500.00'], ['$500.00'],
    ])
  })

  it.each([zhAdminCarpool, enAdminCarpool])('separates expired and available amounts in the cycles table %#', async ({ carpool }) => {
    const { expiredUsd, availableUsd } = carpool.columns
    i18nTranslations.set('admin.carpool.columns.expiredUsd', expiredUsd)
    i18nTranslations.set('admin.carpool.columns.availableUsd', availableUsd)
    const common = { starts_at: '2026-12-01T00:00:00Z', ends_at: '2026-12-08T00:00:00Z', available_usd: '0' }
    const items = [
      { ...common, id: 1, state: 'closed', expired_usd: '500' },
      { ...common, id: 2, state: 'closed', expired_usd: '0' },
      { ...common, id: 3, state: 'active', expired_usd: '0' },
    ]
    api.listCycles.mockResolvedValue({ items, total: items.length })
    const wrapper = await mountTermsView()
    await button(wrapper, 'admin.carpool.tabs.cycles').trigger('click')
    await flushPromises()
    const headers = wrapper.findAll('thead th').map(cell => cell.text())
    const values = (name: string) => wrapper.findAll('tbody tr').map(row => row.findAll('td')[headers.indexOf(name)].text())
    expect(values(expiredUsd)).toEqual(['$500.00', '$0.00', '$0.00'])
    expect(values(availableUsd)).toEqual(['—', '—', '$0.00'])
  })

  it('refreshes expanded periods without letting an earlier load overwrite a newly closed period', async () => {
    const membership = term(1, 101)
    const cycle = { id: 1, cycle_no: 1, starts_at: membership.starts_at, ends_at: membership.expires_at, used_usd: '0' }
    api.listTerms.mockResolvedValue({ items: [membership], total: 1 })
    let finish!: (value: unknown) => void
    api.listCycles.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
      .mockResolvedValueOnce({ items: [{ ...cycle, state: 'closed', available_usd: '0', expired_usd: '500' }], total: 1 })

    const wrapper = await mountTermsView()
    await wrapper.get('[aria-label="admin.carpool.actions.expand"]').trigger('click')
    await button(wrapper, 'carpool.refresh').trigger('click')
    await flushPromises()
    expect(api.listCycles).toHaveBeenCalledTimes(2)
    finish({ items: [{ ...cycle, state: 'active', available_usd: '400' }], total: 1 })
    await flushPromises()
    const card = wrapper.get('[data-testid="carpool-term-cycle"]')
    expect(card.get('dt').text()).toBe('admin.carpool.cycleAmounts.expired')
    expect(card.get('dd').text()).toBe('$500.00')
  })

  it.each([
    { tab: 'cycles', load: api.listCycles, fields: { starts_at: '2026-09-08T09:40:16+08:00', ends_at: '2026-09-15T09:40:16+08:00', state: 'active' } },
    { tab: 'ledger', load: api.listLedger, fields: { effective_at: '2026-09-08T09:40:16+08:00', event_type: 'usage', bucket: 'base', delta_usd: '-1.00000000', event_key: 'usage-test' } },
    { tab: 'exceptions', load: api.listBillingExceptions, fields: { admitted_at: '2026-09-08T09:40:16+08:00', status: 'reconcile_required', request_id: 'request-test' } },
  ])('shows the user projection from the $tab list without fetching users', async ({ tab, load, fields }) => {
    load.mockResolvedValue({ items: [{ id: 1, term_id: 2, cycle_id: 3, user_id: 101, user_email: 'member@example.invalid', ...fields }], total: 1, page: 1, page_size: 20 })
    const wrapper = await mountTermsView()
    await button(wrapper, `admin.carpool.tabs.${tab}`).trigger('click')
    await flushPromises()
    const userCell = wrapper.get('tbody tr').findAll('td')[tab === 'exceptions' ? 1 : 0]
    expect(userCell.text()).toContain('member@example.invalid')
    expect(userCell.text()).toContain('#101')
    expect(listUsers).not.toHaveBeenCalled()
  })

  it('confirms once, disables close while in flight, and reports the affected count', async () => {
    let resolveReset!: (value: unknown) => void
    api.executeOfficialReset.mockReturnValueOnce(new Promise((resolve) => { resolveReset = resolve }))
    const wrapper = await mountResetsView()
    await wrapper.get('[data-testid="official-reset-open"]').trigger('click')
    await wrapper.get('[data-testid="official-reset-form"]').trigger('submit')

    expect(api.executeOfficialReset).toHaveBeenCalledTimes(1)
    const requestKey = api.executeOfficialReset.mock.calls[0][0]
    expect(requestKey).toEqual(expect.any(String))
    expect(wrapper.get('[data-testid="official-reset-confirm"]').attributes('disabled')).toBeDefined()
    await wrapper.get('.dialog').trigger('close')
    expect(wrapper.find('.dialog').exists()).toBe(true)

    resolveReset({ id: 9, target_count: 3 })
    await flushPromises()
    expect(wrapper.find('.dialog').exists()).toBe(false)
    expect(showSuccess).toHaveBeenCalledWith('admin.carpool.reset.official.success')
  })

  it('keeps an uncertain official reset key across close and reopen, then rotates after success', async () => {
    api.executeOfficialReset.mockRejectedValueOnce(new Error('connection lost')).mockResolvedValueOnce({ id: 10, target_count: 2 }).mockResolvedValueOnce({ id: 11, target_count: 1 })
    const wrapper = await mountResetsView()
    await wrapper.get('[data-testid="official-reset-open"]').trigger('click')
    await wrapper.get('[data-testid="official-reset-form"]').trigger('submit')
    await flushPromises()
    const firstKey = api.executeOfficialReset.mock.calls[0][0]
    expect(wrapper.text()).toContain('connection lost')

    await button(wrapper, 'common.cancel').trigger('click')
    await wrapper.get('[data-testid="official-reset-open"]').trigger('click')
    await wrapper.get('[data-testid="official-reset-form"]').trigger('submit')
    await flushPromises()
    expect(api.executeOfficialReset).toHaveBeenCalledTimes(2)
    expect(api.executeOfficialReset.mock.calls[1][0]).toBe(firstKey)

    await wrapper.get('[data-testid="official-reset-open"]').trigger('click')
    await wrapper.get('[data-testid="official-reset-form"]').trigger('submit')
    await flushPromises()
    expect(api.executeOfficialReset.mock.calls[2][0]).not.toBe(firstKey)
  })

  it('keeps the newest term load when an older refresh resolves last', async () => {
    let resolveFirst!: (value: { items: CarpoolAdminTerm[]; total: number; page: number; page_size: number }) => void
    api.listTerms
      .mockReturnValueOnce(new Promise((resolve) => { resolveFirst = resolve }))
      .mockResolvedValueOnce({ items: [term(2, 202)], total: 1, page: 1, page_size: 20 })
    const wrapper = await mountTermsView()

    await button(wrapper, 'carpool.refresh').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('#202')
    expect(wrapper.text()).toContain('admin.carpool.columns.nextGrant')
    expect(wrapper.text()).not.toContain('admin.carpool.noNaturalRefill')

    resolveFirst({ items: [term(1, 101)], total: 1, page: 1, page_size: 20 })
    await flushPromises()
    expect(wrapper.text()).toContain('#202')
    expect(wrapper.text()).not.toContain('#101')
  })

  it('does not let a delayed payment success close a newly selected term', async () => {
    const first = term(1, 101)
    const second = term(2, 202)
    let resolvePayment!: (value: unknown) => void
    const secondHistory = { id: 22, term_id: 2, amount_cny: '20.00', payment_kind: 'payment', paid_at: '2026-09-05T12:00:00+08:00', channel: 'second-history', external_order_no: null, recorded_by: 1, notes: null, recorded_at: '2026-09-05T12:00:00+08:00' } as CarpoolPaymentRecord
    api.listTerms.mockResolvedValue({ items: [first, second], total: 2, page: 1, page_size: 20 })
    api.listPayments.mockResolvedValueOnce({ items: [], total: 0, page: 1, page_size: 50 }).mockResolvedValueOnce({ items: [secondHistory], total: 1, page: 1, page_size: 50 })
    api.addPayment.mockReturnValueOnce(new Promise((resolve) => { resolvePayment = resolve }))
    const wrapper = await mountTermsView()

    await button(wrapper, 'admin.carpool.actions.payment', 0).trigger('click')
    await flushPromises()
    await wrapper.get('.dialog input[type="number"]').setValue('10')
    await wrapper.get('.dialog input[type="datetime-local"]').setValue('2026-09-05T12:00')
    await wrapper.get('.dialog form').trigger('submit')
    await button(wrapper, 'admin.carpool.actions.payment', 1).trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('second-history')

    resolvePayment({})
    await flushPromises()
    expect(wrapper.find('.dialog').exists()).toBe(true)
    expect(wrapper.text()).toContain('second-history')
    expect(showSuccess).not.toHaveBeenCalled()
  })

  it('closes and clears a successful payment before its refresh resolves', async () => {
    const first = term(1, 101)
    let resolveRefresh!: (value: { items: CarpoolAdminTerm[]; total: number; page: number; page_size: number }) => void
    api.listTerms
      .mockResolvedValueOnce({ items: [first], total: 1, page: 1, page_size: 20 })
      .mockReturnValueOnce(new Promise((resolve) => { resolveRefresh = resolve }))
    const wrapper = await mountTermsView()

    await button(wrapper, 'admin.carpool.actions.payment').trigger('click')
    await flushPromises()
    await wrapper.get('.dialog input[type="number"]').setValue('10')
    await wrapper.get('.dialog input[type="datetime-local"]').setValue('2026-09-05T12:00')
    await wrapper.get('.dialog form').trigger('submit')
    await flushPromises()

    expect(api.addPayment).toHaveBeenCalledTimes(1)
    expect(wrapper.find('.dialog').exists()).toBe(false)
    expect(showSuccess).toHaveBeenCalledTimes(1)
    resolveRefresh({ items: [first], total: 1, page: 1, page_size: 20 })
    await flushPromises()
  })

  it('does not let a stale cross-dialog success close the current action', async () => {
    const first = term(1, 101)
    let resolveRenew!: (value: unknown) => void
    api.listTerms.mockResolvedValue({ items: [first], total: 1, page: 1, page_size: 20 })
    api.renewTerm.mockReturnValueOnce(new Promise((resolve) => { resolveRenew = resolve }))
    const wrapper = await mountTermsView()

    await button(wrapper, 'admin.carpool.actions.renew', 0).trigger('click')
    await wrapper.get('.dialog form').trigger('submit')
    await button(wrapper, 'common.cancel').trigger('click')
    await button(wrapper, 'admin.carpool.actions.terminate', 0).trigger('click')
    await flushPromises()

    resolveRenew({})
    await flushPromises()
    expect(wrapper.find('.dialog textarea').exists()).toBe(true)
    expect(showSuccess).not.toHaveBeenCalled()
  })

  it('does not let a stale cross-dialog error overwrite the current action', async () => {
    const first = term(1, 101)
    let rejectRenew!: (reason: unknown) => void
    api.listTerms.mockResolvedValue({ items: [first], total: 1, page: 1, page_size: 20 })
    api.renewTerm.mockReturnValueOnce(new Promise((_resolve, reject) => { rejectRenew = reject }))
    const wrapper = await mountTermsView()

    await button(wrapper, 'admin.carpool.actions.renew', 0).trigger('click')
    await wrapper.get('.dialog form').trigger('submit')
    await button(wrapper, 'common.cancel').trigger('click')
    await button(wrapper, 'admin.carpool.actions.terminate', 0).trigger('click')
    await flushPromises()

    rejectRenew(new Error('stale renewal failure'))
    await flushPromises()
    expect(wrapper.find('.dialog textarea').exists()).toBe(true)
    expect(wrapper.text()).not.toContain('stale renewal failure')
  })

  it('grants boosts once for the selected active term, then refreshes the real total', async () => {
    const active = { ...term(9, 101), user_email: 'member@example.invalid', boost_total: 5, boost_used: 4, boost_remaining: 1 }
    const items = [
      active,
      { ...term(10, 102), status: 'pending' },
      { ...term(11, 103), status: 'expired' },
      { ...term(12, 104), status: 'terminated' },
      { ...term(13, 105), plan_snapshot: { ...plan, boost_amount_usd: '0.00000000' } },
    ]
    api.listTerms.mockResolvedValueOnce({ items, total: 5 })
      .mockResolvedValueOnce({ items: [{ ...active, boost_total: 7, boost_remaining: 3 }], total: 1 })
    let resolveGrant!: (value: unknown) => void
    api.grantBoosts.mockReturnValueOnce(new Promise((resolve) => { resolveGrant = resolve }))
    Object.entries(zhAdminCarpool.carpool.boostGrant).forEach(([key, value]) => i18nTranslations.set(`admin.carpool.boostGrant.${key}`, value))
    const wrapper = await mountTermsView()
    expect(wrapper.findAll('button').filter((item) => item.text() === '发加油卡')).toHaveLength(1)
    expect(wrapper.get('tbody tr').text()).toContain('1/5')
    await button(wrapper, '发加油卡').trigger('click')
    const dialog = wrapper.get('.dialog')
    expect(dialog.text()).toContain('member@example.invalid')
    expect(dialog.text()).toContain('合约 #9')
    expect(dialog.text()).toContain('$55.00')
    expect(dialog.text()).toContain('1 → 2')
    expect(dialog.text()).toContain('用户领取后才会增加额度')
    await dialog.get('input').setValue('2')
    await dialog.get('textarea').setValue('  补发  ')
    expect(dialog.text()).toContain('1 → 3')
    await dialog.get('form').trigger('submit')
    await dialog.get('form').trigger('submit')
    expect(api.grantBoosts).toHaveBeenCalledTimes(1)
    expect(api.grantBoosts).toHaveBeenCalledWith(9, { count: 2, reason: '补发', expected_total: 5 }, expect.any(String))
    expect(dialog.get('button[type="submit"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('tbody tr').text()).toContain('1/5')
    resolveGrant({ user_id: 101, count: 2 })
    await flushPromises()
    expect(showSuccess).toHaveBeenCalledWith('已向用户 #101 发放 2 张加油卡')
    expect(wrapper.find('.dialog').exists()).toBe(false)
    expect(api.listTerms).toHaveBeenCalledTimes(2)
    expect(wrapper.get('tbody tr').text()).toContain('3/7')
  })

  it('only grants boosts to the Gemini term in Gemini management, even for a dual member', async () => {
    const gemini = { ...term(12, 101), scope_id: 2, boost_total: 5, boost_remaining: 4 }
    geminiAPI.listPlans.mockResolvedValue([plan])
    geminiAPI.listTerms.mockResolvedValue({ items: [term(9, 101), gemini], total: 2 })
    geminiAPI.grantBoosts.mockResolvedValue({ user_id: 101, count: 1 })
    const wrapper = mount(CarpoolView, { props: { gemini: true }, global: { stubs } })
    await flushPromises()
    expect(wrapper.findAll('button').filter((item) => item.text() === 'admin.carpool.boostGrant.action')).toHaveLength(1)
    await button(wrapper, 'admin.carpool.boostGrant.action').trigger('click')
    await wrapper.get('.dialog textarea').setValue('Gemini credit')
    await wrapper.get('.dialog form').trigger('submit')
    await flushPromises()
    expect(geminiAPI.grantBoosts).toHaveBeenCalledWith(12, { count: 1, reason: 'Gemini credit', expected_total: 5 }, expect.any(String))
    expect(geminiAPI.listTerms).toHaveBeenCalledTimes(2)
    expect(api.grantBoosts).not.toHaveBeenCalled()
    expect(api.listTerms).not.toHaveBeenCalled()
  })

  it('rejects invalid boost grants, and reuses a key only for an unchanged retry', async () => {
    api.listTerms.mockResolvedValue({ items: [term(1, 101)], total: 1 })
    api.grantBoosts.mockRejectedValue(new Error('connection lost'))
    const wrapper = await mountTermsView()
    await button(wrapper, 'admin.carpool.boostGrant.action').trigger('click')
    const dialog = wrapper.get('.dialog')
    for (const [count, reason] of [['1', '  '], ['1', 'a'.repeat(201)], ['0', 'x'], ['1.5', 'x'], ['101', 'x'], ['', 'x']]) {
      await dialog.get('input').setValue(count)
      await dialog.get('textarea').setValue(reason)
      await dialog.get('form').trigger('submit')
      expect(dialog.get('button[type="submit"]').attributes('disabled')).toBeDefined()
    }
    expect(api.grantBoosts).not.toHaveBeenCalled()
    await dialog.get('input').setValue('1')
    await dialog.get('form').trigger('submit')
    await flushPromises()
    expect(api.grantBoosts).toHaveBeenCalledWith(1, { count: 1, reason: 'x', expected_total: 3 }, expect.any(String))
    expect(dialog.text()).toContain('connection lost')
    await button(wrapper, 'common.cancel').trigger('click')
    await button(wrapper, 'admin.carpool.boostGrant.action').trigger('click')
    await wrapper.get('.dialog textarea').setValue('x')
    await wrapper.get('.dialog form').trigger('submit')
    await flushPromises()
    expect(api.grantBoosts.mock.calls[1][2]).toBe(api.grantBoosts.mock.calls[0][2])
    await wrapper.get('.dialog input').setValue('100')
    await wrapper.get('.dialog form').trigger('submit')
    await flushPromises()
    expect(api.grantBoosts.mock.calls[2][2]).not.toBe(api.grantBoosts.mock.calls[1][2])
  })

  it('requires a refresh when another admin has already changed the boost total', async () => {
    api.listTerms.mockResolvedValue({ items: [term(1, 101)], total: 1 })
    api.grantBoosts.mockRejectedValueOnce({ reason: 'CARPOOL_BOOST_TOTAL_CHANGED' })
    i18nTranslations.set('admin.carpool.boostGrant.conflict', enAdminCarpool.carpool.boostGrant.conflict)
    const wrapper = await mountTermsView()
    await button(wrapper, 'admin.carpool.boostGrant.action').trigger('click')
    await wrapper.get('.dialog textarea').setValue('make up')
    await wrapper.get('.dialog form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('Refresh the list')
    await wrapper.get('.dialog form').trigger('submit')
    expect(api.grantBoosts).toHaveBeenCalledTimes(1)
    await button(wrapper, 'carpool.refresh', 1).trigger('click')
    await flushPromises()
    expect(wrapper.find('.dialog').exists()).toBe(false)
    expect(api.listTerms).toHaveBeenCalledTimes(2)
  })

  it.each(['success', 'failure'])('ignores a late boost grant %s while another grant is in progress', async (outcome) => {
    api.listTerms.mockResolvedValue({ items: [term(1, 101), term(2, 102)], total: 2 })
    let finishFirst!: () => void
    api.grantBoosts.mockReturnValueOnce(new Promise((resolve, reject) => {
      finishFirst = () => outcome === 'success' ? resolve({ user_id: 101, count: 1 }) : reject(new Error('stale error'))
    })).mockReturnValueOnce(new Promise(() => {}))
    const wrapper = await mountTermsView()
    for (const index of [0, 1]) {
      await button(wrapper, 'admin.carpool.boostGrant.action', index).trigger('click')
      await wrapper.get('.dialog textarea').setValue('grant')
      await wrapper.get('.dialog form').trigger('submit')
    }
    finishFirst()
    await flushPromises()
    expect(wrapper.get('.dialog').text()).toContain('#102')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.get('.dialog button[type="submit"]').attributes('disabled')).toBeDefined()
    expect(showSuccess).not.toHaveBeenCalled()
  })

  it('offers only enabled plans and maps a superseded term to its latest tier version', async () => {
    const oldTerm = { ...term(1, 101), plan_id: 2, plan_snapshot: { ...plan, plan_id: 2, version: 1 } }
    const replacement = { ...plan, plan_id: 4, version: 2 }
    const disabled = { ...plan, plan_id: 5, code: 'disabled-tier', name: 'Disabled', enabled: false }
    api.listPlans.mockResolvedValue([replacement, disabled])
    api.listTerms.mockResolvedValue({ items: [oldTerm], total: 1, page: 1, page_size: 20 })
    const wrapper = await mountTermsView()

    await button(wrapper, 'admin.carpool.actions.renew', 0).trigger('click')
    const select = wrapper.get('.dialog').findComponent({ name: 'Select' })
    expect(select.props('modelValue')).toBe(4)
    expect(select.props('options')).toEqual([{ value: 4, label: 'Four-seat' }])
    await wrapper.get('.dialog form').trigger('submit')
    await flushPromises()
    expect(api.renewTerm).toHaveBeenCalledWith(1, { plan_id: 4, notes: null, payment: null }, expect.any(String))
  })

  it.each([
    { quota: '450.00000000', label: '450.00', days: 28, weekly: true, duration: false },
    { quota: '1000.00000000', label: '1,000.00', days: 28, weekly: true, duration: false },
    { quota: '550.00000000', label: '550.00', days: 7, weekly: false, duration: true },
  ])('preserves the default custom renewal for $quota quota and $days days', async ({ quota, label, days, weekly, duration }) => {
    const current = term(1, 101)
    current.plan_snapshot = { ...plan, weekly_quota_usd: quota, duration_days: days, weekly_quota_customized: weekly, duration_customized: duration }
    const replacement = { ...plan, plan_id: 4, version: 2 }
    api.listPlans.mockResolvedValue([replacement])
    api.listTerms.mockResolvedValue({ items: [current], total: 1, page: 1, page_size: 20 })
    i18nTranslations.set('admin.carpool.renewal.keepCurrentTerms', enAdminCarpool.carpool.renewal.keepCurrentTerms)
    const wrapper = await mountTermsView()

    await button(wrapper, 'admin.carpool.actions.renew', 0).trigger('click')
    const select = wrapper.get('.dialog').findComponent({ name: 'Select' })
    expect(select.props('modelValue')).toBe(0)
    expect(select.props('options')).toEqual([
      { value: 0, label: `Keep current terms ($${label} weekly, ${days} days)` },
      { value: 4, label: 'Four-seat' },
    ])
    await wrapper.get('.dialog form').trigger('submit')
    await flushPromises()
    expect(api.renewTerm).toHaveBeenCalledWith(1, { plan_id: 0, notes: null, payment: null }, expect.any(String))
  })

  it('keeps a custom renewal retry key but rotates it when an explicit replacement is selected', async () => {
    const current = term(1, 101)
    current.plan_snapshot = { ...plan, weekly_quota_usd: '450.00000000', weekly_quota_customized: true }
    api.listPlans.mockResolvedValue([{ ...plan, plan_id: 4, version: 2 }])
    api.listTerms.mockResolvedValue({ items: [current], total: 1, page: 1, page_size: 20 })
    api.renewTerm.mockRejectedValueOnce(new Error('retry')).mockRejectedValueOnce(new Error('retry'))
    i18nTranslations.set('admin.carpool.renewal.keepCurrentTerms', zhAdminCarpool.carpool.renewal.keepCurrentTerms)
    const wrapper = await mountTermsView()

    await button(wrapper, 'admin.carpool.actions.renew', 0).trigger('click')
    const select = wrapper.get('.dialog').findComponent({ name: 'Select' })
    expect(select.props('options')[0].label).toBe('保留当前约定（每周 $450.00，28 天）')
    await wrapper.get('.dialog form').trigger('submit')
    await flushPromises()
    await wrapper.get('.dialog form').trigger('submit')
    await flushPromises()
    expect(api.renewTerm.mock.calls[1][2]).toBe(api.renewTerm.mock.calls[0][2])

    select.vm.$emit('update:modelValue', 4)
    await flushPromises()
    await wrapper.get('.dialog form').trigger('submit')
    await flushPromises()
    expect(api.renewTerm.mock.calls[2][1]).toEqual({ plan_id: 4, notes: null, payment: null })
    expect(api.renewTerm.mock.calls[2][2]).not.toBe(api.renewTerm.mock.calls[0][2])
  })

  it('does not silently preserve a disabled custom tier or select another tier', async () => {
    const current = term(1, 101)
    current.plan_snapshot = { ...plan, duration_days: 7, duration_customized: true }
    api.listPlans.mockResolvedValue([{ ...plan, enabled: false }, { ...plan, plan_id: 4, code: 'other-tier', name: 'Other tier' }])
    api.listTerms.mockResolvedValue({ items: [current], total: 1, page: 1, page_size: 20 })
    const wrapper = await mountTermsView()

    await button(wrapper, 'admin.carpool.actions.renew', 0).trigger('click')
    const select = wrapper.get('.dialog').findComponent({ name: 'Select' })
    expect(select.props('modelValue')).toBeNull()
    expect(select.props('options')).toEqual([{ value: 4, label: 'Other tier' }])
    await wrapper.get('.dialog form').trigger('submit')
    expect(api.renewTerm).not.toHaveBeenCalled()
  })

  it('lets administrators change the snapshot boost count from three to two', async () => {
    api.createPlanVersion.mockResolvedValue({ ...plan, plan_id: 4, version: 2 })
    const wrapper = mount(CarpoolView, { global: { stubs } })
    await flushPromises()

    await button(wrapper, 'admin.carpool.tabs.plans').trigger('click')
    await flushPromises()
    await button(wrapper, 'admin.carpool.actions.editPlan').trigger('click')
    const boostCount = wrapper.get('.dialog input[type="number"][min="2"]')
    expect(boostCount.attributes('disabled')).toBeUndefined()
    expect((boostCount.element as HTMLInputElement).value).toBe('3')
    await boostCount.setValue('2')
    const defaultConcurrency = wrapper.get('[data-testid="plan-default-concurrency"]')
    await defaultConcurrency.setValue('4')
    await wrapper.get('.dialog form').trigger('submit')
    await flushPromises()

    expect(api.createPlanVersion).toHaveBeenCalledWith(3, {
      name: 'Four-seat',
      list_price_cny: '330.00',
      weekly_quota_usd: '550.00000000',
      boost_ratio: '0.10000000',
      boost_count: 2,
      default_concurrency: 4,
      enabled: true,
    }, expect.any(String))
  })

  it('reads initial user_id and routes dual members to dual management instead of editing the single limit', async () => {
    routeQuery.value = { user_id: '101' }
    api.listTerms.mockResolvedValue({
      items: [
        { ...term(1, 101), user_concurrency: 0, dual_term_id: 77 },
        { ...term(2, 102), user_concurrency: 3, dual_term_id: null },
        { ...term(3, 103), user_concurrency: 0, dual_term_id: null },
      ],
      total: 3,
      page: 1,
      page_size: 20,
    })
    const wrapper = await mountTermsView()
    expect(api.listTerms).toHaveBeenCalledWith({ page: 1, page_size: 20, user_id: 101, status: undefined })
    const cells = wrapper.findAll('[data-testid="carpool-term-concurrency"]')
    expect(cells[0].text()).toBe('admin.carpool.dual.manage')
    expect(cells[1].text()).toBe('3')
    expect(cells[2].text()).toBe('admin.carpool.concurrency.unlimited')
    expect(wrapper.findAll('[data-testid="carpool-edit-concurrency"]')).toHaveLength(2)
    await cells[0].get('[data-testid="carpool-dual-concurrency"]').trigger('click')
    expect(push).toHaveBeenCalledWith({ path: '/admin/dual-carpool', query: { user_id: '101' } })
    expect(wrapper.findAll('[data-testid="carpool-dual-badge"]')).toHaveLength(1)
  })

  it('edits user concurrency for GPT (>=0) and Gemini (>=1) and guards stale modal responses', async () => {
    api.listTerms.mockResolvedValue({
      items: [
        { ...term(1, 101), user_concurrency: 2 },
        { ...term(2, 102), user_concurrency: 4 },
      ],
      total: 2,
      page: 1,
      page_size: 20,
    })
    let rejectFirst!: (reason: unknown) => void
    api.updateUserConcurrency
      .mockReturnValueOnce(new Promise((_resolve, reject) => { rejectFirst = reject }))
      .mockResolvedValueOnce({ user_id: 102, scope_id: 1, concurrency: 0 })

    const wrapper = await mountTermsView()
    const editButtons = wrapper.findAll('[data-testid="carpool-edit-concurrency"]')
    await editButtons[0].trigger('click')
    await wrapper.get('[data-testid="carpool-concurrency-input"]').setValue('5')
    await wrapper.get('[data-testid="carpool-concurrency-form"]').trigger('submit')

    // Switch to second row while first request is still in flight
    await editButtons[1].trigger('click')
    rejectFirst(new Error('stale concurrency failure'))
    await flushPromises()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="carpool-concurrency-form"]').exists()).toBe(true)

    // GPT allows 0 (unlimited)
    await wrapper.get('[data-testid="carpool-concurrency-input"]').setValue('0')
    await wrapper.get('[data-testid="carpool-concurrency-form"]').trigger('submit')
    await flushPromises()
    expect(api.updateUserConcurrency).toHaveBeenLastCalledWith(102, 0)
    expect(showSuccess).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="carpool-concurrency-form"]').exists()).toBe(false)

    // Gemini rejects 0 and accepts >= 1
    geminiAPI.listPlans.mockResolvedValue([plan])
    geminiAPI.listTerms.mockResolvedValue({ items: [{ ...term(12, 201), scope_id: 2, user_concurrency: 2 }], total: 1 })
    const geminiWrapper = mount(CarpoolView, { props: { gemini: true }, global: { stubs } })
    await flushPromises()
    await geminiWrapper.get('[data-testid="carpool-edit-concurrency"]').trigger('click')
    await geminiWrapper.get('[data-testid="carpool-concurrency-input"]').setValue('0')
    expect(geminiWrapper.get('[data-testid="carpool-concurrency-form"] button[type="submit"]').attributes('disabled')).toBeDefined()
    await geminiWrapper.get('[data-testid="carpool-concurrency-form"]').trigger('submit')
    expect(geminiAPI.updateUserConcurrency).not.toHaveBeenCalled()

    await geminiWrapper.get('[data-testid="carpool-concurrency-input"]').setValue('4')
    await geminiWrapper.get('[data-testid="carpool-concurrency-form"]').trigger('submit')
    await flushPromises()
    expect(geminiAPI.updateUserConcurrency).toHaveBeenCalledWith(201, 4)
  })

  it('localizes known reset values while preserving unknown values and administrator text', async () => {
    const reset = zhAdminCarpool.carpool.reset
    const batches: CarpoolResetBatch[] = [
      ['qualified', 'invalid_schedule'],
      ['scheduled', 'cooldown'],
      ['running', 'missed'],
      ['completed', 'execution_boundary_moved'],
      ['cancelled', 'Administrator entered this reason'],
      ['needs_review', null],
      ['future_status', 'future_delay_code'],
    ].map(([status, delayReason], index) => ({
      id: index + 1,
      scope_id: 1,
      status: String(status),
      schedule_revision: 1,
      trigger_kind: index === 3 ? 'official' : 'card',
      effective_at: index === 3 ? '2026-09-08T09:15:30+08:00' : null,
      delay_reason: delayReason,
    }))
    const observations: CarpoolResetObservation[] = ['unknown', 'healthy', 'incomplete', 'error', 'future_health'].map((healthStatus, index) => ({
      upstream_identity_hash: `identity-${index}`,
      baseline_complete: true,
      last_complete_at: null,
      health_status: healthStatus,
      known_credit_count: 1,
      unassigned_credit_count: 0,
    }))
    Object.entries(reset.batchStatus).forEach(([key, value]) => i18nTranslations.set(`admin.carpool.reset.batchStatus.${key}`, value))
    Object.entries(reset.healthStatus).forEach(([key, value]) => i18nTranslations.set(`admin.carpool.reset.healthStatus.${key}`, value))
    Object.entries(reset.delayReason).forEach(([key, value]) => i18nTranslations.set(`admin.carpool.reset.delayReason.${key}`, value))
    Object.entries(reset.triggerKind).forEach(([key, value]) => i18nTranslations.set(`admin.carpool.reset.triggerKind.${key}`, value))
    i18nTranslations.set('admin.carpool.reset.health', reset.health)
    api.listResetBatches.mockResolvedValue({ items: batches, total: batches.length, page: 1, page_size: 20 })
    api.listResetObservations.mockResolvedValue({ items: observations, total: observations.length, page: 1, page_size: 20 })
    const wrapper = mount(CarpoolView, { global: { stubs } })
    await flushPromises()

    await button(wrapper, 'admin.carpool.tabs.resets').trigger('click')
    await flushPromises()

    const text = wrapper.text()
    expect(text).toContain(reset.health)
    Object.values(reset.batchStatus).forEach((label) => expect(text).toContain(label))
    Object.values(reset.healthStatus).forEach((label) => expect(text).toContain(label))
    Object.values(reset.delayReason).forEach((label) => expect(text).toContain(label))
    expect(text).toContain('future_status')
    expect(text).toContain('future_health')
    expect(text).toContain('Administrator entered this reason')
    expect(text).toContain('future_delay_code')
    expect(text).toContain(reset.triggerKind.official)
    expect(text).toContain('09/08/2026, 09:15:30')
  })

  it.each([
    { locale: 'zh', messages: zhAdminCarpool },
    { locale: 'en', messages: enAdminCarpool },
  ])('localizes every ledger event and bucket in $locale while preserving unknown and audit values', async ({ messages }) => {
    const eventLabels = Object.entries(messages.carpool.ledgerEvent)
    const bucketLabels = Object.entries(messages.carpool.bucket)
    const entries: CarpoolLedgerEntry[] = eventLabels.map(([eventType], index) => ({
      id: index + 1,
      user_id: 101,
      term_id: 201,
      cycle_id: 301,
      event_type: eventType,
      bucket: bucketLabels[index % bucketLabels.length][0] as CarpoolLedgerEntry['bucket'],
      delta_usd: '1.00000000',
      event_key: `audit-reference-${index}`,
      api_key_id: null,
      request_id: null,
      reset_batch_id: null,
      boost_slot: null,
      actor_id: 1,
      reverses_ledger_id: null,
      reason: `Administrator reason ${index}`,
      effective_at: '2026-09-06T12:00:00+08:00',
      recorded_at: '2026-09-06T12:00:00+08:00',
    }))
    entries.push({
      ...entries[0],
      id: 99,
      event_type: 'future_event',
      bucket: 'future_bucket' as CarpoolLedgerEntry['bucket'],
      event_key: 'Administrator reference untouched',
      reason: 'Administrator reason untouched',
    })
    eventLabels.forEach(([key, value]) => i18nTranslations.set(`admin.carpool.ledgerEvent.${key}`, value))
    bucketLabels.forEach(([key, value]) => i18nTranslations.set(`admin.carpool.bucket.${key}`, value))
    api.listLedger.mockResolvedValue({ items: entries, total: entries.length, page: 1, page_size: 20 })
    const wrapper = mount(CarpoolView, { global: { stubs } })
    await flushPromises()

    await button(wrapper, 'admin.carpool.tabs.ledger').trigger('click')
    await flushPromises()

    const rows = wrapper.get('tbody').findAll('tr')
    eventLabels.forEach(([, eventLabel], index) => {
      const cells = rows[index].findAll('td')
      expect(cells[2].text()).toBe(eventLabel)
      expect(cells[3].text()).toBe(bucketLabels[index % bucketLabels.length][1])
    })
    const unknownCells = rows[entries.length - 1].findAll('td')
    expect(unknownCells[2].text()).toBe('future_event')
    expect(unknownCells[3].text()).toBe('future_bucket')
    expect(unknownCells[5].text()).toBe('Administrator reference untouched')
    expect(unknownCells[7].text()).toBe('Administrator reason untouched')
  })
})
