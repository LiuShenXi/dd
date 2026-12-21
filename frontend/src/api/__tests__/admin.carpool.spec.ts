import { beforeEach, describe, expect, it, vi } from 'vitest'

const { get, post, put, remove } = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn(), remove: vi.fn() }))

vi.mock('@/api/client', () => ({ apiClient: { get, post, put, delete: remove } }))

import { carpoolAdminAPI, dualCarpoolAdminAPI, geminiCarpoolAdminAPI } from '@/api/admin/carpool'

describe('carpool admin API', () => {
  beforeEach(() => {
    get.mockReset()
    post.mockReset()
    put.mockReset()
    get.mockResolvedValue({ data: { items: [], total: 0, page: 1, page_size: 20 } })
    post.mockResolvedValue({ data: {} })
    put.mockResolvedValue({ data: {} })
  })

  it('scopes Gemini catalogs, lists and official resets to Gemini', async () => {
    await geminiCarpoolAdminAPI.listPlans()
    await geminiCarpoolAdminAPI.listTerms({ page: 1 })
    const grant = { count: 2, reason: 'service credit', expected_total: 5 }
    await geminiCarpoolAdminAPI.grantBoosts(12, grant, 'gemini-boost')
    await geminiCarpoolAdminAPI.executeOfficialReset('gemini-reset')
    expect(get).toHaveBeenCalledWith('/admin/carpool/plans?scope_id=2')
    expect(get).toHaveBeenCalledWith('/admin/carpool/terms?scope_id=2', { params: { page: 1 } })
    expect(post).toHaveBeenCalledWith('/admin/carpool/terms/12/boosts?scope_id=2',
      grant, { headers: { 'Idempotency-Key': 'gemini-boost' } })
    expect(post).toHaveBeenCalledWith('/admin/carpool/reset-batches/official?scope_id=2',
      { scope_id: 2, confirmed: true }, { headers: { 'Idempotency-Key': 'gemini-reset' } })
  })

  it('scopes Dual carpool plans and plan versions to scope_id=3', async () => {
    await dualCarpoolAdminAPI.listPlans()
    expect(get).toHaveBeenCalledWith('/admin/carpool/plans?scope_id=3')

    const input = {
      name: 'Four-seat',
      list_price_cny: '490.00',
      weekly_quota_usd: '350.00000000',
      default_concurrency: 3,
      boost_ratio: '0.10000000',
      boost_count: 2,
      enabled: true
    }
    await dualCarpoolAdminAPI.createPlanVersion(9, input, 'dual-plan-key')
    expect(post).toHaveBeenCalledWith('/admin/carpool/plans/9/versions?scope_id=3', input, {
      headers: { 'Idempotency-Key': 'dual-plan-key' }
    })
  })

  it.each([
    [carpoolAdminAPI, ''],
    [geminiCarpoolAdminAPI, '?scope_id=2'],
    [dualCarpoolAdminAPI, '?scope_id=3']
  ] as const)('scopes tier creation and archival and sends both idempotency keys (case %#)', async (api, query) => {
    const input = {
      name: 'new tier', list_price_cny: '500', weekly_quota_usd: '400', default_concurrency: 3,
      boost_ratio: '0.10000000', boost_count: 2, enabled: true
    }
    post.mockResolvedValueOnce({ data: { plan_id: 32 } })
    remove.mockResolvedValueOnce({ data: { enabled: false } })
    await expect(api.createPlan(input, 'add')).resolves.toEqual({ plan_id: 32 })
    expect(post).toHaveBeenCalledWith(`/admin/carpool/plans${query}`, input, { headers: { 'Idempotency-Key': 'add' } })
    await expect(api.deletePlan(32, 'del')).resolves.toEqual({ enabled: false })
    expect(remove).toHaveBeenLastCalledWith(`/admin/carpool/plans/32${query}`, { headers: { 'Idempotency-Key': 'del' } })
  })

  it('updates user concurrency for GPT, Gemini, and Dual scopes', async () => {
    await carpoolAdminAPI.updateUserConcurrency(42, 0)
    expect(put).toHaveBeenCalledWith('/admin/carpool/users/42/concurrency', { concurrency: 0 })

    await geminiCarpoolAdminAPI.updateUserConcurrency(42, 3)
    expect(put).toHaveBeenCalledWith('/admin/carpool/users/42/concurrency?scope_id=2', { concurrency: 3 })

    await dualCarpoolAdminAPI.updateUserConcurrency(42, 4)
    expect(put).toHaveBeenCalledWith('/admin/carpool/users/42/concurrency?scope_id=3', { concurrency: 4 })
  })

  it('implements dual carpool term lifecycle, preview, and payment contracts', async () => {
    await dualCarpoolAdminAPI.listDualTerms({ page: 2, page_size: 10, user_id: 42, status: 'active' })
    expect(get).toHaveBeenLastCalledWith('/admin/carpool/dual/terms', {
      params: { page: 2, page_size: 10, user_id: 42, status: 'active' }
    })

    const previewReq = { plan_id: 9, renew_from_dual_term_id: 7, starts_at: '2026-10-01T00:00:00Z' }
    await dualCarpoolAdminAPI.previewDualTerm(42, previewReq)
    expect(post).toHaveBeenLastCalledWith('/admin/users/42/carpool/dual/preview', previewReq)

    const openReq = {
      plan_id: 9,
      gpt_group_id: 5,
      gemini_group_id: 6,
      starts_at: null,
      notes: 'dual open',
      payment: null,
    }
    await dualCarpoolAdminAPI.openDualTerm(42, openReq, 'dual-open-key')
    expect(post).toHaveBeenLastCalledWith('/admin/users/42/carpool/dual/terms', openReq, {
      headers: { 'Idempotency-Key': 'dual-open-key' }
    })

    const renewReq = { plan_id: 10, notes: 'dual renew', payment: null }
    await dualCarpoolAdminAPI.renewDualTerm(7, renewReq, 'dual-renew-key')
    expect(post).toHaveBeenLastCalledWith('/admin/carpool/dual/terms/7/renew', renewReq, {
      headers: { 'Idempotency-Key': 'dual-renew-key' }
    })

    await dualCarpoolAdminAPI.terminateDualTerm(7, 'cancel dual', 'dual-term-key')
    expect(post).toHaveBeenLastCalledWith(
      '/admin/carpool/dual/terms/7/terminate',
      { reason: 'cancel dual', effective_at: null },
      { headers: { 'Idempotency-Key': 'dual-term-key' } }
    )

    await dualCarpoolAdminAPI.listDualPayments(7, { page: 1, page_size: 50 })
    expect(get).toHaveBeenLastCalledWith('/admin/carpool/dual/terms/7/payments', {
      params: { page: 1, page_size: 50 }
    })

    const payment = {
      amount_cny: '490.00',
      payment_kind: 'payment' as const,
      paid_at: '2026-09-06T12:00:00+08:00',
      channel: 'manual',
      external_order_no: 'ORD-1',
      notes: 'paid',
    }
    await dualCarpoolAdminAPI.addDualPayment(7, payment, 'dual-pay-key')
    expect(post).toHaveBeenLastCalledWith('/admin/carpool/dual/terms/7/payments', payment, {
      headers: { 'Idempotency-Key': 'dual-pay-key' }
    })
  })

  it('uses field-specific list filters without rewriting them', async () => {
    await carpoolAdminAPI.listTerms({ page: 2, page_size: 25, user_id: 7, plan_id: 3, status: 'active', starts_from: 'from', starts_to: 'to' })
    expect(get).toHaveBeenLastCalledWith('/admin/carpool/terms', { params: { page: 2, page_size: 25, user_id: 7, plan_id: 3, status: 'active', starts_from: 'from', starts_to: 'to' } })

    await carpoolAdminAPI.listCycles({ user_id: 7, term_id: 9, cycle_no: 2, state: 'active', starts_from: 'from', starts_to: 'to' })
    expect(get).toHaveBeenLastCalledWith('/admin/carpool/cycles', { params: { user_id: 7, term_id: 9, cycle_no: 2, state: 'active', starts_from: 'from', starts_to: 'to' } })

    await carpoolAdminAPI.listLedger({ user_id: 7, term_id: 9, cycle_id: 11, event_type: 'manual_adjustment', bucket: 'manual' })
    expect(get).toHaveBeenLastCalledWith('/admin/carpool/ledger', { params: { user_id: 7, term_id: 9, cycle_id: 11, event_type: 'manual_adjustment', bucket: 'manual' } })
  })

  it('sends exact term lifecycle bodies with the caller-owned idempotency key', async () => {
    const takeover = {
      current_base_balance_usd: '10.00000000',
      current_boost_balance_usd: '2.00000000',
      current_manual_balance_usd: '3.00000000',
      boost_used: 1,
      history_complete: true,
      historical_used_usd: '4.00000000',
      statistics_since: '2026-09-01T00:00:00+08:00',
      next_natural_reset_at: '2026-09-08T00:00:00+08:00',
    }
    const opening = { plan_id: 3, group_id: 8, starts_at: null, mode: 'takeover' as const, takeover, notes: null, payment: null }

    await carpoolAdminAPI.previewTerm(7, { plan_id: 3, starts_at: null, mode: 'takeover', takeover })
    expect(post).toHaveBeenLastCalledWith('/admin/users/7/carpool/preview', { plan_id: 3, starts_at: null, mode: 'takeover', takeover })

    await carpoolAdminAPI.openTerm(7, opening, 'open-key')
    expect(post).toHaveBeenLastCalledWith('/admin/users/7/carpool/terms', opening, { headers: { 'Idempotency-Key': 'open-key' } })
    expect(opening).not.toHaveProperty('scope_id')

    const renewal = { plan_id: 4, notes: 'renewal', payment: null }
    await carpoolAdminAPI.renewTerm(9, renewal, 'renew-key')
    expect(post).toHaveBeenLastCalledWith('/admin/carpool/terms/9/renew', renewal, { headers: { 'Idempotency-Key': 'renew-key' } })

    const grant = { count: 2, reason: 'service credit', expected_total: 5 }
    await carpoolAdminAPI.grantBoosts(9, grant, 'boost-grant-key')
    expect(post).toHaveBeenLastCalledWith('/admin/carpool/terms/9/boosts', grant, { headers: { 'Idempotency-Key': 'boost-grant-key' } })

    await carpoolAdminAPI.terminateTerm(9, 'operator request', 'terminate-key')
    expect(post).toHaveBeenLastCalledWith('/admin/carpool/terms/9/terminate', { reason: 'operator request', effective_at: null }, { headers: { 'Idempotency-Key': 'terminate-key' } })
  })

  it('keeps CNY payments and USD adjustments on separate contracts', async () => {
    const payment = { amount_cny: '330.00', payment_kind: 'refund' as const, paid_at: '2026-09-06T12:00:00+08:00', channel: 'manual', external_order_no: null, notes: null }
    await carpoolAdminAPI.addPayment(9, payment, 'payment-key')
    expect(post).toHaveBeenLastCalledWith('/admin/carpool/terms/9/payments', payment, { headers: { 'Idempotency-Key': 'payment-key' } })

    const adjustment = { bucket: 'manual' as const, delta_usd: '-5.00000000', reason: 'correction', reverses_ledger_id: 18 }
    await carpoolAdminAPI.adjustCycle(11, adjustment, 'adjust-key')
    expect(post).toHaveBeenLastCalledWith('/admin/carpool/cycles/11/adjustments', adjustment, { headers: { 'Idempotency-Key': 'adjust-key' } })
  })

  it('lists and explicitly reconciles sanitized billing exceptions', async () => {
    await carpoolAdminAPI.listBillingExceptions({ page: 1, page_size: 20, user_id: 7, status: 'reconcile_required' })
    expect(get).toHaveBeenLastCalledWith('/admin/carpool/billing-exceptions', { params: { page: 1, page_size: 20, user_id: 7, status: 'reconcile_required' } })

    const resolution = { confirmed: true as const, resolution: 'actual_cost' as const, actual_cost_usd: '1.25000000', reason: 'verified accounting correction' }
    await carpoolAdminAPI.reconcileBillingException(22, resolution, 'reconcile-key')
    expect(post).toHaveBeenLastCalledWith('/admin/carpool/billing-exceptions/22/reconcile', resolution, { headers: { 'Idempotency-Key': 'reconcile-key' } })
  })

  it('implements the reset registration, schedule, due execution, and read-only scan contracts', async () => {
    get.mockResolvedValue({ data: { items: [], total: 0, page: 1, page_size: 20 } })
    await carpoolAdminAPI.listResetBatches({ page: 1, page_size: 20, scope_id: 1, status: 'scheduled' })
    expect(get).toHaveBeenLastCalledWith('/admin/carpool/reset-batches', { params: { page: 1, page_size: 20, scope_id: 1, status: 'scheduled' } })

    const qualification = { scope_id: 1 as const, confirmed: true as const, source_event_key: 'synthetic-event', reason: 'documented evidence' }
    await carpoolAdminAPI.registerResetQualification(qualification, 'register-key')
    expect(post).toHaveBeenLastCalledWith('/admin/carpool/reset-batches', qualification, { headers: { 'Idempotency-Key': 'register-key' } })

    await carpoolAdminAPI.executeOfficialReset('official-key')
    expect(post).toHaveBeenLastCalledWith('/admin/carpool/reset-batches/official', { scope_id: 1, confirmed: true }, { headers: { 'Idempotency-Key': 'official-key' } })

    await carpoolAdminAPI.scheduleResetBatch(12, 'reviewed', 'schedule-key')
    expect(post).toHaveBeenLastCalledWith('/admin/carpool/reset-batches/12/schedule', { reason: 'reviewed' }, { headers: { 'Idempotency-Key': 'schedule-key' } })

    await carpoolAdminAPI.executeResetBatch(12, 'execute-key')
    expect(post).toHaveBeenLastCalledWith('/admin/carpool/reset-batches/12/execute', {}, { headers: { 'Idempotency-Key': 'execute-key' } })

    await carpoolAdminAPI.scanResetObservations('scan-key')
    expect(post).toHaveBeenLastCalledWith('/admin/carpool/reset-observations/scan', {}, { headers: { 'Idempotency-Key': 'scan-key' } })
  })

  it('creates immutable plan versions with the exact public body', async () => {
    const input = { name: 'Four-seat', list_price_cny: '330.00', weekly_quota_usd: '550.00000000', boost_ratio: '0.10000000', boost_count: 3, enabled: true }
    await carpoolAdminAPI.createPlanVersion(3, input, 'plan-key')
    expect(post).toHaveBeenLastCalledWith('/admin/carpool/plans/3/versions', input, { headers: { 'Idempotency-Key': 'plan-key' } })
  })

  it('normalizes nullable empty-list payloads at the API boundary', async () => {
    get.mockResolvedValue({ data: { items: null, total: 0, page: 1, page_size: 20 } })
    const responses = await Promise.all([
      carpoolAdminAPI.listTerms(), carpoolAdminAPI.listCycles(), carpoolAdminAPI.listLedger(),
      carpoolAdminAPI.listBillingExceptions(), carpoolAdminAPI.listPayments(9),
      carpoolAdminAPI.listResetBatches(), carpoolAdminAPI.listResetObservations(),
      dualCarpoolAdminAPI.listDualTerms(), dualCarpoolAdminAPI.listDualPayments(7),
    ])
    expect(responses.every((response) => Array.isArray(response.items) && response.items.length === 0)).toBe(true)

    get.mockResolvedValueOnce({ data: null })
    await expect(carpoolAdminAPI.listPlans()).resolves.toEqual([])
  })
})
