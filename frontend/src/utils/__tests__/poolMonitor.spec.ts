import { describe, expect, it } from 'vitest'
import type { PoolSubscription, ProcurementAccount, ProcurementSnapshot, StockOverrides } from '@/types/procurement'
import { monitorPool } from '@/utils/poolMonitor'
import { resolveSettings, type Overrides } from '@/utils/procurementInputs'
import { inventory } from '@/utils/procurementStock'

const now = '2026-12-29T12:30:00+08:00'
const after = (hours: number) => new Date(Date.parse(now) + hours * 3600000).toISOString()

function upstream(patch: Partial<ProcurementAccount> = {}): ProcurementAccount {
  return {
    id: 71, group_ids: [1], kind: '20x', plan: 'pro', available: true, reason: '', concurrency: 2,
    weekly_quota: 4000, remaining_weekly: 1000, weekly_reset_at: null, used_weekly_percent: 75,
    remaining_5h: null, used_5h_percent: null, reset_5h_at: null, observed_at: now,
    created_at: after(-240), first_used_at: after(-235), last_used_at: after(-1), expires_at: after(336),
    ...patch
  }
}

// Each member has their own term, consumes a constant amount and needs one
// slot. This isolates physical account limits from the shape of the forecast.
function snapshot(accounts = [upstream()], groups = [1], hourly = 1): ProcurementSnapshot {
  const subscriptions: PoolSubscription[] = groups.map((group_id, i) => ({
    member: i + 1, group_id, plan_id: i + 1, code: 'three_seat', name: '三人车', dual: false,
    price_cny: 400, duration_days: 28, cycle_days: 7, weekly_quota: 2000, boost_count: 2, boost_ratio: 0.1,
    starts_at: after(-168), expires_at: after(504), next_reset_at: after(168),
    remaining: 2000, boost_remaining: 0, usage_24h: 24 * hourly, usage_7d: 168 * hourly,
    observed_hours: 168, history_complete: true
  }))
  return {
    as_of: now, group_id: 0, accounts, subscriptions, active_users: groups.length,
    price_cny: 400, weekly_quota: 2000, boost_ratio: 0.1, boost_count: 2,
    sample_start: after(-672), sample_end: now, sample_days: 7, sample_users: groups.length,
    person_days: 7 * groups.length, requests: 168, history_complete: false, hours: [],
    peak_5h: 5 * hourly, peak_24h: 24 * hourly,
    usage_24h: groups.length * 24 * hourly, usage_7d: groups.length * 168 * hourly,
    recent_hours: Array.from({ length: 168 }, () => ({ demand: groups.length * hourly, concurrency: groups.length }))
  }
}

function analyze(data: ProcurementSnapshot, edits: StockOverrides = {}, manual: Overrides = {}, horizon: 5 | 24 = 5) {
  const input = resolveSettings(data, manual, {}, 'recent', true, 7).input(horizon)
  const held = inventory(data, input, manual, {}, edits)
  return monitorPool(data, held, input, edits)
}

describe('pool coverage and risk thresholds', () => {
  it('reports cumulative 24h and seven-day coverage and applies the account multiplier once', () => {
    const result = analyze(snapshot(), {}, { multiplier: 2 })!
    expect(result).toMatchObject({ risk: 'ok', count: 1, slots: 2, balance: 1000, runway: 500 })
    expect(result.base.trend).toHaveLength(7)
    expect(result.base.trend[0]).toMatchObject({ need: 48, gap: 0, balance: 952 })
    expect(result.base.trend[6]).toMatchObject({ need: 336, gap: 0, balance: 664 })
    expect(result.stress.need).toBeCloseTo(403.2)
  })

  it.each([
    { balance: 12, first: 12, risk: 'critical', gap: 156 },
    { balance: 24, first: 24, risk: 'short', gap: 144 },
    { balance: 167, first: 167, risk: 'short', gap: 1 }
  ])('distinguishes a first gap at hour $first from an immediate failure', ({ balance, first, risk, gap }) => {
    const result = analyze(snapshot([upstream({ remaining_weekly: balance })]))!
    expect(result).toMatchObject({ first, risk, base: { gap } })
  })

  it('isolates stress-only gaps from the baseline and confidence', () => {
    const result = analyze(snapshot([upstream({ remaining_weekly: 180 })]))!
    expect(result.risk).toBe('ok')
    expect(result.base.gap).toBe(0)
    expect(result.stress.gap).toBeCloseTo(21.6)
  })

  it('reserves the higher hourly external burn without subtracting past usage from current balance', () => {
    const data = snapshot([upstream({ remaining_weekly: 300, other_cost_24h: 24, other_cost_7d: 336 })])
    const result = analyze(data)!
    expect(result).toMatchObject({ balance: 300, first: 100, runway: 100, base: { gap: 68, other: 200 } })
    expect(result.base.trend[0]).toMatchObject({ need: 24, other: 48, balance: 228 })
  })
})

