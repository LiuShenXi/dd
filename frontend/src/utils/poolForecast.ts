import type { ForecastHour, PoolPlan, PoolSubscription, ProcurementHour, ProcurementSnapshot } from '@/types/procurement'

import { projectedTerms, type RosterOptions } from './procurementRoster'

const HOUR = 3600000
const WEEK = 168
const fraction = (n: number) => Math.max(0, Math.min(1, n))
const sum = (a: number, b: number) => a + b
const volume = (hours: { demand: number }[]) => hours.reduce((total, h) => total + h.demand, 0)

export function rollingPeak(hours: ProcurementHour[], width: number) {
  let peak = 0, rolling = 0
  hours.forEach((h, i) => {
    rolling += h.demand - (hours[i - width]?.demand ?? 0)
    peak = Math.max(peak, rolling)
  })
  return peak
}

export function slotLimit(plan: PoolPlan) {
  // Zero is the server's explicit unlimited setting. Only missing limits
  // should fall back to the tier's historical default.
  if (plan.concurrency != null && plan.concurrency >= 0) return plan.concurrency
  return plan.code === 'four_seat' || (plan.dual && plan.code !== 'two_seat') ? 2 : 3
}

type Boundary = { at: number; people: number; slots: number }

function addInterval(events: Boundary[], start: number, end: number, slots: number, people = 1) {
  events.push({ at: start, people, slots }, { at: end, people: -people, slots: -slots })
}

function simultaneous(events: Boundary[]) {
  // Terms are half open: a renewal at the exact expiry instant is one seat.
  events.sort((a, b) => a.at - b.at || a.people - b.people)
  let people = 0, slots = 0, peakUsers = 0, peakSlots = 0
  for (const event of events) {
    people += event.people
    slots += event.slots
    peakUsers = Math.max(peakUsers, people)
    peakSlots = Math.max(peakSlots, slots)
  }
  return { peakUsers, peakSlots }
}

function addLoad(target: ProcurementHour, partial: Map<ProcurementHour, Boundary[]>, start: number, end: number, load: number) {
  if (load <= 0) return
  if (end - start === 1) {
    target.concurrency += load
    return
  }
  // Only start, expiry and reset hours need a separate activity timeline.
  const events = partial.get(target) ?? []
  addInterval(events, start, end, load)
  partial.set(target, events)
}

export interface ForecastOptions extends RosterOptions {
  trendWeight?: number
  days: number
  dualShare?: number
  price?: number
  // Scenario curves are per full subscriber. Live projections use personal
  // rates, scheduled resets and each term's actual remaining entitlements.
  curve?: ProcurementHour[]
  fullAllowance?: boolean
  weekly?: number
  boostCount?: number
  boostRatio?: number
  peakConcurrency?: number
}
type Profile = { hours: number; dayHours: number; day: number; week: number }
export interface PlanRollup {
  plan: PoolPlan
  active: number
  starts: number
  ends: number
  personDays: number
  usage: number
  revenue: number
}

