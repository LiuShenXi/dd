import { describe, expect, it } from 'vitest'
import type { PoolPlan, PoolSubscription, ProcurementSnapshot } from '@/types/procurement'
import { projectTerms, rollingPeak, slotLimit } from '../poolForecast'

const now = Date.parse('2026-09-15T08:17:00+08:00')
const at = (hours: number) => new Date(now + hours * 3600000).toISOString()
const curve = (demand = 4, concurrency = 6) => Array.from({ length: 24 }, () => ({ demand, concurrency }))

// Synthetic contracts earn ¥1 per hour and have consumed 2 units per observed hour.
const base: PoolPlan = {
  group_id: 11, plan_id: 1, code: 'four_seat', name: 'Four', dual: false,
  price_cny: 672, weekly_quota: 1680, duration_days: 28, cycle_days: 7, boost_count: 2, boost_ratio: 0.1
}
function term(member: number, start: number, end: number, changes: Partial<PoolSubscription> = {}): PoolSubscription {
  const observed = (hours: number) => Math.max(0, Math.min(end, 0) - Math.max(start, -hours))
  return {
    ...base, member, starts_at: at(start), expires_at: at(end),
    next_reset_at: null, remaining: start > 0 ? null : 1000, boost_remaining: 0,
    usage_24h: observed(24) * 2, usage_7d: observed(168) * 2, observed_hours: observed(168),
    history_complete: true, ...changes
  }
}
function snapshot(...subscriptions: PoolSubscription[]): ProcurementSnapshot {
  return {
    profile_type: 'gpt_carpool', as_of: at(0), group_id: 0, subscriptions,
    active_users: 1, price_cny: 672, weekly_quota: 1680, boost_count: 2, boost_ratio: 0.1,
    sample_start: at(-672), sample_end: at(0), sample_users: 1, sample_days: 28, history_complete: true,
    person_days: 28, requests: 0, hours: [], peak_5h: 0, peak_24h: 0, accounts: []
  }
}

describe('pool schedules and group allocation', () => {
  it('prorates staggered starts and expiries, including an unlisted group and an idle listing', () => {
    const data = snapshot(
      term(1, -72, 2.5),
      term(2, 1.5, 3.25, { group_id: 53, plan_id: 22 }),
      term(3, 6, 30),
      term(4, 24, 48, { group_id: 79 })
    )
    data.plans = [base, { ...base, group_id: 97, plan_id: 62 }]
    const r = projectTerms(data, { days: 1, curve: curve() })
    expect(r.occupancy.slice(0, 7)).toEqual([1, 1.5, 1.5, 0.25, 0, 0, 1])
    expect(r.personDays).toBeCloseTo(22.25 / 24)
    expect(r.revenue).toBeCloseTo(22.25)
    expect(r.demand).toBeCloseTo(89)
    expect(r.rows).toHaveLength(3)
    expect(r.rows.find(x => x.plan.group_id === 11)).toMatchObject({ active: 1, starts: 1, ends: 1, usage: 82 })
    expect(r.rows.find(x => x.plan.group_id === 53)).toMatchObject({ active: 0, starts: 1, ends: 1, usage: 7 })
    expect(r.rows.find(x => x.plan.group_id === 97)).toMatchObject({ active: 0, starts: 0, ends: 0, usage: 0 })
    expect([...r.groups.keys()]).toEqual([11, 53])
    r.hours.forEach((h, i) => {
      expect(r.groups.get(11)![i].demand + r.groups.get(53)![i].demand).toBeCloseTo(h.demand)
    })
  })

  it('counts one member through overlapping renewals in three groups and charges only the occupied span', () => {
    const data = snapshot(
      term(8, 6, 30, { group_id: 30 }),
      term(8, -6, 3, { group_id: 10 }),
      term(8, 2, 6, { group_id: 20 })
    )
    const r = projectTerms(data, { days: 1, curve: curve(2) })
    expect(r.occupancy).toEqual(Array(24).fill(1))
    expect(r).toMatchObject({ personDays: 1, peakUsers: 1, fullSlots: 2, cold: 1, revenue: 24, demand: 48 })
    expect(r.rows.map(x => [x.plan.group_id, x.active, x.starts, x.ends, x.usage])).toEqual([
      [10, 1, 0, 1, 6], [20, 0, 1, 1, 6], [30, 0, 1, 0, 36]
    ])
    expect(data.subscriptions?.[0].group_id).toBe(30)
  })

  it('preserves sub-hour simultaneous peaks without adding disjoint peaks across groups', () => {
    const data = snapshot(
      term(1, 0.25, 0.5), term(2, 0.25, 0.5),
      term(3, 0.5, 1, { concurrency: 3, group_id: 91 })
    )
    const r = projectTerms(data, { days: 1, curve: curve() })
    expect(r.occupancy[0]).toBe(1)
    expect(r.peakUsers).toBe(2)
    expect(r.fullSlots).toBe(4)
    expect(r.hours[0]).toEqual({ demand: 4, concurrency: 4, revenue: 1 })
    expect(r.groups.get(11)![0].concurrency).toBe(4)
    expect(r.groups.get(91)![0].concurrency).toBe(3)
    expect(r.hours[1].concurrency).toBe(0)
  })

  it('retains the GPT share of dual sales exactly once, including a custom allocation', () => {
    const data = snapshot(term(1, -24, 24), term(2, -24, 24, { dual: true, price_cny: 336 }))
    const standard = projectTerms(data, { days: 1 })
    expect(standard.rows).toHaveLength(2)
    expect(standard.revenue).toBe(36)
    expect(projectTerms(data, { days: 1, dualShare: 0.25 }).revenue).toBe(30)
    expect(projectTerms(data, { days: 1, dualShare: 0 }).revenue).toBe(24)
    expect(projectTerms(data, { days: 1, price: 84 }).revenue).toBe(6)
  })

  it('uses frozen concurrency limits and falls back only when the tier has none', () => {
    expect(slotLimit(base)).toBe(2)
    expect(slotLimit({ ...base, code: 'two_seat' })).toBe(3)
    expect(slotLimit({ ...base, dual: true, code: 'two_seat' })).toBe(3)
    expect(slotLimit({ ...base, dual: true, code: 'custom' })).toBe(2)
    expect(slotLimit({ ...base, concurrency: 7 })).toBe(7)
    expect(slotLimit({ ...base, concurrency: 0 })).toBe(0)
  })

  it('estimates unlimited traffic from the observed peak and flags only contracts in the horizon', () => {
    const data = snapshot(term(1, -48, 24, { concurrency: 0 }))
    data.recent_hours = Array.from({ length: 168 }, (_, i) => ({ demand: 0, concurrency: i === 160 ? 5 : 0 }))
    const r = projectTerms(data, { days: 1 })
    expect(r).toMatchObject({ unlimited: true, fullSlots: 5, peakSlots: 5 })
    expect(r.hours[0].concurrency).toBe(5)
    expect(projectTerms(data, { days: 1, peakConcurrency: 9 }).hours[0].concurrency).toBe(9)
    expect(projectTerms(snapshot(term(1, -24, 0, { concurrency: 0 })), { days: 1 }).unlimited).toBe(false)
  })
})

