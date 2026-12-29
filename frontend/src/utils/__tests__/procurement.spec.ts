import { describe, expect, it } from 'vitest'
import type { ProcurementInput } from '@/types/procurement'
import { periodEconomics } from '../procurementEconomics'
import { calculateProcurement, evaluateProcurement, openingDay, replayStock, stressProcurement, trials95 } from '../procurement'

// Synthetic traces only. No production user or account records are needed here.
function inputs(changes: Partial<ProcurementInput> = {}, loads: Record<number, number> = {}): ProcurementInput {
  const hours = Array.from({ length: 672 }, (_, i) => ({ demand: loads[i] ?? 0, concurrency: 0 }))
  return {
    users: 1, priceCny: 350, discount: 1, extraCost: 0, passRate: 0.5,
    horizon: 5, reservePerUser: 161, concurrency: 8, considerConcurrency: true,
    multiplier: 1, usableRate: 1, scenario: 'history', hours, standardQuota: 2100,
    peak5h: 146, peak24h: 409,
    cheapPrice: 30, cheapQuota: 2800, cheapDays: 2,
    regularPrice: 560, regularQuota: 2800, regularDays: 30,
    maxPrice: 980, maxQuota: 4000, maxDays: 30,
    plusPrice: 20, plusQuota: 160, plusDays: 3, plus5h: 30,
    ...changes
  }
}

describe('procurement demand and independent reserve', () => {
  it.each([
    [10, 1, 2], [20, 2, 4], [50, 5, 9], [100, 10, 17]
  ])('covers the volume and concurrent load for %i paying users', (users, five, day) => {
    for (const horizon of [5, 24] as const) {
      const reservePerUser = horizon === 5 ? 161 : 450
      const input = inputs({ users, horizon, reservePerUser, fixed20: 0 })
      input.hours[1].concurrency = 0.728
      const r = calculateProcurement(input)
      expect(r.minConcurrent).toBe(five)
      expect(r.reserve).toBe(reservePerUser * users)
      expect(r.recommended.regular10).toBe(horizon === 5 ? five : day)
      expect(r.revenue).toBe(350 * users)
      expect(r.recommended.regularCost).toBe(r.recommended.regular10 * 560)
    }
  })

  it('repeats the busiest fixed week or distributes the full contract evenly', () => {
    const input = inputs({ multiplier: 2, users: 2 }, { 0: 20, 169: 60, 200: 5, 337: 35 })
    const history = calculateProcurement(input)
    expect(history.weeklyDemand).toEqual([80, 260, 140, 0])
    expect(history.demand).toBe(480)
    expect(history.peakDemand).toBe(584)
    expect(history.reserve).toBe(322) // Already scaled in the input adapter.
    expect(calculateProcurement({ ...input, scenario: 'peakWeek' }).weeklyDemand).toEqual([260, 260, 260, 260])
    expect(calculateProcurement({ ...input, scenario: 'standard' }).weeklyDemand).toEqual([2100, 2100, 2100, 2100])
  })

  it('requires both the Plus rolling five-hour minimum and the protected total', () => {
    const short = calculateProcurement(inputs())
    expect(short.plus5hCount).toBe(5)
    expect(short.plusVolumeCount).toBe(6)
    expect(short.plusCount).toBe(6)
    expect(short.plusCost).toBe(6 * 20 * 10)
    const long = calculateProcurement(inputs({ horizon: 24, reservePerUser: 450, plusDays: 20 }))
    expect(long.plusVolumeCount).toBe(3)
    expect(long.plusCount).toBe(5)
    expect(long.plusCost).toBe(5 * 20 * 2)
    expect(calculateProcurement(inputs({ plusQuota: 10 })).plusCount).toBe(17)
  })
})

