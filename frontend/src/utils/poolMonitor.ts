import { offers, type Offer, type ProcurementInput, type ProcurementSnapshot, type StockOverrides } from '@/types/procurement'
import type { Inventory } from './procurementStock'
import { projectTerms } from './poolForecast'
import { defaults } from './procurementInputs'

const HOUR = 3600000
const EPS = 1e-6

interface Source {
  groups: number[]
  offer: Offer
  count: number
  slots: number
  balance: number
  quota: number
  resets: number
  starts: number
  ends: number
  five: number
  initialFive: number
  fiveReset: number
  other: number
}

// Treat a class-level replacement as dedicated stock. Its balance is not
// added to the original account rows and we never invent a reset instant.
function sourcesFor(snapshot: ProcurementSnapshot, held: Inventory, input: ProcurementInput, edits: StockOverrides) {
  const sources: Source[] = []
  const now = Date.parse(snapshot.as_of)
  const offset = (iso?: string | null) => iso && Date.parse(iso) > now
    ? Math.ceil((Date.parse(iso) - now) / HOUR) : Infinity
  const replaced = new Set(offers.filter(o => Object.values(edits[o] ?? {}).some(v => v != null)))
  let uncertain = 0, stale = 0, shared = 0, unconfirmedBalance = 0
  let estimated = 0, provisional = 0, blocked = 0
  for (const row of held.accounts) {
    const { a, offer, days, quota, slots, balance, plusRemaining, status } = row
    if (!row.editable || offer === 'skip' || (offer && replaced.has(offer))) continue
    if (!a.available) blocked++
    // A missing current balance does not erase a known future reset.
    // Model zero spend until that reset and explicitly flag the uncertainty.
    const resets = offset(a.weekly_reset_at ?? (a.reason === 'quota_7d' ? row.recoverAt : undefined))
    const afterResetOnly = balance == null && days != null && resets < days * 24 &&
      quota != null && Number.isFinite(quota) && quota > 0 && Number.isInteger(slots) && slots > 0
    if ((!a.available && !row.recoverable) || !offer || days == null || quota == null ||
      (!afterResetOnly && (status === 'missing' || balance == null))) {
      uncertain++
      // A known weekly reading can still lack a verified channel or
      // lifetime. Show it separately, never spend it in the risk replay.
      if (balance != null && Number.isFinite(balance) && balance > 0) unconfirmedBalance += balance
      continue
    }
    // Accounts expiring sooner than the procurement reserve horizon still
    // serve traffic until expiry. Do not let changing 5h/24h alter monitoring.
    if (!Number.isFinite(days) || days < 1 / 24 || (balance ?? 0) < 0) continue
    if (a.shared) shared++
    if (!a.observed_at || now - Date.parse(a.observed_at) > 24 * HOUR) stale++
    const five = offer === 'plus' ? input.plus5h : Infinity
    const starts = a.available ? 0 : offset(row.recoverAt)
    const reset = offset(a.reset_5h_at ?? (a.reason === 'quota_5h' ? row.recoverAt : undefined))
    if (row.estimated || row.manualRecovery) estimated++
    if (row.provisional) provisional++
    if (afterResetOnly || offer === 'plus' && plusRemaining == null) uncertain++
    sources.push({
      groups: a.group_ids ?? [snapshot.group_id], count: 1, slots, offer,
      balance: Math.min(quota, balance ?? 0), quota, ends: Math.floor(days * 24), starts, resets,
      five, initialFive: offer === 'plus' ? Math.max(0, five - (plusRemaining ?? 0)) : 0,
      fiveReset: reset,
      other: Math.max((a.other_cost_24h ?? 0) / 24, (a.other_cost_7d ?? 0) / 168)
    })
  }
  for (const offer of replaced) {
    const s = held.effective[offer]
    if (!s.count || s.days < 1 / 24 || s.balance <= 0) continue
    sources.push({
      groups: [], count: s.count, slots: s.concurrency, balance: s.balance,
      quota: s.balance, starts: 0, resets: Infinity, ends: Math.floor(s.days * 24), offer,
      five: offer === 'plus' ? input.plus5h * s.count : Infinity,
      initialFive: 0, fiveReset: 0, other: 0
    })
  }
  return { sources, uncertain, stale, shared, unconfirmedBalance, estimated, provisional, blocked, edited: replaced.size > 0 }
}

