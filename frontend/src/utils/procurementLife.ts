import type { AccountChoices, Offer, ProcurementAccount, ProcurementSnapshot } from '@/types/procurement'

const DAY = 86_400_000

// The plan gives a product, not a purchase channel. An unconfirmed 10x
// contributes to normal service but never guarantees emergency coverage.
export function automaticOffer(a: { kind: string }): Offer | undefined {
  if (a.kind === '10x') return 'cheap'
  if (a.kind === '20x') return 'max'
  if (a.kind === 'plus') return 'plus'
}

interface Observation { days: number; failed: boolean }
interface Sample {
  offer: Offer
  channel: string
  events: Observation[]
}

// Kaplan–Meier conditional median of *remaining* days. Accounts observed
// through the cutoff contribute exposure until censoring. Events tied at a
// timestamp precede censoring; do not extrapolate an unidentified median.
function median(events: Observation[], age: number) {
  let i = events.findIndex(e => e.days > age)
  if (i < 0 || events.length - i < 5) return
  let survive = 1
  while (i < events.length) {
    const day = events[i].days
    const atRisk = events.length - i
    let failures = 0
    while (events[i]?.days === day) {
      if (events[i].failed) failures++
      i++
    }
    survive *= 1 - failures / atRisk
    if (survive <= 0.5 + 1e-10) return day - age
  }
}

export function survival(snapshot: ProcurementSnapshot | undefined, choices: AccountChoices) {
  const now = Date.parse(snapshot?.as_of ?? '')
  const samples = new Map<string, Sample>()
  const key = (offer: Offer, channel: string) => offer + '|' + channel
  function add(offer: Offer, channel: string, event: Observation) {
    const id = key(offer, channel)
    if (!samples.has(id)) samples.set(id, { offer, channel, events: [] })
    samples.get(id)!.events.push(event)
  }

  // Never infer a failed acceptance check from an unused or removed login.
  // Only an account with evidence of successful service enters this curve.
  const records = (snapshot?.lifecycle ?? []).map(a => {
    const choice = choices[a.id]
    const channel = choice?.channel?.trim() ?? ''
    const offer = choice?.offer ?? automaticOffer(a)
    const start = Date.parse(a.created_at)
    const end = a.ended_at ? Math.min(Date.parse(a.ended_at), now) : now
    const first = Date.parse(a.first_used_at ?? '')
    const days = (end - start) / DAY
    const failed = !!(a.failed && a.ended_at && Date.parse(a.ended_at) <= now)
    const served = first >= start && first <= end && days > 0
    if (served && offer && offer !== 'skip') {
      add(offer, '', { days, failed })
      if (channel) add(offer, channel, { days, failed })
    }
    return { a, channel, offer, served, failed, days }
  })
  const summaries = Array.from(samples.values(), ({ offer, channel, events }) => {
    events.sort((a, b) => a.days - b.days)
    const failed = events.filter(e => e.failed).length
    return { offer, channel, failed, censored: events.length - failed, median: median(events, 0) }
  })
  function remaining(a: ProcurementAccount, offer: Offer) {
    const age = Math.max(0, (now - Date.parse(a.created_at)) / DAY)
    const channel = choices[a.id]?.channel?.trim()
    const exact = channel && samples.get(key(offer, channel))
    const all = samples.get(key(offer, ''))
    return (exact ? median(exact.events, age) : undefined) ?? (all ? median(all.events, age) : undefined)
  }
  return { records, summaries, remaining }
}

export function measuredDays(snapshot: ProcurementSnapshot | undefined, choices: AccountChoices) {
  const result: Partial<Record<`${Offer}Days`, number>> = {}
  for (const row of survival(snapshot, choices).summaries) {
    // Regular accounts have contractual durations. Only short-lived stock
    // uses an empirical life, with the same manual override as new purchases.
    if (row.channel || !['plus', 'cheap'].includes(row.offer) || row.median == null) continue
    result[`${row.offer}Days`] = Math.max(1 / 24, Math.round(row.median * 24) / 24)
  }
  return result
}