describe('personal consumption and entitlement forecasting', () => {
  it('keeps the expired period in both trends across a renewal without billing it again', () => {
    const data = snapshot(
      term(1, -168, -12, { group_id: 7, usage_24h: 48, usage_7d: 624 }),
      term(1, -12, 12), term(1, 12, 36)
    )
    const r = projectTerms(data, { days: 1 })
    const hourly = 0.4 * (48 + 24) / 24 + 0.6 * (624 + 24) / 168
    expect(r.exposure).toBe(168)
    expect(r.hours[0].demand).toBeCloseTo(hourly)
    expect(r.hours[12].demand).toBeCloseTo(hourly)
    expect(r.demand).toBeCloseTo(hourly * 24)
    expect(r.groups.has(7)).toBe(false)
    expect(r).toMatchObject({ cold: 0, revenue: 24, personDays: 1, peakUsers: 1 })
  })

  it('unions overlapping observed hours per member while preserving distinct term debits', () => {
    const data = snapshot(
      term(1, -36, -12),
      term(1, -18, 12, { usage_24h: 24, usage_7d: 24 })
    )
    data.recent_hours = Array.from({ length: 168 }, (_, i) => ({ demand: 0, concurrency: i === 152 ? 4 : 0 }))
    const r = projectTerms(data, { days: 1 })
    expect(r.exposure).toBe(36)
    expect(r.peakSlots).toBe(4)
    expect(r.demand).toBeCloseTo(24)
    expect(r.revenue).toBe(12)
  })

  it('applies separate fractional reset clocks and does not replenish a spent boost', () => {
    const data = snapshot(
      term(1, -24, 5, { remaining: 1, weekly_quota: 10, boost_ratio: 0.2, boost_remaining: 1, next_reset_at: at(2.5) }),
      term(2, -24, 4, { group_id: 90, remaining: 0, weekly_quota: 3, next_reset_at: at(0.5) })
    )
    const r = projectTerms(data, { days: 1 })
    expect(r.groups.get(11)!.slice(0, 5).map(h => h.demand)).toEqual([2, 1, 1, 2, 2])
    expect(r.groups.get(90)!.slice(0, 5).map(h => h.demand)).toEqual([1, 2, 0, 0, 0])
    const repeat = term(1, -24, 26, {
      weekly_quota: 2, remaining: 0, boost_remaining: 1, boost_ratio: 0.5, cycle_days: 1, next_reset_at: at(0.5)
    })
    expect(projectTerms(snapshot(repeat), { days: 2 }).demand).toBe(5)
  })

  it('infers a first reset only for a future start, never for a live contract with a null reset', () => {
    const data = snapshot(
      term(1, -24, 72, { remaining: 0, cycle_days: 1 }),
      term(2, 0, 72, { remaining: 0, cycle_days: 1 }),
      term(3, -24, 0),
      term(3, 1, 72, { remaining: null, cycle_days: 1, weekly_quota: 2 })
    )
    const r = projectTerms(data, { days: 3 })
    expect(r.demand).toBe(6)
    expect(r.hours.flatMap((h, i) => h.demand ? [i] : [])).toEqual([1, 25, 49])
    expect(r.unknown).toBe(0)
  })

  it('separates pre-expiry and post-reset activity inside one hour', () => {
    const data = snapshot(
      term(1, -30, 0.5),
      term(2, -30, 1, { remaining: 0, next_reset_at: at(0.5) })
    )
    const r = projectTerms(data, { days: 1, peakConcurrency: 2 })
    expect(r.peakUsers).toBe(2)
    expect(r.fullSlots).toBe(4)
    expect(r.hours[0]).toEqual({ demand: 2, concurrency: 2, revenue: 1.5 })
    expect(r.groups.get(11)![0].concurrency).toBe(2)
  })

  it('distinguishes live balances from full-entitlement and custom curve scenarios', () => {
    const data = snapshot(term(1, -24, 168, { remaining: 0, boost_remaining: 0 }))
    expect(projectTerms(data, { days: 7 }).demand).toBe(0)
    expect(projectTerms(data, { days: 7, fullAllowance: true }).demand).toBe(1764)
    expect(projectTerms(data, { days: 7, fullAllowance: true, weekly: 336, boostCount: 1, boostRatio: 0.5 }).demand).toBe(378)
    expect(projectTerms(data, { days: 1, curve: curve(3) }).demand).toBe(72)
  })

  it('uses the cohort for a new member and carries incomplete-data indicators', () => {
    const data = snapshot(
      term(1, -168, 0), term(2, -1, 1, { remaining: null, history_complete: false, observed_hours: 0 }),
      term(2, 1, 24, { weekly_quota: 840 })
    )
    data.recent_hours = Array.from({ length: 168 }, () => ({ demand: 2, concurrency: 1 }))
    const r = projectTerms(data, { days: 1 })
    expect(r).toMatchObject({ cold: 1, unknown: 1, untracked: 1, exposure: 168 })
    expect(r.hours[0].demand).toBeCloseTo(2)
    expect(r.hours[1].demand).toBeCloseTo(1)
    expect(rollingPeak(r.hours, 5)).toBeCloseTo(6)
    expect(rollingPeak(r.hours, 24)).toBeCloseTo(25)
  })
})