describe('pool routing and timed limits', () => {
  it('detects starvation in one group despite spare capacity in another', () => {
    const result = analyze(snapshot([upstream()], [1, 2]))!
    expect(result.balance).toBeGreaterThan(result.base.need)
    expect(result.base.groups).toContainEqual({ id: 1, gap: 0, busy: 0, need: 168 })
    expect(result.base.groups).toContainEqual({ id: 2, gap: 168, busy: 1, need: 168 })
    expect(result.risk).toBe('critical')
  })

  it('shares both balance and concurrent slots exactly once across two groups', () => {
    const account = upstream({ group_ids: [1, 2], shared: true, concurrency: 1, remaining_weekly: 200 })
    const result = analyze(snapshot([account], [1, 2]))!
    expect(result).toMatchObject({ count: 1, balance: 200, slots: 1, shared: 1, first: 0, risk: 'critical' })
    expect(result.base.trend[0].slotGap).toBe(1)
    // After hour 100, the exhausted account can no longer serve either group.
    expect(result.base).toMatchObject({ need: 336, gap: 136, peakSlots: 2, slotGap: 2, first: 100, firstBusy: 0 })
  })

  it('keeps a shared account free when a dedicated account can serve the first group', () => {
    const shared = upstream({ group_ids: [1, 2], shared: true, concurrency: 1 })
    const result = analyze(snapshot([shared, upstream({ id: 72, concurrency: 1 })], [1, 2]))!
    expect(result).toMatchObject({ shared: 1, risk: 'ok', base: { gap: 0, slotGap: 0 } })
  })

  it('restores weekly capacity at the next whole hour and stops counting supply at expiry', () => {
    const data = snapshot([upstream({ remaining_weekly: 1, weekly_reset_at: after(2.5), expires_at: after(6) })])
    for (const horizon of [5, 24] as const) {
      const result = analyze(data, {}, {}, horizon)!
      // Hours 0 and 3–5 are served. Changing the buying reserve must not change live coverage.
      expect(result).toMatchObject({ resets: 1, expiring: 1, first: 1, base: { gap: 164 } })
      expect(result.base.trend[0]).toMatchObject({ gap: 20, balance: 0 })
    }
    data.accounts[0].weekly_reset_at = after(6)
    expect(analyze(data)).toMatchObject({ resets: 0, base: { gap: 167 } })
  })

  it('limits Plus to 30 per rolling five hours even with ample weekly credit', () => {
    const plus = upstream({ kind: 'plus', plan: 'plus', used_5h_percent: 0, remaining_weekly: 2000 })
    const result = analyze(snapshot([plus], [1], 10), {}, { plusDays: 7 })!
    expect(result).toMatchObject({ first: 3, risk: 'critical', base: { need: 1680, gap: 660 } })
    expect(result.base.trend[0]).toMatchObject({ need: 240, gap: 90 })
    plus.used_5h_percent = 90
    plus.reset_5h_at = after(2)
    expect(analyze(snapshot([plus], [1], 10))?.first).toBe(0)
  })

  it('replaces a class once and never transfers live reset times to manual stock', () => {
    const data = snapshot([upstream({ weekly_reset_at: after(1) })])
    const edits = { max: { count: 2, balance: 50, days: 10, concurrency: 4 } }
    expect(analyze(data, edits)).toMatchObject({ edited: true, count: 2, balance: 50, slots: 4, resets: 0, first: 50 })
  })
})

describe('pool data quality', () => {
  it('withholds the forecast for missing windows, missing roster, invalid multiplier or inconsistent manual stock', () => {
    const data = snapshot()
    expect(analyze({ ...data, usage_24h: undefined })).toBeNull()
    expect(analyze({ ...data, usage_7d: undefined })).toBeNull()
    expect(analyze({ ...data, recent_hours: data.recent_hours?.slice(1) })).toBeNull()
    expect(analyze({ ...data, subscriptions: undefined })).toBeNull()
    expect(analyze(data, {}, { multiplier: 0 })).toBeNull()
    expect(analyze(data, { max: { count: 0, balance: 20 } })).toBeNull()
  })

  it('distinguishes an empty roster, missing account data and a known empty pool', () => {
    expect(analyze(snapshot([], []))?.risk).toBe('idle')
    expect(analyze(snapshot([]))?.risk).toBe('critical')
    expect(analyze({ ...snapshot(), subscriptions: [] })?.risk).toBe('unknown')
    const missing = upstream({ weekly_quota: null, remaining_weekly: null, used_weekly_percent: null })
    expect(analyze(snapshot([missing]))).toMatchObject({ risk: 'unknown', uncertain: 1, balance: 0 })
    expect(analyze(snapshot([upstream({ observed_at: after(-25) })]))).toMatchObject({ risk: 'ok', confidence: 'limited', stale: 1 })
  })
})

