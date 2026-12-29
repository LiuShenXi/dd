import { describe, expect, it } from 'vitest'
import type { AccountChoices, ProcurementAccount, ProcurementSnapshot, StockOverrides } from '@/types/procurement'
import { calculateProcurement } from '@/utils/procurement'
import { resolveSettings, type Overrides } from '@/utils/procurementInputs'
import { inventory, purchases } from '@/utils/procurementStock'

const now = '2026-09-15T08:00:00+08:00'
const after = (hours: number) => new Date(Date.parse(now) + hours * 3600000).toISOString()

function account(id: number, patch: Partial<ProcurementAccount> = {}): ProcurementAccount {
  return {
    id, kind: '20x', plan: 'pro', available: true, reason: '', concurrency: 8,
    weekly_quota: 4000, remaining_weekly: 2000, used_weekly_percent: 50,
    remaining_5h: null, used_5h_percent: null, reset_5h_at: null, weekly_reset_at: after(48),
    created_at: after(-144), first_used_at: after(-72), last_used_at: after(-1),
    observed_at: now, expires_at: after(144), ...patch
  }
}

function snapshot(...accounts: ProcurementAccount[]): ProcurementSnapshot {
  return {
    as_of: now, group_id: 1, accounts, active_users: 10, price_cny: 320, weekly_quota: 450,
    boost_count: 3, boost_ratio: 0.1, sample_start: after(-672), sample_end: now, sample_days: 28,
    sample_users: 10, person_days: 280, requests: 42, history_complete: true, peak_5h: 15, peak_24h: 72,
    hours: Array.from({ length: 672 }, (_, i) => ({ demand: i < 168 ? 3 : 1, concurrency: 0.1 }))
  }
}

describe('procurement settings', () => {
  it('follows the current plan and the median of available accounts in each assigned tier', () => {
    const data = snapshot(
      account(1, { weekly_quota: 3600 }), account(2), account(3, { available: false, weekly_quota: 500 }),
      account(4, { weekly_quota: 1 }), account(5, { kind: '10x', weekly_quota: 2670 })
    )
    const choices: AccountChoices = { 4: { offer: 'skip' }, 5: { offer: 'cheap' } }
    const auto = resolveSettings(data, {}, choices, 'history', true)
    expect(auto.invalid).toEqual([])
    expect(auto.api).toMatchObject({ users: 10, priceCny: 320, weekly: 450, maxQuota: 3800, cheapQuota: 2670 })
    expect(auto.input(5)).toMatchObject({ standardQuota: 1008, reservePerUser: 17 })
    expect(auto.input(24).reservePerUser).toBe(80)
    const edited = resolveSettings(data, {
      maxQuota: 3900, passRate: 0, fixed20_5: 0, reserve5: 0, discount: 0
    }, choices, 'peakWeek', true)
    expect(edited.input(5)).toMatchObject({
      maxQuota: 3900, passRate: 0, fixed20: 0, reservePerUser: 0, discount: 0, standardQuota: 2016
    })
    expect(edited.input(24).fixed20).toBeUndefined()
    expect(resolveSettings(data, {}, choices, 'standard', false).values.usage).toBeCloseTo(1935)
  })

  it('requires missing demand to be supplied when history is incomplete or the API is unavailable', () => {
    const data = { ...snapshot(), history_complete: false }
    const incomplete = resolveSettings(data, {}, {}, 'history', true)
    expect(incomplete.invalid).toEqual(expect.arrayContaining(['usage', 'peak5h', 'peak24h', 'peakConcurrency']))
    expect(resolveSettings(undefined, {}, {}, 'manual', false).invalid).toContain('users')
    const offline = resolveSettings(undefined, {
      users: 20, usage: 800, peak5h: 40, peak24h: 100, peakConcurrency: 0.3
    }, {}, 'manual', true)
    expect(offline.invalid).toEqual([])
    expect(offline.input(24)).toMatchObject({ users: 20, standardQuota: 800, reservePerUser: 110 })
  })
})

