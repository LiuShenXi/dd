import type { ProcurementInput } from '@/types/procurement'
import { regularExpense } from './procurementEconomics'

const WEEK = 168
const HISTORY_HOURS = 4 * WEEK
const EPS = 1e-7
// Keep interactive edits bounded for extreme user-entered quotas.
const SEARCH_LIMIT = 128
const EXACT_TRIALS = 100_000
const sum = (a: number, b: number) => a + b
const life = (days: number) => Math.max(1, Math.floor(days * 24))
const batches = (days: number, hours: number) => Math.ceil(hours / life(days))
const units = (amount: number, size: number) => Math.max(0, Math.ceil((amount - EPS) / size))

export interface CheapInventory {
  /** Current usable balance per verified account, after any derating. */
  remaining: number
  hoursLeft: number
  slotsPerAccount?: number
  count: number
}

interface OpeningStock {
  cheap: CheapInventory[]
  firstWeekQuota: number
}

export interface ProcurementPlan {
  regular10: number
  regular20: number
  regularCost: number
  regularCapacity: number
  weeklySurplus: number
  cheapGood: number
  cheapPaid: number
  cheapP95: number
  cheapCost: number
  cheapPeak: number
  cheapPeakP95: number
  /** Accepted new cheap accounts, by day and by week. */
  days: number[]
  weeks: number[]
  maxDay: number
  maxHour: number
  firstDayCheapUsed: number
  firstDayCheapPeak: number
  cheapUsed: number
  regularUsed: number
  utilization: number
  cost: number
  costP95: number
  profit: number
  margin: number
}

export interface ProcurementResult {
  recommended: ProcurementPlan
  cheapest: ProcurementPlan
  strategies: Record<'cash' | 'profit' | 'stability', ProcurementPlan>
  revenue: number
  demand: number
  weeklyDemand: number[]
  reserve: number
  peakDemand: number
  peakConcurrency: number
  requiredConcurrency: number
  minConcurrent: number
  plusCount: number
  plusCost: number
  plus5hCount: number
  plusVolumeCount: number
  only10Count: number
  only10Cost: number
  only20Count: number
  only20Cost: number
  approximate: boolean
}

/** Negative binomial quantile, assuming independent acceptance, never batch survival. */
export function trials95(good: number, passRate: number): number {
  if (good <= 0) return 0
  if (passRate <= 0) return Infinity
  if (passRate >= 1) return good
  if (good === 1) return Math.ceil(Math.log(0.05) / Math.log1p(-passRate))
  if (good / passRate > EXACT_TRIALS) {
    // For giant batches use the conservative binomial lower-tail bound
    // P(X <= k) <= exp(-(mean - k)^2 / (2 * mean)).
    const k = good - 1
    const c = Math.log(20)
    return Math.ceil((k + c + Math.sqrt(c * c + 2 * c * k)) / passRate)
  }

  // Work in logs: p^good alone can underflow well before the mode.
  let trials = good
  let logMass = good * Math.log(passRate)
  let cdf = Math.exp(logMass)
  const logFailure = Math.log1p(-passRate)
  while (cdf < 0.95 - 1e-12) {
    logMass += Math.log(trials / (trials + 1 - good)) + logFailure
    cdf += Math.exp(logMass)
    trials++
  }
  return trials
}

