import type { AccountChoices, ProcurementStrategy, ProcurementInput, ProcurementScenario, ProcurementSnapshot } from '@/types/procurement'
import { offers } from '@/types/procurement'
import { projectTerms, rollingPeak } from './poolForecast'

import { automaticOffer, measuredDays } from './procurementLife'
import { growthRates, type RosterOptions } from './procurementRoster'
import { poolPeaks } from './procurementPeaks'
export { automaticOffer }

export interface PlannerOptions extends RosterOptions {
  strategy?: ProcurementStrategy
  percentile?: 90 | 95 | 99
}

// A blank field always follows the current snapshot or the explicit business assumption.
// No account type, user count, balance or demand is fabricated when the API is unavailable.
export const defaults = {
  users: undefined, termDays: 28, dualShare: 50, priceCny: 350, weekly: 500, boosts: 2, boostPct: 10,
  cheapPrice: 30, cheapDays: 2, cheapQuota: 2800,
  regularPrice: 560, regularDays: 30, regularQuota: 2800,
  maxPrice: 980, maxDays: 30, maxQuota: 4000,
  plusPrice: 20, plusDays: 3, plusQuota: 160, plus5h: 30,
  discount: 100, inspectionCost: 0, extraCost: 0, passRate: 50, usableRate: 100,
  queuePct: 0, trendPct: 40, surgePct: 20, multiplier: 1, concurrency: 8, peakConcurrency: undefined, usage: undefined,
  peak5h: undefined, peak24h: undefined, buffer: 10,
  reserve5: undefined, reserve24: undefined,
  fixed20_5: undefined, fixed20_24: undefined, extra10_5: 0, extra10_24: 0
}
export type Field = keyof typeof defaults
export type Overrides = Partial<Record<Field, number>>
export type DemandMode = ProcurementScenario | 'manual' | 'recent'
export const variableFields: Field[] = ['fixed20_5', 'fixed20_24']
export const business: Field[] = ['priceCny', 'termDays', 'dualShare', 'discount', 'extraCost', 'inspectionCost', 'weekly', 'boosts', 'boostPct', 'multiplier']
export const capacity: Field[] = ['passRate', 'usableRate', 'plus5h', 'concurrency', 'queuePct', 'buffer', 'surgePct', 'trendPct']
export const usageFields: Field[] = ['usage', 'peak5h', 'peak24h', 'peakConcurrency']
export const reserves: Field[] = ['reserve5', 'fixed20_5', 'extra10_5', 'reserve24', 'fixed20_24', 'extra10_24']

export function limits(field: Field) {
  const whole = ['users', 'concurrency'].includes(field) || /^(fixed|extra1)/.test(field)
  let min = /Quota$|Days$|^(plus5h|users|weekly|concurrency)$/.test(field) ? 1 : 0
  if (field === 'cheapDays' || field === 'plusDays') min = 1 / 24
  if (['multiplier', 'usableRate', 'usage'].includes(field)) min = 0.001
  let max = 10000000
  if (['discount', 'dualShare', 'passRate', 'usableRate', 'trendPct', 'queuePct'].includes(field)) max = 100
  else if (whole || field === 'peakConcurrency') max = 10000
  else if (field.endsWith('Days') || field === 'multiplier') max = 365
  return { min, max, whole }
}

function median(values: number[]) {
  const sorted = values.filter(x => Number.isFinite(x) && x > 0).sort((a, b) => a - b)
  if (!sorted.length) return undefined
  const mid = Math.floor(sorted.length / 2)
  return Number(((sorted[mid] + sorted[sorted.length - 1 - mid]) / 2).toFixed(2))
}

