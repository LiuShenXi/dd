import type { ProcurementHour, ProcurementSnapshot, ProcurementTrace } from '@/types/procurement'

const WEEK = 168
const DRAWS = 400
type Sample = { five: number; day: number; slots: number }
type Block = { trace: ProcurementTrace; start: number }
type Fit = {
  weekdays: Block[][]
  offset: number
  active: number
  samples: Map<string, Sample[]>
  validation: ProcurementHour[]
}
const cache = new WeakMap<ProcurementSnapshot, Fit | null>()

// Keep a single calendar week outside of the resampling population.
// A complete person-day includes subscribed people with zero activity.
function fit(data: ProcurementSnapshot): Fit | null {
  if (cache.has(data)) return cache.get(data)!
  const weekdays = Array.from({ length: 7 }, () => [] as Block[])
  const validation = data.hours.slice(-WEEK)
  const elapsed = (Date.parse(data.as_of) - Date.parse(data.sample_start)) / 3600000
  const offset = Math.floor(elapsed) % WEEK
  if (!Number.isFinite(offset) || offset < 0 || !data.history_complete || data.hours.length !== WEEK * 4) return null
  let active = 0
  for (const trace of data.traces ?? []) {
    if ([trace.demand, trace.coverage, trace.concurrency].some(a => !a || a.length !== WEEK * 4)) continue
    let used = false
    for (let i = 0; i < WEEK * 3; i += 24) {
      if (!trace.coverage.slice(i, i + 24).every(x => x >= 1 - 1e-6)) continue
      weekdays[i / 24 % 7].push({ trace, start: i })
      if (!used && trace.demand.slice(i, i + 24).some(v => v > 0)) used = true
    }
    if (used) active++
  }
  const model = active && weekdays.every(list => list.length)
    ? { weekdays, offset, active, samples: new Map<string, Sample[]>(), validation } : null
  cache.set(data, model)
  return model
}

function peaks(demand: Float64Array, busy: Float64Array): Sample {
  let five = 0, day = 0, slots = 0, short = 0, long = 0
  for (let i = 0; i < demand.length; i++) {
    short += demand[i] - (i >= 5 ? demand[i - 5] : 0)
    long += demand[i] - (i >= 24 ? demand[i - 24] : 0)
    five = Math.max(short, five)
    day = Math.max(long, day)
    slots = Math.max(slots, busy[4*i], busy[4*i+1], busy[4*i+2], busy[4*i+3])
  }
  return { five, day, slots }
}

// Calendar-day block bootstrap. Aggregate people before taking peaks. The
// same block supplies usage and occupancy, preserving their dependence.
// A fixed seed and cached draws keep a price edit from changing the risk.
function simulate(model: Fit, users: number, days: number, roster?: number[]) {
  const key = users + '/' + days + '/' + (roster?.join(',') ?? '')
  const cached = model.samples.get(key)
  if (cached) return cached
  let seed = 0x149e2f
  function random() {
    seed ^= seed << 13
    seed ^= seed >>> 17
    seed ^= seed << 5
    return (seed >>> 0) / 4294967296
  }
  const length = days * 24
  const demand = new Float64Array(length), busy = new Float64Array(length * 4)
  const counts = model.weekdays.map(list => new Uint32Array(list.length))
  // Draw only the headcount scheduled on that day. Fractional starts and
  // expiries reduce the corresponding hour instead of extending all seats.
  const blocksByDay = []
  for (let start = -(model.offset % 24); start < length; start += 24) {
    const weekday = ((start + model.offset) / 24) % 7
    const begin = Math.max(start, 0), end = Math.min(length, start + 24)
    const size = roster ? Math.ceil(Math.max(...roster.slice(begin, end)) - 1e-9) : users
    if (size > 0) blocksByDay.push({ weekday, begin, end, start, size })
  }
  const samples: Sample[] = []
  for (let iteration = 0; iteration < DRAWS; iteration++) {
    demand.fill(0)
    busy.fill(0)
    for (const { weekday, begin, end, start, size } of blocksByDay) {
      const blocks = model.weekdays[weekday]
      const frequency = counts[weekday]
      frequency.fill(0)
      for (let n = 0; n < size; n++) frequency[Math.floor(random() * blocks.length)]++
      for (let j = 0; j < frequency.length; j++) {
        if (!frequency[j]) continue
        const block = blocks[j]
        for (let t = begin; t < end; t++) {
          const count = frequency[j] * (roster ? roster[t] / size : 1)
          const h = block.start + t - start
          demand[t] += count * block.trace.demand[h]
          const quarters = block.trace.quarters
          if (quarters?.length === WEEK * 16) {
            for (let b = 0; b < 4; b++) busy[t*4+b] += count * quarters[h*4+b]
          } else busy[t*4] += count * block.trace.concurrency[h]
        }
      }
    }
    samples.push(peaks(demand, busy))
  }
  if (model.samples.size >= 24) model.samples.delete(model.samples.keys().next().value!)
  model.samples.set(key, samples)
  return samples
}

export function poolPeaks(data: ProcurementSnapshot | undefined, users: number, days: number, percentile: number, roster?: number[]) {
  if (!data?.traces?.length || !Number.isInteger(users) || users < 1 || users > 10000) return null
  const model = fit(data)
  if (!model) return null
  const samples = simulate(model, users, days, roster)
  // Use the same empirical rank cutoff for all three peaks. Choose the
  // lowest marginal rank whose joint envelope covers the requested draws.
  const sorted = (key: keyof Sample) => samples.map(s => s[key]).sort((a, b) => a - b)
  const five = sorted('five'), day = sorted('day'), slots = sorted('slots')
  const target = Math.ceil(percentile / 100 * samples.length)
  let i = target - 1
  for (; i < samples.length - 1; i++) {
    const covered = samples.filter(s => s.five <= five[i] && s.day <= day[i] && s.slots <= slots[i])
    if (covered.length >= target) break
  }
  return {
    5: { amount: five[i], slots: slots[i] }, 24: { amount: day[i], slots: slots[i] },
    active: model.active, draws: DRAWS,
    holdout: model.validation.map(h => ({ demand: h.demand * users, concurrency: h.concurrency * users }))
  }
}