// Count only the incremental usable credit of confirmed releases, before
// subsequent spending. The same Plus cannot recover its weekly balance
// twice when a 5h and weekly window both end in the next 24 hours.
function headroom(s: Source, h: number) {
  if (h < s.starts || h >= s.ends) return 0
  const balance = h >= s.resets ? s.quota : s.balance
  const cap = h >= s.fiveReset ? s.five : s.five - s.initialFive
  return Math.max(0, Math.min(balance, cap))
}
function recoveries(pool: Source[], horizon: number) {
  let amount = 0, count = 0
  for (const s of pool) {
    const latest = Math.min(horizon, s.ends - 1)
    const released = Math.max(0, headroom(s, latest) - headroom(s, 0))
    if (released > EPS) {
      count += s.count
      amount += released
    }
  }
  return { amount, count }
}

type Schedule = ReturnType<typeof projectTerms>['groups']

// A credit due in the middle of an hour becomes available next hour.
// Consume restricted accounts before shared ones. Each account has one
// physical balance and one slot budget across all the groups it serves.
function simulate(sources: Source[], groups: Schedule, multiplier: number, surge = 1) {
  const pool = sources.map(s => ({ ...s, recent: [] as number[], headroom: 0, free: 0 }))
  pool.sort((a, b) => (a.groups.length || Infinity) - (b.groups.length || Infinity)
    || Math.min(a.ends, a.resets) - Math.min(b.ends, b.resets))
  const queues = [...groups].map(([id, hours]) => ({
    id, hours, gap: 0, busy: 0, need: 0,
    sources: pool.filter(s => !s.groups.length || s.groups.includes(id))
  })).sort((a, b) => a.sources.length - b.sources.length)
  let need = 0, gap = 0, peakSlots = 0, slotGap = 0, other = 0
  let first = -1, firstBusy = -1
  const trend = []
  for (let h = 0; h < 168; h++) {
    for (const s of pool) {
      if (h === s.resets) s.balance = s.quota
      // A confirmed first reset clears its current window. For subsequent
      // hours only the trailing four buckets constrain the next spend.
      if (h === s.fiveReset) s.recent.length = 0
      const used = s.recent.reduce((v, n) => v + n, h < Math.min(5, s.fiveReset) ? s.initialFive : 0)
      const limit = h < s.ends && h >= s.starts ? Math.max(0, Math.min(s.balance, s.five - used)) : 0
      const background = Math.min(limit, s.other)
      other += background
      s.headroom = limit - background
      s.balance -= background
      s.free = s.headroom > EPS ? s.slots : 0
      s.recent.push(background)
      if (s.recent.length > 4) s.recent.shift()
    }
    let busy = 0, missing = 0
    for (const q of queues) {
      let pending = q.hours[h].demand * multiplier * surge
      let slots = q.hours[h].concurrency * surge
      need += pending
      q.need += pending
      busy += slots
      for (const s of q.sources) {
        const assigned = Math.min(s.free, slots)
        slots -= assigned
        s.free -= assigned
        const amount = Math.min(s.headroom, pending)
        pending -= amount
        s.balance -= amount
        s.headroom -= amount
        s.recent[s.recent.length - 1] += amount
        if (pending < EPS && slots < EPS) break
      }
      if (pending > EPS) {
        if (first < 0) first = h
        q.gap += pending
        gap += pending
      }
      if (slots > EPS) {
        if (firstBusy < 0) firstBusy = h
        q.busy = Math.max(q.busy, slots)
        missing += slots
      }
    }
    peakSlots = Math.max(peakSlots, busy)
    slotGap = Math.max(slotGap, missing)
    if ((h + 1) % 24 === 0) trend.push({ need, gap, other, slotGap,
      balance: pool.reduce((n, s) => n + (h + 1 >= s.ends ? 0 : h + 1 === s.resets ? s.quota : s.balance), 0) })
  }
  return { first, firstBusy, need, gap, peakSlots, slotGap, trend, other,
    groups: queues.map(({ id, gap, busy, need }) => ({ id, gap, busy, need })) }
}

