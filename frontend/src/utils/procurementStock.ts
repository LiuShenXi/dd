import type { AccountChoices, Offer, ProcurementInput, ProcurementSnapshot, StockOverrides } from '@/types/procurement'
import { offers } from '@/types/procurement'
import type { Overrides } from './procurementInputs'
import { regularExpense } from './procurementEconomics'
import { automaticOffer, survival } from './procurementLife'
import { openingDay, type CheapInventory, type ProcurementResult } from './procurement'

interface Holding {
  count: number
  balance: number
  concurrency: number
  days: number
}
const empty = (): Holding => ({ count: 0, balance: 0, concurrency: 0, days: 0 })

export function inventory(snapshot: ProcurementSnapshot | undefined, input: ProcurementInput,
  manual: Overrides, choices: AccountChoices, overrides: StockOverrides) {
  const automatic = { cheap: empty(), regular: empty(), max: empty(), plus: empty() }
  const now = Date.parse(snapshot?.as_of ?? '')
  const capacity = { cheap: 0, regular: 0, max: 0, plus: 0 }
  let cheap: CheapInventory[] = []
  const life = survival(snapshot, choices)
  const accounts = (snapshot?.accounts ?? []).map(a => {
    const choice = choices[a.id]
    const offer = choice?.offer ?? automaticOffer(a)
    const expiry = a.expires_at ? (Date.parse(a.expires_at) - now) / 86400000 : undefined
    const limited = ['quota_5h', 'quota_7d', 'rate_limited', 'cooldown', 'overloaded'].includes(a.reason)
    // Legacy snapshots can supply a single reset. An explicit null in a new
    // snapshot means that at least one blocking condition has no known end.
    const reported = a.recover_at !== undefined ? a.recover_at
      : a.reason === 'quota_7d' ? a.weekly_reset_at : a.reason === 'quota_5h' ? a.reset_5h_at : null
    // A manual estimate fills an unknown release only. A new server reading
    // always replaces it. No override can revive disabled or expired stock.
    const needsRecovery = !a.available && limited && !(Date.parse(reported ?? '') > now)
    const manualRecovery = needsRecovery && Date.parse(choice?.recoverAt ?? '') > now
    const recoverAt = manualRecovery ? choice.recoverAt! : reported
    const recoverable = !a.available && limited && Date.parse(recoverAt ?? '') > now
    const editable = a.available || limited
    const estimated = !!(a.estimated_weekly || a.estimated_5h)
    const provisional = a.kind === '10x' && !choice?.offer
    const shortLived = offer === 'cheap' || offer === 'plus'
    const residual = shortLived ? (manual[`${offer}Days`] ?? life.remaining(a, offer) ?? input[`${offer}Days`]) : expiry
    const requested = choice?.days ?? residual
    const days = requested == null ? undefined : Math.min(expiry ?? Infinity, requested)
    let balance = choice?.remaining ?? a.remaining_weekly
    let quota = choice?.quota ?? a.weekly_quota
    if (offer && offer !== 'skip') {
      const key = `${offer}Quota` as const
      quota = choice?.quota ?? manual[key] ?? a.weekly_quota ?? input[key]
      if (choice?.remaining === undefined && a.estimated_weekly && a.weekly_cost != null) {
        balance = Math.max(0, quota - a.weekly_cost)
      } else if (choice?.remaining === undefined && a.used_weekly_percent != null &&
          (manual[key] != null || choice?.quota != null || balance == null)) {
        balance = quota * (1 - a.used_weekly_percent / 100)
      }
    }
    const slots = choice?.slots ?? (a.concurrency > 0 ? a.concurrency : input.concurrency)
    // A weekly hold may be received without an estimated total. Even then
    // a confirmed reset can restore the configured quota in the forecast.
    if (balance == null && a.reason === 'quota_7d') balance = 0
    let plusRemaining = a.remaining_5h
    if (offer === 'plus') {
      if (a.estimated_5h && a.cost_5h != null) plusRemaining = Math.max(0, input.plus5h - a.cost_5h)
      else if (a.used_5h_percent != null) plusRemaining = input.plus5h * (1 - a.used_5h_percent / 100)
      if (choice?.five != null) plusRemaining = choice.five
      if (a.reason === 'quota_5h') plusRemaining = 0
    }
    let status = 'ready'
    if (offer === 'skip') status = 'skip'
    else if (!editable) status = a.reason || 'inactive'
    else if (!offer) status = 'classify'
    else if (quota == null || !Number.isFinite(quota) || quota <= 0 || !Number.isInteger(slots) || slots < 1) status = 'missing'
    else if (balance == null || !Number.isFinite(balance) || days == null || !Number.isFinite(days)) status = 'missing'
    else if (balance < 0 || days < 0 || (offer === 'plus' && plusRemaining != null
      && (!Number.isFinite(plusRemaining) || plusRemaining < 0 || plusRemaining > input.plus5h))) status = 'missing'
    else if (!a.available) status = a.reason || 'inactive'
    else if (balance <= 0 || days * 24 < (offer === 'cheap' ? 1 : input.horizon)) status = 'short'
    else {
      const stock = automatic[offer]
      stock.count++
      capacity[offer] += quota
      stock.balance += balance
      stock.concurrency += slots
      stock.days = stock.count === 1 ? days : Math.min(days, stock.days)
      if (offer === 'cheap') cheap.push({
        remaining: balance, hoursLeft: Math.floor(days * 24), count: 1,
        slotsPerAccount: slots === input.concurrency ? undefined : slots
      })
    }
    return { a, offer, quota, slots, plusRemaining, expiry, balance, days, status,
      estimated, provisional, recoverAt, recoverable, editable, needsRecovery, manualRecovery }
  })
  const stock = { ...automatic }
  const effective = { ...automatic }
  const errors: Offer[] = []
  for (const offer of offers) {
    const edit = overrides[offer]
    if (!edit || !Object.values(edit).some(n => n != null)) continue
    const base = automatic[offer]
    const count = edit.count ?? base.count
    const replace = edit.count !== undefined && count !== base.count
    const full = input[`${offer}Quota`] * (offer === 'cheap' ? input.usableRate : 1)
    const balance = edit.balance ?? (replace ? full * count : base.balance)
    const days = edit.days ?? (replace ? input[`${offer}Days`] : base.days)
    const concurrency = edit.concurrency ?? (replace ? input.concurrency * count : base.concurrency)
    if (![count, balance, days, concurrency].every(n => Number.isFinite(n) && n >= 0)
      || !Number.isSafeInteger(count) || !Number.isSafeInteger(concurrency)
      || (count === 0 && balance > 0) || (count > 0 && concurrency < 1)) {
      errors.push(offer)
    }
    effective[offer] = { count, balance, days, concurrency }
    stock[offer] = balance > 0 && days * 24 >= (offer === 'cheap' ? 1 : input.horizon)
      ? { count, balance, days, concurrency } : empty()
    if (replace || !stock[offer].count) capacity[offer] = stock[offer].count * full
    if (offer === 'cheap') {
      cheap = count && stock.cheap.count
        ? [{ remaining: balance / count, hoursLeft: Math.floor(days * 24), count, slotsPerAccount: concurrency / count }] : []
    }
  }
  const missing = accounts.filter(row => ['classify', 'missing'].includes(row.status)).length
  const expiresToday = [stock.regular, stock.max].some(s => s.count > 0 && s.days < 1)
  return { stock, capacity, effective, accounts, cheap, errors, missing, expiresToday,
    survival: life.summaries, lifecycle: life.records }
}

