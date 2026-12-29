import { describe, it, expect } from 'vitest'
import type { ProcurementSnapshot } from '@/types/procurement'
import { poolPeaks } from '../procurementPeaks'
import { resolveSettings } from '../procurementInputs'

const hours = 28 * 24
function history(): ProcurementSnapshot {
  return {
    profile_type: 'gpt_carpool', as_of: '2026-12-29T00:00:00Z', sample_start: '2026-12-01T00:00:00Z',
    sample_end: '2026-12-29T00:00:00Z', group_id: 0, active_users: 2, price_cny: 350, weekly_quota: 500,
    boost_count: 2, boost_ratio: 0.1, sample_users: 2, sample_days: 28, person_days: 56, requests: 12,
    history_complete: true, peak_5h: 900, peak_24h: 1900, accounts: [],
    hours: Array.from({ length: hours }, (_, i) => ({ demand: i < 504 ? 1 : 40, concurrency: 1 })),
    traces: [0, 1].map(phase => ({
      group_id: 4, coverage: Array(hours).fill(1),
      demand: Array.from({ length: hours }, (_, i) => i % 24 === 8 + phase * 10 ? 10 : 0),
      concurrency: Array.from({ length: hours }, (_, i) => i % 24 === 8 ? 1 : 0),
      quarters: Array.from({ length: hours * 4 }, (_, i) => i % 96 === 32 + phase ? 1 : 0)
    }))
  }
}

describe('joint weekday peak envelope', () => {
  it('sums matching quarters before taking maxima and holds a week out of the fit', () => {
    const data = history()
    const r = poolPeaks(data, 100, 7, 95)!
    expect(r[5].slots).toBeGreaterThan(50)
    expect(r[5].slots).toBeLessThan(80)
    expect(r[24].slots).toBe(r[5].slots)
    expect(r[5].amount).toBeLessThan(800)
    // Midnight crossings combine portions of two independent person-days.
    expect(poolPeaks(data, 100, 1, 95)![24].amount).toBe(1000)
    expect(r[24].amount).toBeGreaterThanOrEqual(1000)
    expect(r.holdout[0].demand).toBe(4000)
    expect(poolPeaks(history(), 100, 7, 95)).toEqual(r)
    expect(poolPeaks(data, 100, 7, 99)![5].slots).toBeGreaterThanOrEqual(r[5].slots)
    expect(poolPeaks(data, 100, 7, 90)![5].amount).toBeLessThanOrEqual(r[5].amount)
  })

  it('honors weekdays, exposure and missing samples independently of price and user overrides', () => {
    const data = history()
    for (const trace of data.traces!) trace.demand = trace.demand.map((_, i) => i % 168 === 32 ? 100 : 0)
    expect(poolPeaks(data, 7, 1, 95)![5].amount).toBe(0)
    expect(poolPeaks(data, 7, 2, 95)![5].amount).toBe(700)
    expect(poolPeaks(data, 7, 2, 95, Array(48).fill(0))![5].amount).toBe(0)
    expect(poolPeaks({ ...data, history_complete: false }, 7, 2, 95)).toBeNull()
    const auto = resolveSettings(history(), {}, {}, 'recent', true, 7)
    expect(auto.input(5, 100).poolReserve!).toBeLessThan(auto.input(5, 2).poolReserve! * 50)
    expect(auto.input(5, 100).poolConcurrency).toBeLessThan(80)
    const edited = resolveSettings(history(), { reserve5: 50, peakConcurrency: 0.4 }, {}, 'recent', true, 7)
    expect(edited.input(5, 100)).toMatchObject({ poolConcurrency: 40, reservePerUser: 50 })
    expect(edited.input(5, 100).poolReserve).toBeUndefined()
  })
})