describe('time-aware inventory', () => {
  it('keeps 5h-limited Plus weekly credit but withholds both current slots and usable credit', () => {
    const plus = upstream({ available: false, reason: 'quota_5h', kind: 'plus', weekly_quota: 160,
      remaining_weekly: 120, reset_5h_at: after(2.5), used_5h_percent: 100 })
    const result = analyze(snapshot([plus]))!
    expect(result).toMatchObject({ balance: 120, count: 0, slots: 0, immediate: 0, blocked: 1,
      recover5: { amount: 30, count: 1 }, recover24: { amount: 30, count: 1 }, first: 0 })
    expect(result.base.trend[0]).toMatchObject({ need: 24, gap: 3, balance: 99 })
    plus.remaining_weekly = 12
    expect(analyze(snapshot([plus]))?.recover5.amount).toBe(12)
    // Two pending windows unlock the same account only once.
    plus.weekly_reset_at = after(6)
    expect(analyze(snapshot([plus]))?.recover24).toEqual({ count: 1, amount: 30 })
  })

  it('honors the latest recovery gate and never reactivates a permanent or unconfirmed hold', () => {
    const held = upstream({ available: false, reason: 'quota_7d', weekly_quota: 2000,
      remaining_weekly: 0, weekly_reset_at: after(2), recover_at: after(6) })
    const result = analyze(snapshot([held]))!
    expect(result).toMatchObject({ slots: 0, immediate: 0, recover5: { amount: 0, count: 0 },
      recover24: { amount: 2000, count: 1 }, base: { gap: 6 } })
    expect(analyze(snapshot([{ ...held, expires_at: after(6) }]))).toMatchObject({
      recover24: { count: 0 }, base: { gap: 168 }
    })
    expect(analyze(snapshot([{ ...held, reason: 'paused' }]))?.base.gap).toBe(168)
    expect(analyze(snapshot([{ ...held, recover_at: null }]))).toMatchObject({
      uncertain: 1, risk: 'unknown', recover24: { amount: 0 }
    })
  })

  it('deducts usage since a past reset from the configured caps and labels the estimate', () => {
    const a = upstream({ kind: 'plus', used_5h_percent: 100, used_weekly_percent: 100, estimated_5h: true,
      estimated_weekly: true, cost_5h: 8, weekly_cost: 70, remaining_weekly: null, weekly_quota: null })
    const result = analyze(snapshot([a]), {}, { plusQuota: 160 })!
    expect(result).toMatchObject({ immediate: 22, balance: 90, estimated: 1, confidence: 'limited' })
    expect(analyze(snapshot([a]), {}, { plusQuota: 60 })).toMatchObject({ immediate: 0, balance: 0 })
  })

  it('accepts an absolute manual release only for unresolved temporary holds', () => {
    const plus = upstream({ kind: 'plus', available: false, reason: 'quota_5h', recover_at: null,
      used_5h_percent: 100, reset_5h_at: null, weekly_quota: 160, remaining_weekly: 130 })
    function inspect(account: ProcurementAccount, hours: number) {
      const data = snapshot([account])
      const choices = { [account.id]: { recoverAt: after(hours) } }
      const input = resolveSettings(data, {}, choices, 'recent', true, 7).input(5)
      const stock = inventory(data, input, {}, choices, {})
      expect(stock.stock.plus.count).toBe(0)
      return monitorPool(data, stock, input, {})!
    }
    const manual = inspect(plus, 2.5)
    expect(manual).toMatchObject({ immediate: 0, confidence: 'limited', recover5: { amount: 30 } })
    expect(manual.base.trend[0].gap).toBe(3)
    expect(inspect(plus, -1).risk).toBe('unknown')
    expect(inspect({ ...plus, reason: 'inactive' }, 1).recover24.count).toBe(0)
    expect(inspect({ ...plus, recover_at: after(7) }, 1).recover5.count).toBe(0)
  })

  it('projects a known future reset even when the current weekly balance is unreadable', () => {
    const unread = upstream({ remaining_weekly: null, used_weekly_percent: null, weekly_reset_at: after(4) })
    expect(analyze(snapshot([unread]))).toMatchObject({ uncertain: 1, immediate: 0, confidence: 'limited',
      recover5: { amount: 4000 }, base: { gap: 4 } })
  })

  it('retains the short remaining lifetime of existing budget accounts across hold release', () => {
    const held = upstream({ kind: '10x', available: false, reason: 'cooldown', recover_at: after(3) })
    const result = analyze(snapshot([held]), {}, { cheapDays: 2 })!
    expect(result).toMatchObject({ recover5: { amount: 1000 }, base: { gap: 168 - 45 }, provisional: 1 })
    expect(result.base.trend[1].balance).toBe(0)
  })

  it('uses a configurable surge without modifying the live baseline', () => {
    const data = snapshot([upstream({ remaining_weekly: 200 })])
    const input = resolveSettings(data, {}, {}, 'recent', true, 7).input(5)
    const stock = inventory(data, input, {}, {}, {})
    const report = monitorPool(data, stock, input, {}, { stressPct: 50 })!
    expect(report.base.gap).toBe(0)
    expect(report.stress.gap).toBeCloseTo(52)
    expect(report.stress.peakSlots).toBeCloseTo(report.base.peakSlots * 1.5)
  })
})