export type Inventory = ReturnType<typeof inventory>

// Reserve and concurrency must be available now. After the first reset retain the
// planned regular capacity. Existing 20x and 10x can substitute for each other.
export function purchases(input: ProcurementInput, plan: ProcurementResult, held: Inventory) {
  if (held.errors.length) return null
  const { regular, max } = held.stock
  const current = regular.balance + max.balance
  const slots = regular.concurrency + max.concurrency
  const target = plan.recommended
  const firstPeriod = !input.passRate || (input.strategy === 'stability' && !target.cheapGood)
    ? Math.min(plan.weeklyDemand[0], target.weeklySurplus) : 0
  const required = Math.max(0, plan.reserve + firstPeriod - current,
    target.regularCapacity - held.capacity.regular - held.capacity.max)
  // Existing accounts may have different slot counts. Compare actual slots
  // to the queue-adjusted target, never reimpose the original peak.
  const count = Math.max(0, Math.ceil((plan.requiredConcurrency - slots - 1e-8) / input.concurrency))
  const custom = input.fixed20 != null || !!input.extra10 || !regular.count && !max.count
  const floor20 = custom ? Math.max(0, target.regular20 - max.count) : 0
  const floor10 = custom ? Math.max(0, target.regular10 - regular.count) : 0
  const end = input.fixed20 != null ? floor20 : Math.max(floor20, count, Math.ceil(required / input.maxQuota))
  if (end > 10000) return null
  let best: { buy10: number; buy20: number; cash: number; cost: number } | undefined
  const batches = (days: number) => Math.ceil((input.days ?? 28) * 24 / Math.max(1, Math.floor(days * 24)))
  for (let buy20 = floor20; buy20 <= end; buy20++) {
    const buy10 = Math.max(floor10, count - buy20,
      Math.ceil((required - buy20 * input.maxQuota - 1e-8) / input.regularQuota))
    const cash = buy10 * input.regularPrice + buy20 * input.maxPrice
    // Compare like-for-like replacements over the full window. The order
    // still displays only today's cash after credits for existing stock.
    const cost = input.strategy === 'cash'
      ? buy10 * input.regularPrice * batches(input.regularDays) + buy20 * input.maxPrice * batches(input.maxDays)
      : regularExpense(input, buy10, buy20)
    if (!best || cost < best.cost || cost === best.cost && cash < best.cash) best = { buy10, buy20, cash, cost }
  }
  if (!best) return null
  const { buy10, buy20, cash } = best
  const firstWeekQuota = current + buy10 * input.regularQuota + buy20 * input.maxQuota
  const good = openingDay(input, { cheap: held.cheap, firstWeekQuota })
  if (good == null) return null
  const paid = good ? Math.ceil(good / input.passRate - 1e-9) : 0
  const firstDayCash = cash + paid * (input.cheapPrice + (input.inspectionCost ?? 0))
  return { buy10, buy20, current, slots, firstWeekQuota, cash, good, paid, firstDayCash }
}