interface MonitorOptions {
  forecast?: Omit<Parameters<typeof projectTerms>[1], 'days'>
  stressPct?: number
}
export function monitorPool(snapshot: ProcurementSnapshot, held: Inventory, input: ProcurementInput, edits: StockOverrides,
  options: MonitorOptions = {}) {
  if (snapshot.recent_hours?.length !== 168 || snapshot.usage_24h == null || snapshot.usage_7d == null
      || !snapshot.subscriptions || held.errors.length || !Number.isFinite(input.multiplier) || input.multiplier <= 0
      || !Number.isFinite(input.plus5h) || input.plus5h <= 0) return null
  const projection = projectTerms(snapshot, { ...options.forecast, days: 7 })
  const { sources, ...flags } = sourcesFor(snapshot, held, input, edits)
  const by = (key: 'count' | 'slots') => sources.reduce((n, s) => n + (headroom(s, 0) > EPS ? s[key] : 0), 0)
  const balance = sources.reduce((n, s) => n + s.balance, 0)
  const immediate = sources.reduce((n, s) => n + headroom(s, 0), 0)
  const configured = options.stressPct ?? (input.surgeRate == null ? defaults.surgePct : input.surgeRate * 100)
  const stressPct = Number.isFinite(configured) ? Math.max(0, configured) : defaults.surgePct
  const base = simulate(sources, projection.groups, input.multiplier)
  const stress = simulate(sources, projection.groups, input.multiplier, 1 + stressPct / 100)
  const first = Math.min(...[base.first, base.firstBusy].filter(h => h >= 0))
  const incomplete = flags.edited || flags.estimated > 0 || flags.provisional > 0 ||
    flags.uncertain > 0 || flags.stale > 0 || projection.untracked > 0 ||
    projection.cold > 0 || projection.unknown > 0 || projection.peakSlots === 0 || !snapshot.usage_7d
  const unknown = (!projection.personDays && snapshot.active_users > 0) || (!sources.length && flags.uncertain > 0)
  const risk = !projection.personDays && !snapshot.active_users ? 'idle'
    : unknown ? 'unknown' : first < 24 ? 'critical' : first < 168 ? 'short'
      : 'ok'
  const confidence = unknown ? 'unknown' : incomplete ? 'limited' : 'normal'
  const pace = Math.max(snapshot.usage_24h, snapshot.usage_7d / 7) * input.multiplier
    + sources.reduce((n, s) => n + 24 * s.other, 0)
  return {
    ...flags, risk, confidence, incomplete, first, base, stress, stressPct, projection,
    immediate, recover5: recoveries(sources, 5), recover24: recoveries(sources, 24),
    metered: snapshot.accounts.reduce((sum, a) => sum + (a.selected_cost_7d ?? 0), 0),
    count: by('count'), balance, slots: by('slots'),
    runway: pace > EPS && !unknown ? 24 * balance / pace : null,
    expiring: sources.reduce((n, s) => n + (s.ends <= 24 ? s.count : 0), 0),
    resets: sources.reduce((n, s) => n + (s.resets <= 24 && s.resets < s.ends ? s.count : 0), 0)
  }
}
export type PoolMonitor = NonNullable<ReturnType<typeof monitorPool>>