function prepare(input: ProcurementInput) {
  const { days = 28, hours, users, multiplier, scenario, forecast } = input
  if (!Number.isInteger(days) || days < 1 || days > 30) throw new RangeError('测算窗口应为 1 至 30 个整天')
  const duration = days * 24
  if (forecast) {
    if (forecast.length !== duration) throw new RangeError('逐小时预测长度与测算窗口不符')
  } else if (hours.length !== HISTORY_HOURS && hours.length !== duration) {
    throw new RangeError('需要 672 小时或整个测算窗口的用量样本')
  }
  const positive = [input.concurrency, input.cheapQuota, input.regularQuota, input.maxQuota, input.plusQuota,
    input.plus5h, input.usableRate, input.cheapDays, input.regularDays, input.maxDays, input.plusDays]
  if (positive.some(x => !Number.isFinite(x) || x <= 0)) throw new RangeError('并发、额度、兑现率及寿命必须大于零')
  if (!Number.isFinite(input.passRate) || input.passRate < 0 || input.passRate > 1) {
    throw new RangeError('验收通过率应在 0% 至 100% 之间')
  }
  const queueRate = input.queueRate ?? 0
  if (!(queueRate >= 0 && queueRate <= 1)) throw new RangeError('可排队比例应在 0% 至 100% 之间')
  let peakStart = 0
  let peakConcurrency = 0
  if (!forecast) {
    // Preserve the full historical concurrency reference even if replaying
    // only part of the sample. Compare complete weeks for peak-week replay.
    const weekly = Array<number>(Math.max(1, Math.floor(hours.length / WEEK))).fill(0)
    hours.forEach(({ demand, concurrency }, i) => {
      if (i < weekly.length * WEEK) weekly[Math.floor(i / WEEK)] += demand
      peakConcurrency = Math.max(peakConcurrency, concurrency * users)
    })
    peakStart = weekly.indexOf(Math.max(...weekly)) * WEEK
  }
  const weeklyDemand = Array<number>(Math.ceil(duration / WEEK)).fill(0)
  const demand = new Float64Array(duration)
  const busy = new Float64Array(duration)
  let revenue = forecast ? 0 : users * input.priceCny
  let rolling = 0
  let peakRolling = 0
  for (let t = 0; t < duration; t++) {
    if (forecast) {
      // Forecast data already aggregates every active term for this hour.
      const hour = forecast[t]
      if (!hour || !Number.isFinite(hour.demand) || hour.demand < 0 ||
        !Number.isFinite(hour.concurrency) || hour.concurrency < 0 || !Number.isFinite(hour.revenue)) {
        throw new RangeError('逐小时预测数据无效')
      }
      demand[t] = hour.demand * multiplier
      busy[t] = hour.concurrency * (1 - queueRate)
      peakConcurrency = Math.max(peakConcurrency, hour.concurrency)
      revenue += hour.revenue
    } else {
      const hour = hours[scenario === 'peakWeek' ? peakStart + t % WEEK : t % hours.length]
      const volume = scenario === 'standard' ? input.standardQuota / duration : hour.demand
      demand[t] = volume * users * multiplier
      busy[t] = hour.concurrency * users * (1 - queueRate)
    }
    weeklyDemand[Math.floor(t / WEEK)] += demand[t]
    rolling += demand[t] - (t >= WEEK ? demand[t - WEEK] : 0)
    peakRolling = Math.max(peakRolling, rolling)
  }
  peakConcurrency = input.poolConcurrency ?? peakConcurrency
  const requiredConcurrency = peakConcurrency * (1 - queueRate)
  const aligned = [input.regularDays, input.maxDays].every(days => life(days) >= duration || life(days) % WEEK === 0)
  return {
    input, demand, busy, weeklyDemand, peakConcurrency, requiredConcurrency, aligned,
    revenue: revenue * input.discount,
    reserve: input.poolReserve ?? users * input.reservePerUser,
    minConcurrent: units(requiredConcurrency, input.concurrency),
    // With asynchronous replacements, a refill period can straddle two calendar weeks.
    peakWeek: aligned ? Math.max(...weeklyDemand) : peakRolling,
    cost10: input.regularPrice * batches(input.regularDays, duration),
    cost20: input.maxPrice * batches(input.maxDays, duration),
    price: input.cheapPrice + (input.inspectionCost ?? 0),
    quota: input.cheapQuota * input.usableRate
  }
}

type Context = ReturnType<typeof prepare>

interface Lot {
  slotWeight?: number
  until: number
  unit: number
  balance: number
  count: number
}

/** Group equal accounts by purchase hour. Runtime depends on hours, not number of accounts. */
class CheapPool {
  private lots: Lot[] = []
  private resets = new Map<number, Lot[]>()
  balance = 0
  active = 0
  // Equivalent full-concurrency accounts when existing slots differ from new ones.
  capacity = 0
  supplied = 0

  add(lot: Lot) {
    let index = this.lots.length
    while (index > 0 && this.lots[index - 1].until > lot.until) index--
    this.lots.splice(index, 0, lot)
    this.balance += lot.balance
    this.supplied += lot.balance
    this.updateActive(lot, 1)
  }

  private updateActive(lot: Lot, sign: number) {
    const delta = sign * units(lot.balance, lot.unit)
    this.active += delta
    this.capacity += delta * (lot.slotWeight ?? 1)
    if (!this.active) this.capacity = 0
  }

  private remove(lot: Lot) {
    this.balance -= lot.balance
    this.updateActive(lot, -1)
    if (this.active === 0) this.balance = 0
  }