describe('procurement inventory', () => {
  it('uses unconfirmed 10x for daily traffic only, without guessing CPA capacity or reviving inactive accounts', () => {
    const data = snapshot(
      account(1, { kind: '10x' }), account(2, { kind: 'cpa' }), account(3, { kind: 'unknown' }),
      account(4, { available: false, reason: 'quota_7d' }), account(5, { kind: 'plus' }), account(6)
    )
    const input = resolveSettings(data, {}, {}, 'history', true).input(5)
    const held = inventory(data, input, {}, { 4: { offer: 'regular' }, 6: { offer: 'skip' } }, {})
    expect(held.accounts.map(a => a.status)).toEqual(['ready', 'classify', 'classify', 'quota_7d', 'ready', 'skip'])
    expect(held.missing).toBe(2)
    expect(held.stock.cheap).toMatchObject({ count: 1, days: 2 })
    expect(held.accounts[0].provisional).toBe(true)
    expect(held.stock.regular.count + held.stock.max.count).toBe(0)
    expect(held.stock.plus.count).toBe(1)
  })

  it('uses the snapshot clock and requires enough lifetime for each horizon, even with recent activity', () => {
    const data = snapshot(account(1, { expires_at: after(5) }), account(2, { expires_at: after(24) }),
      account(3, { expires_at: null }), account(4, { expires_at: after(1), kind: '10x' }))
    const settings = resolveSettings(data, {}, {}, 'history', true)
    for (const horizon of [5, 24] as const) {
      const stock = inventory(data, settings.input(horizon), {}, { 4: { offer: 'cheap' } }, {})
      expect(stock.stock.max.count).toBe(horizon === 5 ? 2 : 1)
      expect(stock.accounts[2].status).toBe('missing')
      expect(stock.cheap).toEqual([{ count: 1, remaining: 2000, hoursLeft: 1 }])
    }
  })

  it('uses exact balances before percentage estimates and gives individual overrides priority', () => {
    const data = snapshot(account(1, { remaining_weekly: 1234 }), account(2, { remaining_weekly: null }),
      account(3, { remaining_weekly: null, used_weekly_percent: null }))
    const settings = resolveSettings(data, {}, {}, 'history', true)
    const auto = inventory(data, settings.input(5), {}, {}, {})
    expect(auto.stock.max).toMatchObject({ balance: 3234, count: 2 })
    expect(auto.missing).toBe(1)
    const manual = { maxQuota: 3000 }
    const input = resolveSettings(data, manual, {}, 'history', true).input(5)
    const edited = inventory(data, input, manual, { 2: { remaining: 0 }, 3: { remaining: 350, days: 2 } }, {})
    expect(edited.stock.max).toEqual({ count: 2, balance: 1850, days: 2, concurrency: 16 })
    expect(edited.accounts[1].status).toBe('short')
    expect(inventory(data, input, manual, { 1: { remaining: NaN } }, {}).stock.max.balance).toBe(1500)
  })

  it('applies explicit zero to a group, preserves untouched properties and restores automatic readings on clear', () => {
    const data = snapshot(account(1))
    const input = resolveSettings(data, {}, {}, 'history', true).input(5)
    const read = (edits: StockOverrides) => inventory(data, input, {}, {}, edits).stock.max
    expect(read({ max: { count: 0 } }).count).toBe(0)
    expect(read({ max: { balance: 0 } }).balance).toBe(0)
    expect(read({ max: { days: 0 } }).count).toBe(0)
    expect(read({ max: { balance: 500 } })).toEqual({ count: 1, balance: 500, concurrency: 8, days: 6 })
    expect(read({ max: { balance: undefined } }).balance).toBe(2000)
  })
})

// Ten riders consume 10 units per hour in total. One verified cheap account
// covers the first day unless live stock can serve every one of its 24 hours.
function order(manual: Overrides, edits: StockOverrides, data = snapshot(), choices: AccountChoices = {}) {
  const input = resolveSettings(data, { usage: 672, reserve5: 280, ...manual }, choices, 'manual', false).input(5)
  return purchases(input, calculateProcurement(input), inventory(data, input, manual, choices, edits))
}