describe('variable planning windows and aggregate term forecasts', () => {
  it.each([1, 7, 9, 14, 28, 30])('charges whole accounts and models partial weeks over %i days', days => {
    const input = inputs({
      days, horizon: 24, scenario: 'standard', standardQuota: days * 24, fixed20: 0,
      regularDays: 14, maxDays: 7, plusDays: 3
    })
    const r = calculateProcurement(input)
    expect(r.recommended.days).toHaveLength(days)
    expect(r.recommended.weeks).toHaveLength(Math.ceil(days / 7))
    expect(r.weeklyDemand).toEqual(Array.from({ length: Math.ceil(days / 7) },
      (_, i) => Math.min(168, (days - 7 * i) * 24)))
    expect(r.demand).toBe(days * 24)
    expect(r.revenue).toBe(350)
    expect(r.recommended.regularCost).toBe(560 * Math.ceil(days / 14))
    expect(r.only20Cost).toBe(980 * Math.ceil(days / 7))
    expect(r.plusCost).toBe(r.plusCount * 20 * Math.ceil(days / 3))
    expect(stressProcurement(input, r.recommended).windows).toBe(24 * days - 23)
  })

  it('truncates or cycles the historical sample and repeats the selected busiest week', () => {
    const input = inputs({ days: 1 }, { 0: 1, 24: 2, 48: 3, 168: 10, 671: 7 })
    expect(calculateProcurement(input).demand).toBe(1)
    expect(calculateProcurement({ ...input, days: 30 }).weeklyDemand).toEqual([6, 10, 0, 7, 3])
    expect(calculateProcurement({ ...input, days: 30, scenario: 'peakWeek' }).weeklyDemand)
      .toEqual([10, 10, 10, 10, 10])
    expect(calculateProcurement({ ...input, hours: input.hours.slice(0, 24) }).demand).toBe(1)
  })

  it('uses each aggregate hour once, including arrivals, departures and the final hour', () => {
    const forecast = Array.from({ length: 48 }, () => ({ demand: 0, concurrency: 0, revenue: 0 }))
    forecast[0] = { demand: 15, concurrency: 17, revenue: 2 }
    forecast[1] = { demand: 5, concurrency: 2, revenue: 1 }
    forecast[47] = { demand: 30, concurrency: 1, revenue: 3 }
    const input = inputs({
      days: 2, users: 10, hours: [], forecast, scenario: 'standard',
      discount: 0.5, multiplier: 2, reservePerUser: 12, considerConcurrency: false
    })
    const r = calculateProcurement(input)
    expect(r).toMatchObject({ demand: 100, revenue: 3, peakConcurrency: 17, minConcurrent: 3, reserve: 120 })
    expect(r.recommended.regularUsed).toBe(100)
    expect(r.recommended.profit).toBe(3 - r.recommended.cost)
    expect(stressProcurement(input, r.recommended).windows).toBe(44)
  })

  it('limits immediate purchases to the first forecast day and counts fifth-week resets', () => {
    const forecast = Array.from({ length: 720 }, (_, i) => ({
      demand: i % 168 === 0 || i === 24 ? 100 : 0, concurrency: 0, revenue: 0
    }))
    const input = inputs({
      days: 30, forecast, reservePerUser: 0, cheapDays: 30, cheapQuota: 100, considerConcurrency: false
    })
    const stock = { firstWeekQuota: 0, cheap: [] }
    expect(openingDay(input, stock)).toBe(1)
    const replay = replayStock(input, 0, 0, stock)!
    expect(replay.weeks).toEqual([2, 0, 0, 0, 0])
    expect(replay.days.slice(0, 2)).toEqual([1, 1])
    expect(replay.cheapUsed).toBe(600)
    expect(replay.profit).toBe(-replay.cost)
    expect(replay.margin).toBe(0)
  })

  it('rejects invalid day counts and incomplete or non-finite forecasts', () => {
    for (const days of [0, 1.5, 31]) expect(() => calculateProcurement(inputs({ days }))).toThrow()
    expect(() => calculateProcurement(inputs({ days: 1, forecast: [] }))).toThrow()
    const forecast = Array.from({ length: 24 }, () => ({ demand: 1, concurrency: 1, revenue: 1 }))
    forecast[10].revenue = NaN
    expect(() => calculateProcurement(inputs({ days: 1, forecast }))).toThrow()
  })
})