  advance(t: number) {
    while (this.lots.length && this.lots[0].until <= t) this.remove(this.lots.shift()!)
    const resets = this.resets.get(t)
    if (!resets) return
    for (const reset of resets) {
      if (reset.balance > EPS) {
        this.remove(reset)
        this.lots.splice(this.lots.indexOf(reset), 1)
      }
      this.open(t, reset.count, reset.unit, reset.until)
    }
  }

  open(t: number, count: number, unit: number, until: number) {
    const lot = { until, unit, count, balance: count * unit }
    this.add(lot)
    if (until > t + WEEK) {
      const resets = this.resets.get(t + WEEK) ?? []
      resets.push(lot)
      this.resets.set(t + WEEK, resets)
    }
  }

  spend(amount: number) {
    while (this.lots.length && amount > EPS) {
      const lot = this.lots[0]
      const debit = Math.min(amount, lot.balance)
      this.updateActive(lot, -1)
      lot.balance -= debit
      this.balance -= debit
      amount -= debit
      this.updateActive(lot, 1)
      if (lot.balance <= EPS) this.lots.shift()
    }
    if (this.active === 0) this.balance = 0
  }
}

function stablePool(capacity: number, days: number, reservedShare: number) {
  const lifetime = life(days)
  let next = 0
  let emergency = 0
  let surplus = 0
  return {
    refresh(t: number, initialShare: number) {
      if (t !== next) return next
      next = t + Math.min(WEEK, lifetime - t % lifetime)
      emergency = capacity * reservedShare
      surplus = capacity * ((t ? 1 : initialShare) - reservedShare)
      return next
    },
    useReserve(amount: number) {
      const debit = Math.min(amount, emergency)
      emergency -= debit
      return amount - debit
    },
    spend(amount: number) {
      const debit = Math.min(amount, surplus)
      surplus -= debit
      return amount - debit
    }
  }
}

interface Outage {
  start: number
  repeatAt?: number
}

function replay(ctx: Context, a: number, b: number, stock?: OpeningStock, outage?: Outage, end = ctx.demand.length) {
  const { input, demand, busy, reserve, quota } = ctx
  const regularCapacity = a * input.regularQuota + b * input.maxQuota
  const initial = Math.min(regularCapacity, stock?.firstWeekQuota ?? regularCapacity)
  if (initial + EPS < reserve || a + b < ctx.minConcurrent) return null

  const share = regularCapacity ? Math.min(1, reserve / regularCapacity) : 0
  const initialShare = regularCapacity ? Math.max(share, initial / regularCapacity) : 0
  const ten = stablePool(a * input.regularQuota, input.regularDays, share)
  const twenty = stablePool(b * input.maxQuota, input.maxDays, share)
  let pool = new CheapPool()
  for (const { count, remaining, hoursLeft, slotsPerAccount } of stock?.cheap ?? []) {
    if (remaining > EPS && count > 0 && hoursLeft >= 1) {
      pool.add({ count, slotWeight: (slotsPerAccount ?? input.concurrency) / input.concurrency, until: Math.floor(hoursLeft), unit: remaining, balance: remaining * count })
    }
  }

  let cheapGood = 0, cheapPeak = pool.active, maxHour = 0, cheapUsed = 0, regularUsed = 0
  let firstDayCheapUsed = 0, firstDayCheapPeak = pool.active, lost = 0, shortfall = 0, slotGap = 0
  let resumeAt = 0
  const days = Array<number>(Math.ceil(end / 24)).fill(0)
  const weeks = Array<number>(Math.ceil(end / WEEK)).fill(0)
  const lifetime = life(input.cheapDays)
  for (let t = 0; t < end; t++) {
    const next10 = ten.refresh(t, initialShare)
    const next20 = twenty.refresh(t, initialShare)
    const first = next10 <= next20 ? ten : twenty
    const second = first === ten ? twenty : ten
    pool.advance(t)
    if (t === outage?.start || t === outage?.repeatAt) {
      lost += pool.active
      pool = new CheapPool()
      resumeAt = t + input.horizon
    }
    const d = demand[t]
    if (t < resumeAt || (!input.passRate && outage)) {
      slotGap = Math.max(slotGap, busy[t] - (a + b) * input.concurrency)
      const remainder = t < resumeAt ? second.useReserve(first.useReserve(d)) : d
      shortfall += second.spend(first.spend(remainder))
      continue
    }
    if (d <= EPS) continue

    // Spend only unprotected regular balances to cover throughput and volume gaps.
    const overflow = input.considerConcurrency && busy[t] > 0 ? d * (1 - input.concurrency * (pool.active ? pool.capacity : 1) / busy[t]) : 0
    const requested = Math.max(0, d - pool.balance, overflow)
    const used = requested - second.spend(first.spend(requested))
    regularUsed += used
    const cheap = d - used
    if (cheap <= EPS) continue
    const slots = busy[t] * cheap / d / input.concurrency
    const deficit = Math.max(0, cheap - pool.balance)
    pool.spend(cheap)
    // Keep live slots after exhausted accounts are retired, even at an exact quota boundary.
    const newSlots = pool.active ? Math.max(0, Math.ceil(slots - pool.capacity - EPS)) : Math.max(1, Math.ceil(slots - EPS))
    const count = input.considerConcurrency
      ? newSlots + Math.floor((deficit + EPS) / quota)
      : units(deficit, quota)
    if (count) {
      if (!input.passRate) return null
      pool.open(t, count, quota, t + lifetime)
      pool.spend(deficit)
      cheapGood += count
      days[Math.floor(t / 24)] += count
      weeks[Math.floor(t / WEEK)] += count
      maxHour = Math.max(maxHour, count)
    }
    cheapUsed += cheap
    cheapPeak = Math.max(cheapPeak, pool.active, 1)
    if (t < 24) {
      firstDayCheapUsed += cheap
      firstDayCheapPeak = cheapPeak
    }
  }
  const cheapPaid = cheapGood ? Math.ceil(cheapGood / input.passRate - 1e-9) : 0
  const regularCost = a * ctx.cost10 + b * ctx.cost20
  const cheapCost = cheapPaid * ctx.price
  const cost = regularCost + cheapCost + input.extraCost
  const profit = ctx.revenue - cost
  return {
    regular10: a, regular20: b, regularCost, regularCapacity, weeklySurplus: regularCapacity - reserve,
    cheapGood, cheapPaid, cheapCost, cheapPeak, days, weeks, maxDay: Math.max(...days), maxHour,
    firstDayCheapUsed, firstDayCheapPeak, cheapUsed, regularUsed, lost, shortfall, slotGap,
    utilization: pool.supplied ? cheapUsed / pool.supplied : 0,
    cost, profit, margin: ctx.revenue > 0 ? profit / ctx.revenue : 0
  }
}