export function projectTerms(data: ProcurementSnapshot, options: ForecastOptions) {
  const now = Date.parse(data.as_of)
  const length = options.days * 24
  const offset = (iso: string) => (Date.parse(iso) - now) / HOUR
  const terms = projectedTerms(data, options.days, options)
  const recent = data.recent_hours ?? []
  const total = volume(recent)
  const profiles = new Map<number, Profile>()
  let exposure = 0
  const past = Array<number>(WEEK).fill(0)
  // A migrated term's observed start can be later than its contract start.
  // Merge only the observed intervals, including terms that have since ended.
  const observations = terms.map(term => {
    const end = Math.min(0, offset(term.expires_at))
    const start = Math.max(-WEEK, offset(term.starts_at), end - term.observed_hours)
    return { term, start, end }
  }).filter(t => t.start < t.end).sort((a, b) => a.start - b.start)
  const through = new Map<number, number>()
  for (const { term, start, end } of observations) {
    const p = profiles.get(term.member) ?? { hours: 0, dayHours: 0, day: 0, week: 0 }
    // Each debit is attributed to a unique contract in the ledger. Count
    // all debits but only one person-hour when contract intervals overlap.
    p.day += term.usage_24h
    p.week += term.usage_7d
    profiles.set(term.member, p)
    const from = Math.max(start, through.get(term.member) ?? -WEEK)
    if (from >= end) continue
    through.set(term.member, end)
    for (let h = Math.floor(from); h < end; h++) {
      past[WEEK + h] += Math.min(end, h + 1) - Math.max(h, from)
    }
    p.hours += end - from
    p.dayHours += Math.max(0, end - Math.max(from, -24))
    exposure += end - from
  }
  const mean = exposure ? total / exposure : 0
  const peakSlots = recent.reduce((peak, h, i) => Math.max(peak, h.concurrency / Math.max(1, past[i])), 0)
  // Estimate the hour-of-week with one day's pooled hour-of-day as a
  // prior. Weight observations by paid hours, including idle subscribers.
  const byHour = Array.from({ length: 24 }, () => ({ demand: 0, slots: 0, people: 0 }))
  recent.forEach((hour, i) => {
    const bin = byHour[i % 24]
    bin.people += past[i] || 0
    bin.demand += hour.demand
    bin.slots += hour.concurrency
  })
  const shape = past.map((exposed, i) => {
    const bin = byHour[i % 24]
    const typical = bin.people / 7
    const hours = typical + exposed
    const weekly = recent[i]
    const demand = mean && hours ? (bin.demand / 7 + (weekly?.demand ?? 0)) / hours / mean : 1
    const slots = total && hours ? (bin.slots / 7 + (weekly?.concurrency ?? 0)) / hours : peakSlots
    return { demand, slots }
  })
  const norm = volume(shape) / WEEK || 1
  const slotPeak = Math.max(...shape.map(h => h.slots))
  const averageQuota = data.weekly_quota || 1
  function rateOf(term: PoolSubscription) {
    const p = profiles.get(term.member)
    const cycle = Math.max(1, term.cycle_days) * 24
    const fallback = mean > 0 ? mean * term.weekly_quota / averageQuota : term.weekly_quota / cycle
    if (!p?.hours) return fallback
    // Blend short and long trends. With little observation, use a cohort
    // prior so a new account's first large request isn't extrapolated 168x.
    const long = p.week / p.hours
    const dailyWeight = fraction(options.trendWeight ?? 0.4) * fraction(p.dayHours / 24)
    const trend = dailyWeight * p.day / (p.dayHours || 1) + (1 - dailyWeight) * long
    const confidence = fraction(p.hours / 24)
    return confidence * trend + (1 - confidence) * fallback
  }

  const hours: ForecastHour[] = Array.from({ length }, () => ({ demand: 0, concurrency: 0, revenue: 0 }))
  const groups = new Map<number, ProcurementHour[]>()
  const rollups = new Map<string, PlanRollup>()
  const planKey = (p: PoolPlan) => [p.group_id, p.plan_id, p.dual].join('-')
  function row(plan: PoolPlan) {
    const key = planKey(plan)
    if (!rollups.has(key)) rollups.set(key, { plan, active: 0, starts: 0, ends: 0, personDays: 0, usage: 0, revenue: 0 })
    return rollups.get(key)!
  }
  for (const plan of data.plans ?? []) row(plan)
  const occupancy = Array<number>(length).fill(0)
  const roster: Boundary[] = []
  const partial = new Map<ProcurementHour, Boundary[]>()
  const scheduled = new Map<number, number>()
  const cold = new Set<number>()
  let unknown = 0, untracked = 0, unlimited = false
  for (const term of terms) {
    const start = offset(term.starts_at), end = offset(term.expires_at)
    // Do not count overlapping renewal records for the same member twice.
    const from = Math.max(start, scheduled.get(term.member) ?? 0)
    const until = Math.min(end, length)
    if (!(until > from)) continue
    scheduled.set(term.member, until)
    const weight = term.weight ?? 1
    const summary = row(term)
    if (!from) summary.active += weight
    else summary.starts += weight
    if (end <= length) summary.ends += weight
    if (!term.history_complete && !from) untracked++
    if (term.remaining == null && !from) unknown++
    if (!term.estimated && (profiles.get(term.member)?.hours ?? 0) < 24) cold.add(term.member)
    if (!groups.has(term.group_id)) groups.set(term.group_id, Array.from({ length }, () => ({ demand: 0, concurrency: 0 })))
    const group = groups.get(term.group_id)!
    const price = options.price ?? term.price_cny * (term.dual ? (options.dualShare ?? 0.5) * 2 : 1)
    const termHours = Math.max(1, term.duration_days * 24)
    const cycle = Math.max(1, term.cycle_days) * 24
    const weekly = options.weekly ?? term.weekly_quota
    const grant = weekly * (options.boostRatio ?? term.boost_ratio)
    const full = weekly / cycle + grant * (options.boostCount ?? term.boost_count) / termHours
    const rate = rateOf(term)
    const slots = slotLimit(term)
    if (slots === 0) unlimited = true
    let slotEstimate = slots
    let balance = Math.max(0, term.remaining ?? weekly)
    let boosts = Math.max(0, term.boost_remaining) * grant
    // A null reset on a live subscription means no further cycle is due.
    let reset = term.next_reset_at ? offset(term.next_reset_at) : start > 0 ? start + cycle : Infinity
    if (reset <= from) {
      balance = weekly
      reset += (Math.floor((from - reset) / cycle) + 1) * cycle
    }
    for (let h = Math.floor(from); h < until; h++) {
      let cursor = Math.max(from, h)
      const stop = Math.min(until, h + 1)
      const duration = stop - cursor
      const curve = options.curve?.[h]
      const requested = curve?.demand ?? (options.fullAllowance ? full : rate * shape[h % WEEK].demand / norm)
      const hourlySlots = shape[h % WEEK].slots
      const observed = curve?.concurrency ?? (options.peakConcurrency == null ? hourlySlots
        : slotPeak ? options.peakConcurrency * hourlySlots / slotPeak : options.peakConcurrency)
      const concurrency = slots ? Math.min(slots, observed) : observed
      if (!slots) slotEstimate = Math.max(slotEstimate, observed)
      let used = 0
      while (cursor < stop) {
        if (cursor >= reset) { balance = weekly; reset += cycle }
        const next = Math.min(stop, reset)
        let amount = requested * (next - cursor)
        if (!curve && !options.fullAllowance) {
          const base = Math.min(balance, amount)
          const extra = Math.min(boosts, amount - base)
          amount = base + extra
          balance -= base
          boosts -= extra
        }
        if (amount > 0) {
          used += amount * weight
          addLoad(hours[h], partial, cursor, next, concurrency * weight)
          addLoad(group[h], partial, cursor, next, concurrency * weight)
        }
        cursor = next
      }
      const revenue = weight * price * duration / termHours
      occupancy[h] += duration * weight
      hours[h].demand += used
      hours[h].revenue += revenue
      group[h].demand += used
      summary.personDays += duration * weight / 24
      summary.revenue += revenue
      summary.usage += used
    }
    addInterval(roster, from, until, slotEstimate * weight, weight)
  }
  for (const [hour, events] of partial) hour.concurrency += simultaneous(events).peakSlots
  const peak = simultaneous(roster)
  const personDays = occupancy.reduce(sum, 0) / 24
  return {
    hours, groups, rows: [...rollups.values()], occupancy, personDays, peakUsers: peak.peakUsers, unknown, cold: cold.size, untracked,
    fullSlots: Math.max(0, Math.ceil(peak.peakSlots - 1e-9)), unlimited, demand: volume(hours), peakSlots, exposure,
    revenue: hours.reduce((n, h) => n + h.revenue, 0)
  }
}
export type PoolProjection = ReturnType<typeof projectTerms>