describe('procurement purchase gaps', () => {
  it('buys five more of seven required 10x accounts, charges both inspections and excludes Plus from reserve', () => {
    const result = order({ fixed20_5: 0, reserve5: 1960, inspectionCost: 4 }, {
      regular: { count: 2 }, plus: { count: 50 }
    })
    expect(result).toMatchObject({
      buy10: 5, buy20: 0, current: 5600, firstWeekQuota: 19600, cash: 2800,
      good: 1, paid: 2, firstDayCash: 2868
    })
  })

  it('uses existing 20x accounts against a 10x reserve and enforces a manual 20x floor', () => {
    // Reserve 6600 plus 1680 weekly demand fits into three full 10x accounts.
    expect(order({ reserve5: 660 }, {})).toMatchObject({ buy10: 3, buy20: 0 })
    expect(order({ reserve5: 660 }, { max: { count: 2 } })).toMatchObject({ buy10: 1, buy20: 0, current: 8000 })
    expect(order({ fixed20_5: 1 }, { regular: { count: 3 } })).toMatchObject({ buy20: 1 })
  })

  it('covers depleted balances and concurrency shortfalls even when the count looks sufficient', () => {
    const low = { regular: { count: 2, balance: 1000 } }
    expect(order({ fixed20_5: 0, reserve5: 560 }, low)).toMatchObject({ buy10: 2, current: 1000 })
    expect(order({ fixed20_5: 0, passRate: 0 }, low)).toMatchObject({ buy10: 2, paid: 0 })
    expect(order({ fixed20_5: 0, peakConcurrency: 1.6 }, { regular: { count: 2, concurrency: 4 } }))
      .toMatchObject({ buy10: 2, slots: 4 })
  })

  it('spends the earlier-expiring cheap stock first and buys only if a later wave runs short', () => {
    const data = snapshot(account(1, { kind: '10x', remaining_weekly: 220, expires_at: after(24) }),
      account(2, { kind: '10x', remaining_weekly: 20, expires_at: after(2) }))
    const choices: AccountChoices = { 1: { offer: 'cheap' }, 2: { offer: 'cheap' } }
    const edits = { regular: { count: 1 } }
    expect(order({ fixed20_5: 0 }, edits, data, choices)).toMatchObject({ paid: 0, firstDayCash: 0 })
    choices[1].days = 23 / 24
    expect(order({ fixed20_5: 0 }, edits, data, choices)).toMatchObject({ good: 1, paid: 2, firstDayCash: 60 })
  })

  it('does not round an exact acceptance budget up by a whole account', () => {
    // 5700/day with 100 units per verified account and a 57% pass rate.
    const result = order({ fixed20_5: 0, usage: 15960, cheapQuota: 100, passRate: 57 }, { regular: { count: 1 } })
    expect(result).toMatchObject({ good: 57, paid: 100, firstDayCash: 3000 })
  })

  it('uses per-account weekly quotas, slots and balances independently of the new account quote', () => {
    const data = snapshot(account(5, { kind: '10x', used_weekly_percent: 25 }))
    const settings = resolveSettings(data, { regularQuota: 2800 }, {}, 'history', true)
    const held = inventory(data, settings.input(5), {}, { 5: { offer: 'regular', quota: 2000, slots: 3 } }, {})
    expect(held.capacity.regular).toBe(2000)
    expect(held.stock.regular).toMatchObject({ count: 1, balance: 1500, concurrency: 3 })
  })

  it('buys extra budget accounts for missing live slots even when an existing balance is large', () => {
    const input = resolveSettings(snapshot(), {
      fixed20_5: 0, usage: 672, reserve5: 280, peakConcurrency: 0.8
    }, {}, 'manual', true).input(5)
    const run = (concurrency: number) => purchases(input, calculateProcurement(input), inventory(undefined, input, {}, {}, {
      regular: { count: 1 }, cheap: { count: 1, concurrency }
    }))
    expect(run(8)?.paid).toBe(0)
    expect(run(2)?.paid).toBe(2)
  })

  it('withholds the order on inconsistent manual inventory', () => {
    for (const regular of [{ count: 0, balance: 1 }, { count: 1.5 }, { count: 1, concurrency: 0 }, { days: -1 }]) {
      expect(order({}, { regular })).toBeNull()
    }
  })
})