type Replay = NonNullable<ReturnType<typeof replay>>

function summarize(ctx: Context, result: Replay): ProcurementPlan {
  const { lost: _lost, shortfall: _shortfall, slotGap: _slotGap, ...plan } = result
  const cheapP95 = trials95(plan.cheapGood, ctx.input.passRate)
  return {
    ...plan,
    cheapP95,
    cheapPeakP95: trials95(plan.cheapPeak, ctx.input.passRate),
    costP95: plan.regularCost + cheapP95 * ctx.price + ctx.input.extraCost
  }
}

export function evaluateProcurement(input: ProcurementInput, regular10: number, regular20: number, inventory: CheapInventory[] = []) {
  const capacity = regular10 * input.regularQuota + regular20 * input.maxQuota
  return replayStock(input, regular10, regular20, { cheap: inventory, firstWeekQuota: capacity })
}

// The opening purchase uses actual aggregate regular balance. No regular
// quota is renewed or projected beyond today. Slot coverage is checked by
// the caller against live inventory before entering this replay.
export function openingDay(input: ProcurementInput, stock: OpeningStock) {
  const ctx = prepare(input)
  // Existing low-slot lots must never create a purchase if regular surplus
  // already covers the day. Their use is optional and reserve slots are checked above.
  if (ctx.reserve + ctx.demand.slice(0, 24).reduce(sum, 0) <= stock.firstWeekQuota + EPS) return 0
  const count = Math.max(1, ctx.minConcurrent)
  const quota = Math.max(1, stock.firstWeekQuota / count)
  return replay({ ...ctx, input: { ...input, regularQuota: quota } }, count, 0, stock, undefined, 24)?.cheapGood
}

export function replayStock(input: ProcurementInput, regular10: number, regular20: number, stock: OpeningStock) {
  const ctx = prepare(input)
  const result = replay(ctx, regular10, regular20, stock)
  return result && summarize(ctx, result)
}

