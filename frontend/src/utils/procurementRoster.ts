import type { PoolPlan, PoolSubscription, ProcurementSnapshot, RosterMode } from '@/types/procurement'

const DAY = 86400000
export type GrowthEdits = Record<string, { renewal?: number; joins?: number }>
export interface RosterOptions {
  rosterMode?: RosterMode
  growthEdits?: GrowthEdits
}
export const tierKey = (p: Pick<PoolPlan, 'group_id' | 'code' | 'dual'>) => JSON.stringify([p.group_id, p.code, p.dual])

export function growthRates(snapshot: ProcurementSnapshot, edits: GrowthEdits = {}) {
  const byTier = new Map<string, PoolPlan>()
  for (const plan of [...(snapshot.subscriptions ?? []), ...(snapshot.plans ?? [])]) {
    byTier.set(tierKey(plan), plan)
  }
  return [...byTier].map(([key, plan]) => {
    const observed = snapshot.growth?.find(g => tierKey(g) === key)
    const autoRate = observed?.expired ? 100 * observed.renewed / observed.expired : undefined
    const autoJoins = observed?.days ? 7 * observed.joined / observed.days : 0
    const rate = edits[key]?.renewal ?? autoRate ?? 0
    const joins = edits[key]?.joins ?? autoJoins
    const invalid = !Number.isFinite(rate) || rate < 0 || rate > 100 ||
      !Number.isFinite(joins) || joins < 0 || joins > 10000
    return { plan, key, observed, autoRate, autoJoins, rate, joins, invalid }
  })
}

export type WeightedTerm = PoolSubscription & { weight?: number; estimated?: boolean }

// Generate only unbooked continuations. A cohort's weight is an expectation,
// never a fractional ledger balance. Replenish entitlements on each new term.
export function projectedTerms(snapshot: ProcurementSnapshot, days: number, options: RosterOptions) {
  const mode = options.rosterMode ?? 'booked'
  const now = Date.parse(snapshot.as_of)
  const limit = now + days * DAY
  const terms: WeightedTerm[] = (snapshot.subscriptions ?? []).slice().sort((a, b) => Date.parse(a.starts_at) - Date.parse(b.starts_at))
  if (mode === 'booked') return terms
  const rates = growthRates(snapshot, options.growthEdits)
  const byKey = new Map(rates.map(r => [r.key, r]))
  const live = new Set(terms.filter(t => Date.parse(t.starts_at) <= now && Date.parse(t.expires_at) > now).map(t => t.member))
  const booked = mode === 'steady' ? terms.filter(t => Date.parse(t.starts_at) <= now || live.has(t.member)) : terms
  const result = booked.slice()
  const seen = new Set<number>()
  const nextStart = new Map<number, number>()
  const iso = (stamp: number) => new Date(stamp).toISOString()
  function append(plan: PoolPlan, member: number, at: number, weight: number, until: number, retention: number) {
    while (at < until && at < limit && weight > 0) {
      const end = at + Math.max(1, plan.duration_days) * DAY
      const reset = at + Math.max(1, plan.cycle_days) * DAY
      result.push({ ...plan, member, weight, estimated: true, starts_at: iso(at), expires_at: iso(Math.min(end, until)),
        next_reset_at: reset < end ? iso(reset) : null, remaining: plan.weekly_quota, boost_remaining: plan.boost_count,
        history_complete: true, usage_24h: 0, usage_7d: 0, observed_hours: 0 })
      weight *= retention
      at = end
    }
  }
  for (let i = booked.length - 1; i >= 0; i--) {
    const term = booked[i]
    const end = Date.parse(term.expires_at)
    const next = nextStart.get(term.member) ?? Infinity
    nextStart.set(term.member, Date.parse(term.starts_at))
    if (end <= now || end >= limit || end >= next || seen.has(term.member) && mode !== 'steady') continue
    seen.add(term.member)
    const row = byKey.get(tierKey(term))
    if (!row || (mode === 'business' && row.invalid)) continue
    const retention = mode === 'steady' ? 1 : row.rate / 100
    append(mode === 'steady' ? term : row.plan, term.member, end, retention, next, retention)
  }
  if (mode === 'business') {
    // One weighted cohort at each day's midpoint approximates uniform arrivals.
    let member = -1
    for (const r of rates) {
      if (!r.joins || r.invalid) continue
      for (let day = 0; day < days; day++) append(r.plan, member--, now + (day + 0.5) * DAY, r.joins / 7, Infinity, r.rate / 100)
    }
  }
  return result.sort((a, b) => Date.parse(a.starts_at) - Date.parse(b.starts_at))
}