describe('observed post-acceptance life', () => {
  function samples() {
    const data = snapshot(account(90, { created_at: after(-24), kind: '10x', expires_at: after(29 * 24) }))
    data.lifecycle = [2, 3, 4, 6, 8, 9].map((days, i) => ({
      id: i + 1, kind: '10x', created_at: after(-240), first_used_at: after(-238), last_used_at: after(-235),
      ended_at: after(-240 + 24 * days), failed: i < 4
    }))
    return data
  }

  it('learns a conditional median, excludes unserved accounts and caps every override at real expiry', () => {
    const data = samples()
    data.lifecycle!.push({ ...data.lifecycle![0], id: 20, first_used_at: null })
    const settings = resolveSettings(data, {}, {}, 'history', true)
    const held = inventory(data, settings.input(5), {}, {}, {})
    expect(held.survival).toEqual([{ offer: 'cheap', channel: '', failed: 4, censored: 2, median: 4 }])
    expect(settings.input(5).cheapDays).toBe(4)
    expect(held.stock.cheap.days).toBe(3)
    expect(inventory(data, settings.input(5), { cheapDays: 2.5 }, {}, {}).stock.cheap.days).toBe(2.5)
    expect(inventory(data, settings.input(5), {}, { 90: { days: 60 } }, {}).stock.cheap.days).toBe(29)
  })

  it('uses the channel curve when available, falling back to the pooled curve for sparse channels', () => {
    const data = samples()
    const choices: AccountChoices = { 90: { channel: 'B' } }
    for (let i = 0; i < 6; i++) {
      data.lifecycle!.push({ ...data.lifecycle![0], id: i + 10 })
      choices[i + 10] = { channel: 'A' }
      choices[i + 1] = { channel: 'B' }
    }
    const settings = resolveSettings(data, {}, choices, 'history', true)
    const read = () => inventory(data, settings.input(5), {}, choices, {}).stock.cheap.days
    expect(read()).toBe(3)
    choices[90].channel = 'A'
    expect(read()).toBe(1)
    choices[90].channel = 'new'
    expect(read()).toBe(1)
  })

  it('does not call an early censoring a failure or derive a lifetime without a median', () => {
    const data = samples()
    data.lifecycle!.forEach((a, i) => { a.failed = i === 0 })
    const settings = resolveSettings(data, {}, {}, 'history', true)
    const held = inventory(data, settings.input(5), {}, {}, {})
    expect(held.survival[0]).toMatchObject({ failed: 1, censored: 5, median: undefined })
    expect(held.stock.cheap.days).toBe(2)
    expect(held.accounts[0].expiry).toBe(29)
  })
})

describe('purchase strategy and concurrency', () => {
  it('uses lifetime costs to choose incremental reserve while reporting actual cash', () => {
    const data = snapshot()
    const manual = { usage: 1, reserve5: 550, peakConcurrency: 0, regularDays: 10, maxDays: 30 }
    function run(strategy: 'profit' | 'cash') {
      const input = resolveSettings(data, manual, {}, 'manual', false, 7, { strategy }).input(5)
      const stock = inventory(data, input, manual, {}, { max: { count: 1 } })
      return purchases(input, calculateProcurement(input), stock)
    }
    expect(run('cash')).toMatchObject({ buy10: 1, buy20: 0, cash: 560 })
    expect(run('profit')).toMatchObject({ buy10: 0, buy20: 1, cash: 980 })
  })

  it('respects the selected queue allowance when existing regular slots meet the reduced requirement', () => {
    const data = snapshot()
    const manual = { usage: 1, reserve5: 10, peakConcurrency: 1.6, queuePct: 50 }
    const input = resolveSettings(data, manual, {}, 'manual', false, 7).input(5)
    const stock = inventory(data, input, manual, {}, { regular: { count: 1, concurrency: 8 } })
    expect(purchases(input, calculateProcurement(input), stock)).toMatchObject({ buy10: 0, buy20: 0 })
  })
})