// Enumerate regular mixes from the reserve floor up to full regular coverage.
// Past that point no additional account can save any cheap purchases. Uniform
// strides only apply when an axis exceeds the interactive search budget.
function optimize(ctx: Context) {
  const { input, reserve, minConcurrent, peakWeek, cost10, cost20 } = ctx
  const min10 = (b: number, spare: number) => Math.max(
    minConcurrent - b,
    units(reserve + spare - b * input.maxQuota, input.regularQuota)
  )
  const max20 = Math.max(minConcurrent, units(reserve + peakWeek, input.maxQuota))
  const lower = !input.passRate && ctx.aligned ? peakWeek : 0
  const operating = (p: Replay) => regularExpense(input, p.regular10, p.regular20) + p.cheapCost + input.extraCost
  // A regular-only plan with the reserve intact is always feasible.
  let stability = replay(ctx, min10(0, peakWeek), 0)!
  let profit = stability
  let cash = stability
  let approximate = false

  function consider(a: number, b: number) {
    const fixed = a * cost10 + b * cost20 + input.extraCost
    const expense = regularExpense(input, a, b) + input.extraCost
    // Cheap accounts can span several weeks, but never supply more than
    // one full allowance per reset. This gives a safe lower bound on cost.
    let floor = 0
    if (ctx.aligned) {
      const surplus = a * input.regularQuota + b * input.maxQuota - reserve
      const shortage = ctx.weeklyDemand.reduce((s, d) => s + Math.max(0, d - surplus), 0)
      if (shortage > EPS && input.passRate) {
        const resets = Math.min(ctx.weeklyDemand.length, Math.ceil(life(input.cheapDays) / WEEK))
        floor = units(shortage, ctx.quota * resets) * ctx.price / input.passRate
      }
    }
    if (fixed + floor > cash.cost + EPS && expense + floor > operating(profit) + EPS &&
      (floor > 0 || expense > operating(stability) + EPS)) return

    const plan = replay(ctx, a, b)
    if (!plan) return
    const expenseNow = operating(plan)
    const cheaper = (other: Replay) => expenseNow < operating(other) - EPS ||
      (Math.abs(expenseNow - operating(other)) <= EPS && plan.cost < other.cost)
    if (plan.cost < cash.cost || (plan.cost === cash.cost && cheaper(cash))) cash = plan
    if (cheaper(profit)) profit = plan
    if (!plan.cheapGood && cheaper(stability)) stability = plan
  }

  function scan(from: number, to: number, visit: (n: number) => void) {
    const steps = Math.min(to - from, SEARCH_LIMIT)
    if (to - from > SEARCH_LIMIT) approximate = true
    for (let i = 0; i < steps; i++) visit(from + Math.floor((to - from) * i / steps))
    visit(to)
  }
  scan(0, max20, b => scan(min10(b, lower), min10(b, peakWeek), a => consider(a, b)))
  const strategies = { cash: summarize(ctx, cash), profit: summarize(ctx, profit), stability: summarize(ctx, stability) }
  let recommended = strategies[input.strategy ?? 'profit']

  // Fixed quantities remain explicit overrides. The three automatic reference
  // plans stay visible so the operator can compare the cost of those choices.
  if (input.fixed20 != null || input.extra10) {
    const b = input.fixed20 ?? recommended.regular20
    let a = input.fixed20 == null ? recommended.regular10 : min10(b, lower)
    if (input.fixed20 != null && !input.passRate && !ctx.aligned) {
      let high = min10(b, peakWeek)
      while (a < high) {
        const mid = Math.floor((a + high) / 2)
        if (replay(ctx, mid, b)) high = mid
        else a = mid + 1
      }
    }
    recommended = summarize(ctx, replay(ctx, a + (input.extra10 ?? 0), b)!)
  }
  return { strategies, cheapest: strategies.cash, recommended, approximate }
}

function peakPerRefill(demand: Float64Array, days: number) {
  const lifetime = life(days)
  let volume = 0
  let peak = 0
  for (let t = 0; t < demand.length; t++) {
    if (t % lifetime % WEEK === 0) volume = 0
    volume += demand[t]
    peak = Math.max(peak, volume)
  }
  return peak
}