describe('hourly procurement replay', () => {
  it('spends only regular surplus, consumes the oldest lots and charges failed inspections', () => {
    const input = inputs({
      reservePerUser: 70, regularQuota: 100, cheapQuota: 20, usableRate: 0.5,
      considerConcurrency: false, passRate: 0.6, inspectionCost: 3, extraCost: 5, discount: 0.8
    }, { 0: 35, 1: 4, 2: 5, 3: 10, 50: 5, 168: 45 })
    const r = evaluateProcurement(input, 1, 0)!
    expect(r.weeks).toEqual([3, 2, 0, 0])
    expect(r.firstDayCheapUsed).toBeCloseTo(24)
    expect(r.cheapGood).toBe(5)
    expect(r.cheapPaid).toBe(9)
    expect(r.cheapCost).toBe(9 * 33)
    expect(r.regularUsed).toBeCloseTo(60)
    expect(r.cheapUsed).toBeCloseTo(44)
    expect(r.utilization).toBeCloseTo(44 / 50)
    expect(r.cost).toBe(560 + 9 * 33 + 5)
    expect(r.costP95).toBe(560 + r.cheapP95 * 33 + 5)
    expect(r.profit).toBe(280 - r.cost)
    expect(r.margin).toBeCloseTo(r.profit / 280)
  })

  it('uses regular surplus before buying an extra low-slot account', () => {
    const input = inputs({ regularQuota: 100, reservePerUser: 50 }, { 0: 20 })
    input.hours[0].concurrency = 8
    const held = [{ remaining: 100, hoursLeft: 48, slotsPerAccount: 2, count: 1 }]
    expect(evaluateProcurement(input, 1, 0, held)?.cheapGood).toBe(0)
    expect(evaluateProcurement({ ...input, reservePerUser: 100 }, 1, 0, held)?.cheapGood).toBe(1)
  })

  it('keeps enough concurrent slots after exact exhaustion and permits a volume-only replay', () => {
    const input = inputs({ regularQuota: 100, reservePerUser: 300, cheapQuota: 100 }, { 0: 100 })
    input.hours[0].concurrency = 17
    const r = evaluateProcurement(input, 3, 0)!
    expect(r.cheapPeak).toBe(3)
    expect(r.cheapGood).toBe(4)
    expect(evaluateProcurement({ ...input, considerConcurrency: false }, 3, 0)?.cheapGood).toBe(1)
    expect(evaluateProcurement(input, 2, 0)).toBeNull()
  })

  it('expires an account only at the end of its own lifetime, including fractional days', () => {
    const input = inputs({ reservePerUser: 0, cheapDays: 3.5 }, { 0: 1, 83: 1, 84: 1 })
    expect(evaluateProcurement(input, 0, 0)?.days.slice(0, 4)).toEqual([1, 0, 0, 1])
  })

  it('restores long-lived low-price accounts on their own seven-day cadence', () => {
    const input = inputs({ reservePerUser: 0, cheapDays: 15, cheapQuota: 100, considerConcurrency: false },
      { 0: 100, 168: 200, 336: 200, 504: 200 })
    const r = evaluateProcurement(input, 0, 0)!
    expect(r.weeks).toEqual([1, 1, 0, 1])
    expect(r.utilization).toBe(1)
    expect(evaluateProcurement({ ...input, cheapDays: 7 }, 0, 0)?.weeks).toEqual([1, 2, 2, 2])
  })

  it('replaces short-lived regular groups on the day of expiry and accounts for the whole term', () => {
    const input = inputs({ regularQuota: 100, reservePerUser: 10, regularDays: 3 },
      { 0: 90, 1: 1, 72: 90 })
    const r = evaluateProcurement(input, 1, 0)!
    expect(r.regularCost).toBe(10 * 560)
    expect(r.cheapUsed).toBe(1)
    expect(r.regularUsed).toBe(180)
  })

  it('uses replacement balances before upsizing a locked mix without any cheap supply', () => {
    const input = inputs({ regularQuota: 100, reservePerUser: 10, regularDays: 3, passRate: 0, fixed20: 0 },
      { 0: 90, 72: 90, 144: 90 })
    const r = calculateProcurement(input)
    expect(r.only10Count).toBe(1)
    expect(r.only10Cost).toBe(5600)
    expect(r.recommended).toMatchObject({ regular10: 1, regular20: 0, cheapGood: 0, regularUsed: 270 })
  })

  it('respects opening balances, expires verified stock first and counts only new purchases', () => {
    const input = inputs({ reservePerUser: 10, regularQuota: 100, cheapQuota: 20, considerConcurrency: false },
      { 0: 20, 1: 20, 20: 15, 168: 90 })
    const cheap = [
      { count: 1, remaining: 25, hoursLeft: 2 },
      { count: 1, remaining: 15, hoursLeft: 1 },
      { count: 5, remaining: 50, hoursLeft: 0 }
    ]
    expect(replayStock(input, 1, 0, { cheap, firstWeekQuota: 9 })).toBeNull()
    const r = replayStock(input, 1, 0, { cheap, firstWeekQuota: 10 })!
    expect(r.firstDayCheapPeak).toBe(2)
    expect(r.firstDayCheapUsed).toBe(55)
    expect(r.regularUsed).toBe(90)
    expect(r.days[0]).toBe(1)
    expect(r.cheapPaid).toBe(2)
    expect(replayStock(input, 1, 0, { cheap: [], firstWeekQuota: 10 })?.days[0]).toBe(3)
  })
})