describe('booking and business forecasts', () => {
  it('extends only the last booked renewal with new credits and compounded retention', () => {
    const data = snapshot(term(1, -48, 12), term(1, 12, 36))
    data.plans = [{ ...base, price_cny: 24, weekly_quota: 24, duration_days: 1, cycle_days: 1, boost_count: 0 }]
    data.growth = [{ group_id: 11, code: base.code, dual: false, renewed: 1, expired: 2, joined: 0, days: 28 }]
    const r = projectTerms(data, { days: 3, rosterMode: 'business' })
    expect(r.occupancy[35]).toBe(1)
    expect(r.occupancy[36]).toBe(0.5)
    expect(r.occupancy[60]).toBe(0.25)
    expect(r.demand).toBe(72 + 12 + 6)
    expect(r.revenue).toBe(36 + 12 + 3)
    expect(projectTerms(data, { days: 3, rosterMode: 'booked' }).revenue).toBe(36)
  })

  it('keeps tier and group edits separate and handles staggered cohorts', () => {
    const data = snapshot(term(1, -12, 12), term(2, -21, 3, { group_id: 12 }))
    const key = JSON.stringify([11, 'four_seat', false])
    const r = projectTerms(data, { days: 1, rosterMode: 'business', growthEdits: {
      [key]: { renewal: 50, joins: 7 }
    } })
    expect(r.personDays).toBeCloseTo((15 + 6 + 12) / 24)
    expect(r.revenue).toBe(33)
    expect(r.groups.get(12)?.[15].demand).toBe(0)
    expect(r.occupancy[12]).toBe(1.5)
  })

  it('keeps continuous headcount without double counting new starts or booked next terms', () => {
    const data = snapshot(term(1, -24, 1.5), term(1, 1.5, 3), term(2, 3, 9))
    const r = projectTerms(data, { days: 30, rosterMode: 'steady' })
    expect(r.personDays).toBe(30)
    expect(r.revenue).toBeCloseTo(720)
    expect(r.peakUsers).toBe(1)
  })

  it('places the concurrency peak at the hours with in-flight requests', () => {
    const data = snapshot(term(1, -168, 24))
    data.recent_hours = Array.from({ length: 168 }, (_, i) => ({ demand: 2, concurrency: i % 24 === 8 ? 2 : 0 }))
    const r = projectTerms(data, { days: 1 })
    expect(r.hours[8].concurrency).toBe(2)
    expect(r.hours[7].concurrency).toBe(0)
    expect(r.hours[20].demand).toBeGreaterThan(0)
  })
})