export function calculateProcurement(input: ProcurementInput): ProcurementResult {
  const ctx = prepare(input)
  const { weeklyDemand, revenue, reserve, peakConcurrency, requiredConcurrency, minConcurrent } = ctx
  const only10Count = Math.max(minConcurrent, units(peakPerRefill(ctx.demand, input.regularDays), input.regularQuota))
  const only20Count = Math.max(minConcurrent, units(peakPerRefill(ctx.demand, input.maxDays), input.maxQuota))
  const factor = input.users * input.multiplier
  const peakDemand = (input.horizon === 5 ? input.peak5h : input.peak24h) * factor
  const plus5hCount = units(input.peak5h * factor, Math.min(input.plusQuota, input.plus5h))
  const windowQuota = Math.min(input.plusQuota, input.plus5h * Math.ceil(input.horizon / 5))
  const plusVolumeCount = units(reserve, windowQuota)
  const plusCount = Math.max(plus5hCount, plusVolumeCount, minConcurrent)
  return {
    ...optimize(ctx),
    revenue, demand: weeklyDemand.reduce(sum, 0), weeklyDemand, reserve,
    peakDemand, peakConcurrency, requiredConcurrency, minConcurrent,
    plusCount, plusCost: plusCount * batches(input.plusDays, ctx.demand.length) * input.plusPrice, plus5hCount, plusVolumeCount,
    only10Count, only10Cost: only10Count * ctx.cost10,
    only20Count, only20Cost: only20Count * ctx.cost20
  }
}

// Paired outages leave one hour for new purchases. Exclude windows which
// refresh either regular group before the second outage ends.
function outageWindows(ctx: Context, plan: ProcurementPlan, paired = false) {
  const { horizon, regularDays, maxDays } = ctx.input
  const span = paired ? 2 * horizon + 1 : horizon
  const refills = (t: number, days: number) => {
    const age = t % life(days)
    return age + span > life(days) || age % WEEK + span > WEEK
  }
  let windows = 0, failedWindows = 0, maxShortfall = 0, maxSlotGap = 0
  let maxLost = 0, maxGood = 0, maxExtraCost = 0
  for (let t = 0; t + span <= ctx.demand.length; t++) {
    if (paired && ((plan.regular10 && refills(t, regularDays)) ||
      (plan.regular20 && refills(t, maxDays)))) continue
    const r = replay(ctx, plan.regular10, plan.regular20, undefined,
      { start: t, repeatAt: paired ? t + horizon + 1 : undefined })!
    windows++
    maxLost = Math.max(maxLost, r.lost)
    maxGood = Math.max(maxGood, r.cheapGood)
    maxExtraCost = Math.max(maxExtraCost, r.cost - plan.cost)
    maxShortfall = Math.max(maxShortfall, r.shortfall)
    maxSlotGap = Math.max(maxSlotGap, r.slotGap)
    if (r.shortfall > EPS || r.slotGap > EPS) failedWindows++
  }
  return { maxLost, maxGood, maxExtraCost, failedWindows, windows, maxShortfall, maxSlotGap }
}

// Synchronized replay of the last observed calendar week, excluded from
// fitting the peak envelope. It is a stress case, not a failure probability.
export function replayValidation(input: ProcurementInput, plan: ProcurementPlan) {
  const history = input.holdout
  if (!history || history.length < input.horizon) return null
  return outageWindows({
    ...prepare(input),
    demand: Float64Array.from(history, h => h.demand * input.multiplier),
    busy: Float64Array.from(history, h => h.concurrency * (1 - (input.queueRate ?? 0)))
  }, plan)
}

export function stressProcurement(input: ProcurementInput, plan: ProcurementPlan) {
  const ctx = prepare(input)
  const single = outageWindows(ctx, plan)
  const repeated = outageWindows(ctx, plan, true)
  const surge = 1 + (input.surgeRate ?? 0.2)
  const spike = outageWindows({
    ...ctx,
    demand: ctx.demand.map(n => n * surge),
    busy: ctx.busy.map(n => n * surge)
  }, plan)
  const holdout = replayValidation(input, plan)

  // With on-demand replacements, a lower acceptance rate or lifetime
  // changes the cash requirement even when no user sees an outage.
  const passRate = Math.min(input.passRate, 0.3)
  const cheapDays = Math.max(1 / 24, input.cheapDays / 2)
  function replenish(edits: Partial<ProcurementInput>) {
    const r = replay({ ...ctx, input: { ...input, ...edits } }, plan.regular10, plan.regular20)!
    return { good: r.cheapGood, paid: r.cheapPaid, cost: r.cost, delta: r.cost - plan.cost }
  }
  return {
    ...single, repeated, spike, holdout, passRate, cheapDays, surge,
    screening: replenish({ passRate }), earlyLoss: replenish({ cheapDays })
  }
}