describe('mix selection and stress testing', () => {
  it('removes the arbitrary premium and preserves an explicitly locked mix', () => {
    const input = inputs({ reservePerUser: 22_500 }, { 0: 2000, 168: 2000 })
    const r = calculateProcurement(input)
    expect(r.approximate).toBe(false)
    expect(r.cheapest).toMatchObject({ regular10: 7, regular20: 1, cost: 5020 })
    expect(r.recommended).toEqual(r.cheapest)
    const manual = calculateProcurement({ ...input, fixed20: 3, extra10: 2 })
    expect(manual.recommended).toMatchObject({ regular10: 6, regular20: 3 })
    expect(manual.cheapest).toEqual(r.cheapest)
  })

  it('separates cash, operating profit and stable supply with the same reserve', () => {
    const input = inputs({ days: 7, reservePerUser: 1600, priceCny: 812.5 },
      { 0: 2200, 48: 500, 96: 500, 144: 1000 })
    const result = calculateProcurement(input)
    const { cash, profit, stability } = result.strategies
    expect(cash).toMatchObject({ regular10: 1, regular20: 0, cheapGood: 4, cost: 800 })
    expect(profit).toMatchObject({ regular10: 2, regular20: 0, cheapGood: 1, cost: 1180 })
    expect(stability).toMatchObject({ regular10: 1, regular20: 1, cheapGood: 0 })
    expect(periodEconomics(input, result, cash).margin).toBeCloseTo(0.544, 3)
    expect(periodEconomics(input, result).margin).toBeCloseTo(0.605, 3)
    expect(result.recommended).toEqual(profit)
    expect(calculateProcurement({ ...input, strategy: 'cash' }).recommended).toEqual(cash)
    expect(calculateProcurement({ ...input, strategy: 'stability' }).recommended).toEqual(stability)
    expect(calculateProcurement({ ...input, strategy: 'stability', fixed20: 0 }).recommended).toEqual(cash)
  })

  it('uses pool-level reserves and queue tolerance once, including cheap purchases', () => {
    const input = inputs({ users: 100, poolConcurrency: 16, poolReserve: 200, regularQuota: 100 }, { 0: 1 })
    input.hours[0].concurrency = 0.16
    expect(calculateProcurement(input)).toMatchObject({ requiredConcurrency: 16, minConcurrent: 2, reserve: 200 })
    expect(evaluateProcurement(input, 2, 0)?.cheapGood).toBe(2)
    const queued = { ...input, queueRate: 0.5 }
    expect(calculateProcurement(queued)).toMatchObject({
      requiredConcurrency: 8, minConcurrent: 1, reserve: 200, peakConcurrency: 16
    })
    expect(evaluateProcurement(queued, 2, 0)?.cheapGood).toBe(1)
    expect(() => calculateProcurement({ ...queued, queueRate: 1.1 })).toThrow()
  })

  it('compares automatic plans to exhaustive enumeration with non-aligned lifetimes', () => {
    for (const regularDays of [5, 7, 30]) {
      const input = inputs({
        days: 9, regularDays, reservePerUser: 50, regularQuota: 200, maxQuota: 350,
        cheapPrice: 35, cheapQuota: 90, maxDays: 12
      }, { 0: 300, 77: 35, 132: 437, 200: 123 })
      const result = calculateProcurement(input)
      const costs = [], margins = [], stableCosts = []
      for (let a = 0; a <= 7; a++) for (let b = 0; b <= 5; b++) {
        const plan = evaluateProcurement(input, a, b)
        if (!plan) continue
        const report = periodEconomics(input, result, plan)
        costs.push(plan.cost)
        margins.push(report.margin)
        if (!plan.cheapGood) stableCosts.push(report.cost)
      }
      expect(result.strategies.cash.cost).toBe(Math.min(...costs))
      expect(periodEconomics(input, result).margin).toBeCloseTo(Math.max(...margins))
      expect(periodEconomics(input, result, result.strategies.stability).cost).toBeCloseTo(Math.min(...stableCosts))
    }
  })

  it('can choose surplus regular capacity when low-price supply becomes expensive or unavailable', () => {
    for (const passRate of [0, 0.01]) {
      const input = inputs({ passRate, maxPrice: 400 }, { 2: 3200 })
      const r = calculateProcurement(input)
      expect(r.recommended).toMatchObject({ regular10: 0, regular20: 1, cheapGood: 0, cost: 400 })
      expect(r.recommended.costP95).toBe(400)
      expect(r.only10Count).toBe(2)
      expect(r.only20Count).toBe(1)
      expect(calculateProcurement({ ...input, extra10: 1 }).recommended)
        .toMatchObject({ regular10: 1, regular20: 1 })
    }
  })

  it('checks every single-outage window and exposes shortfalls separately from acceptance risk', () => {
    const input = inputs({ regularQuota: 100, reservePerUser: 100, fixed20: 0 }, { 0: 1, 5: 150 })
    const result = calculateProcurement(input)
    const short = stressProcurement(input, result.recommended)
    expect(short).toMatchObject({ windows: 668, failedWindows: 5, maxShortfall: 50, maxLost: 1 })
    const day = { ...input, horizon: 24 as const, reservePerUser: 200 }
    expect(stressProcurement(day, calculateProcurement(day).recommended))
      .toMatchObject({ windows: 649, failedWindows: 0, maxShortfall: 0 })
  })

  it('exposes correlated repeat, throughput, holdout and purchasing risks missed by baseline', () => {
    const input = inputs({
      days: 3, fixed20: 0, reservePerUser: 100, regularQuota: 100, surgeRate: 0.25,
      holdout: Array.from({ length: 8 }, (_, i) => ({ demand: i === 0 ? 160 : 0, concurrency: i === 0 ? 14 : 0 }))
    }, { 0: 90, 6: 90, 24: 1 })
    input.hours[0].concurrency = 8
    const r = calculateProcurement(input)
    const stress = stressProcurement(input, r.recommended)
    expect(stress.failedWindows).toBe(0)
    expect(stress.repeated.maxShortfall).toBe(80)
    expect(stress.spike.maxShortfall).toBeCloseTo(12.5)
    expect(stress.spike.maxSlotGap).toBe(2)
    expect(stress.holdout).toMatchObject({ windows: 4, failedWindows: 1, maxShortfall: 60, maxSlotGap: 6 })
    expect(stress.screening).toMatchObject({ good: 1, paid: 4, delta: 60 })
    expect(stress.earlyLoss).toMatchObject({ good: 2, paid: 4, delta: 60 })
  })

  it('keeps missing validation traces and incomplete repeated windows distinct from a pass', () => {
    const input = inputs({ days: 1, horizon: 24, holdout: [], passRate: 0 }, { 0: 100 })
    const stress = stressProcurement(input, calculateProcurement(input).recommended)
    expect(stress.holdout).toBeNull()
    expect(stress.repeated.windows).toBe(0)
    expect(stress.screening).toMatchObject({ paid: 0, delta: 0 })
  })

  it('calculates independent acceptance budgets even when the initial probability underflows', () => {
    expect(trials95(0, 0)).toBe(0)
    expect(trials95(1, 0)).toBe(Infinity)
    expect(trials95(11, 1)).toBe(11)
    expect(trials95(1, 0.5)).toBe(5)
    expect(trials95(11, 0.5)).toBe(30)
    expect(trials95(91, 0.5)).toBe(205)
    expect(trials95(107, 0.5)).toBe(239)
    expect(trials95(2000, 0.5)).toBe(4105)
    expect(trials95(1, 1e-6)).toBe(Math.ceil(Math.log(0.05) / Math.log1p(-1e-6)))
  })

  it('rejects partial traces and zero divisors before searching', () => {
    expect(() => calculateProcurement(inputs({ hours: [] }))).toThrow('672')
    expect(() => calculateProcurement(inputs({ maxQuota: 0 }))).toThrow()
  })
})