export function resolveSettings(snapshot: ProcurementSnapshot | undefined, manual: Overrides,
  choices: AccountChoices, mode: DemandMode, considerConcurrency: boolean, days = 28, options: PlannerOptions = {}) {
  const api: Overrides = {}
  if (snapshot) {
    Object.assign(api, measuredDays(snapshot, choices))
    api.users = snapshot.active_users
    api.termDays = snapshot.duration_days || undefined
    api.priceCny = snapshot.price_cny
    api.weekly = snapshot.weekly_quota || undefined
    api.boosts = snapshot.boost_count
    api.boostPct = snapshot.boost_ratio * 100
    const pool = snapshot.accounts.filter(a => (a.available || a.recover_at) && choices[a.id]?.offer !== 'skip')
    api.concurrency = Math.floor(median(pool.map(a => a.concurrency)) ?? 0) || undefined
    for (const offer of offers) {
      const quotas = pool.filter(a => (choices[a.id]?.offer ?? automaticOffer(a)) === offer)
        .map(a => a.weekly_quota ?? 0)
      api[`${offer}Quota`] = median(quotas)
    }
  }
  const growth = snapshot ? growthRates(snapshot, options.growthEdits) : []
  const invalidGrowth = options.rosterMode === 'business' && growth.some(row => row.invalid)
  const history = snapshot?.hours ?? []
  const complete = !!snapshot?.history_complete && history.length === 672
    && history.every(h => Number.isFinite(h.demand) && h.demand >= 0 && Number.isFinite(h.concurrency) && h.concurrency >= 0)
  const observed = complete && history.some(h => h.demand > 0)
  const historyPeak = observed ? Math.max(...history.map(h => h.concurrency)) : 0
  if (observed && snapshot) {
    api.peak5h = snapshot.peak_5h || undefined
    api.peak24h = snapshot.peak_24h || undefined
    api.peakConcurrency = historyPeak || undefined
  }
  const get = (key: Field) => manual[key] ?? api[key] ?? defaults[key]
  // Only used for arithmetic. Missing required fields keep the result disabled below.
  const val = (key: Field) => get(key) ?? 0
  const termDays = Math.max(1, val('termDays'))
  const standard = val('weekly') * days * (1 / 7 + val('boosts') * val('boostPct') / 100 / termDays)
  const actual = !!snapshot?.subscriptions?.some(sub => Date.parse(sub.expires_at) > Date.parse(snapshot.as_of))
  const live = mode === 'recent' && actual
  const curve = mode === 'history' || mode === 'peakWeek' || mode === 'recent' && !actual
  const weeks = [0, 1, 2, 3].map(i => history.slice(i * 168, i * 168 + 168))
  const totals = weeks.map(week => week.reduce((total, h) => total + h.demand, 0))
  const busiest = weeks[totals.indexOf(Math.max(...totals))]
  const source = observed && curve ? (mode === 'peakWeek' ? busiest : history) : []
  const length = days * 24
  const window = Array.from({ length }, (_, i) => source.length ? source[i % source.length] : undefined)
  const original = window.reduce((sum, h) => sum + (h?.demand ?? 0), 0)
  if (original > 0) api.usage = original
  const derived: Overrides = {}
  if (mode === 'standard') derived.usage = standard
  const recent = snapshot?.recent_hours ?? []
  const recentPeak = Math.max(0, ...recent.map(h => h.concurrency))
  const baseCount = Math.max(1, snapshot?.active_users ?? 0)
  const referencePeak = Math.max(historyPeak, recentPeak / baseCount)
  if (actual && recent.length && referencePeak) api.peakConcurrency = referencePeak
  const curveHours = window.map((h, i) => {
    const usage = manual.usage ?? api.usage ?? standard
    const peak = val('peakConcurrency')
    const reference = h ?? (observed ? history[i % history.length] : undefined)
    return {
      demand: h && original > 0 ? h.demand * usage / original : usage / length,
      concurrency: historyPeak && reference ? peak * reference.concurrency / historyPeak : peak
    }
  })
  const forecastOptions = { rosterMode: options.rosterMode, growthEdits: options.growthEdits, trendWeight: val('trendPct') / 100 }
  const projection = snapshot && (actual || snapshot.plans?.length) ? projectTerms(snapshot, {
    ...forecastOptions, days, dualShare: val('dualShare') / 100, price: manual.priceCny, peakConcurrency: manual.peakConcurrency,
    curve: manual.usage != null || (!live && mode !== 'standard') ? curveHours : undefined,
    fullAllowance: mode === 'standard', weekly: manual.weekly, boostCount: manual.boosts,
    boostRatio: manual.boostPct != null ? manual.boostPct / 100 : undefined
  }) : null
  const roster = projection && projection.personDays > 0 ? projection : null
  if (roster) {
    if (!api.users) api.users = Math.ceil(roster.peakUsers)
    const size = Math.max(1, api.users ?? 0)
    if (live || mode === 'standard') derived.usage = roster.demand * days / roster.personDays
    for (const horizon of [5, 24] as const) {
      const key = `peak${horizon}h` as const
      const measured = Math.max(api[key] ?? 0, rollingPeak(recent, horizon) / baseCount)
      if (measured > 0) api[key] = measured
      derived[key] = rollingPeak(roster.hours, horizon) / size
    }
  }
  const denominator = Math.max(1, api.users ?? 0)
  const percentile = options.percentile ?? 95
  // Forecast bookings independently of the empirical peak. At each target
  // size sample the actual peak roster, not a multiple of the small pool tail.
  const calibrate = (users: number) => {
    if (mode === 'manual') return null
    const headcount = Math.ceil(users * (roster?.peakUsers ?? denominator) / denominator - 1e-9)
    return poolPeaks(snapshot, headcount, days, percentile, roster?.occupancy.map(x => x * users / denominator))
  }
  const usersNow = val('users')
  const model = calibrate(usersNow)
  if (model) {
    api.peak5h = model[5].amount / usersNow
    api.peak24h = model[24].amount / usersNow
    api.peakConcurrency = model[5].slots / usersNow
  }
  function read(key: Field) { return manual[key] ?? api[key] ?? derived[key] ?? defaults[key] }
  for (const horizon of [5, 24] as const) {
    const key = `peak${horizon}h` as const
    const measured = read(key)
    const peak = measured == null ? undefined : Math.max(measured, derived[key] ?? 0)
    if (peak !== undefined) {
      const scale = model ? usersNow : 1
      derived[`reserve${horizon}`] = Math.ceil(peak * scale * (1 + val('buffer') / 100) * val('multiplier') - 1e-9) / scale
    }
  }
  const fields = Object.keys(defaults) as Field[]
  const values = Object.fromEntries(fields.map(k => [k, read(k)])) as Record<Field, number | undefined>
  const invalid = fields.filter(k => {
    const n = values[k]
    if (n === undefined) return !variableFields.includes(k)
    if (k === 'usage' && roster && n === 0 && manual.usage == null) return false
    if (k === 'passRate' && n > 0 && n < 0.000001) return true
    const { min, max, whole } = limits(k)
    return !Number.isFinite(n) || n < min || n > max || (whole && !Number.isInteger(n))
  })
  const usage = values.usage ?? 0
  // Calculate both horizons from the same demand, with independent manual reserve/mix controls.
  function input(horizon: 5 | 24, users = val('users')): ProcurementInput {
    const fit = calibrate(users)
    const peak = (h: 5 | 24) => {
      const field = `peak${h}h` as const
      const calibrated = fit ? fit[h].amount / users : val(field)
      return Math.max(manual[field] ?? calibrated, derived[field] ?? 0)
    }
    const reserve = manual[`reserve${horizon}`] == null && fit
      ? Math.ceil(peak(horizon) * users * (1 + val('buffer') / 100) * val('multiplier') - 1e-9)
      : undefined
    const slots = manual.peakConcurrency != null ? manual.peakConcurrency * users : fit?.[horizon].slots
    const actualPeak = roster ? Math.max(...roster.hours.map(h => h.concurrency)) * users / denominator
      : Math.max(0, ...curveHours.map(h => h.concurrency)) * users
    const slotScale = slots != null && actualPeak > slots ? slots / actualPeak : 1
    return {
      strategy: options.strategy ?? 'profit', queueRate: val('queuePct') / 100, surgeRate: val('surgePct') / 100,
      poolReserve: reserve, poolConcurrency: slots, holdout: fit?.holdout,
      users, days, horizon, considerConcurrency,
      hours: !roster && slotScale < 1 ? curveHours.map(h => ({ ...h, concurrency: h.concurrency * slotScale })) : curveHours,
      forecast: roster?.hours.map(hour => ({
        demand: hour.demand * users / denominator, concurrency: hour.concurrency * users / denominator * slotScale,
        revenue: hour.revenue * users / denominator
      })),
      scenario: source.length ? 'history' : 'standard',
      standardQuota: usage, priceCny: val('priceCny') * days / termDays, discount: val('discount') / 100,
      inspectionCost: val('inspectionCost'), extraCost: val('extraCost'),
      passRate: val('passRate') / 100, usableRate: val('usableRate') / 100,
      multiplier: val('multiplier'), concurrency: val('concurrency'),
      peak5h: peak(5), peak24h: peak(24),
      reservePerUser: reserve != null ? reserve / users : values[`reserve${horizon}`] ?? 0,
      fixed20: get(`fixed20_${horizon}`), extra10: val(`extra10_${horizon}`),
      cheapPrice: val('cheapPrice'), cheapQuota: val('cheapQuota'), cheapDays: val('cheapDays'),
      regularPrice: val('regularPrice'), regularQuota: val('regularQuota'), regularDays: val('regularDays'),
      maxPrice: val('maxPrice'), maxQuota: val('maxQuota'), maxDays: val('maxDays'),
      plusPrice: val('plusPrice'), plusQuota: val('plusQuota'), plusDays: val('plusDays'), plus5h: val('plus5h')
    }
  }
  return { api, derived, values, observed, invalid, input, projection, roster, denominator, model, growth, invalidGrowth, forecastOptions }
}
