export type ProcurementScenario = 'history' | 'peakWeek' | 'standard'
export interface ProcurementHour {
  demand: number
  concurrency: number
}

export interface ForecastHour extends ProcurementHour {
  revenue: number
}

export interface ProcurementInput {
  strategy?: ProcurementStrategy
  queueRate?: number
  surgeRate?: number
  holdout?: ProcurementHour[]
  poolReserve?: number
  poolConcurrency?: number
  days?: number
  forecast?: ForecastHour[]
  users: number
  priceCny: number
  discount: number
  extraCost: number
  passRate: number
  inspectionCost?: number
  horizon: 5 | 24
  reservePerUser: number
  concurrency: number
  considerConcurrency: boolean
  multiplier: number
  usableRate: number
  scenario: ProcurementScenario
  hours: ProcurementHour[]
  standardQuota: number
  peak5h: number
  peak24h: number
  cheapPrice: number
  cheapQuota: number
  cheapDays: number
  regularPrice: number
  regularQuota: number
  regularDays: number
  maxPrice: number
  maxQuota: number
  maxDays: number
  plusPrice: number
  plusQuota: number
  plusDays: number
  plus5h: number
  fixed20?: number
  extra10?: number
}

export interface ProcurementAccount {
  recover_at?: string | null
  estimated_weekly?: boolean
  estimated_5h?: boolean
  weekly_cost?: number
  cost_5h?: number
  group_ids?: number[]
  shared?: boolean
  other_cost_24h?: number
  other_cost_7d?: number
  selected_cost_24h?: number
  selected_cost_7d?: number
  id: number
  kind: 'plus' | '10x' | '20x' | 'unknown' | 'cpa'
  plan: string
  available: boolean
  reason: string
  concurrency: number
  weekly_quota: number | null
  remaining_weekly: number | null
  remaining_5h: number | null
  used_weekly_percent: number | null
  used_5h_percent: number | null
  created_at: string
  expires_at: string | null
  first_used_at: string | null
  last_used_at: string | null
  observed_at: string | null
  weekly_reset_at: string | null
  reset_5h_at: string | null
}

export interface PoolPlan {
  concurrency?: number
  plan_id: number
  group_id: number
  code: string
  name: string
  dual: boolean
  price_cny: number
  weekly_quota: number
  duration_days: number
  cycle_days: number
  boost_count: number
  boost_ratio: number
}

export interface PoolSubscription extends PoolPlan {
  member: number
  starts_at: string
  expires_at: string
  next_reset_at: string | null
  remaining: number | null
  boost_remaining: number
  usage_24h: number
  usage_7d: number
  observed_hours: number
  history_complete: boolean
}

export type ProcurementStrategy = 'profit' | 'cash' | 'stability'
export type RosterMode = 'booked' | 'business' | 'steady'
export interface ProcurementTrace {
  group_id: number
  coverage: number[]
  quarters?: number[]
  demand: number[]
  concurrency: number[]
}
export interface ProcurementGrowth {
  group_id: number
  code: string
  dual: boolean
  expired: number
  renewed: number
  joined: number
  days: number
}
export interface ProcurementLifecycle {
  id: number
  kind: string
  created_at: string
  first_used_at: string | null
  last_used_at: string | null
  ended_at: string | null
  failed: boolean
}
export interface ProcurementSnapshot {
  traces?: ProcurementTrace[]
  growth?: ProcurementGrowth[]
  lifecycle?: ProcurementLifecycle[]
  profile_type?: 'gpt_carpool'
  duration_days?: number
  groups?: { id: number; name: string }[]
  plans?: PoolPlan[]
  subscriptions?: PoolSubscription[]
  usage_24h?: number
  usage_7d?: number
  recent_hours?: ProcurementHour[]
  as_of: string
  group_id: number
  active_users: number
  price_cny: number
  weekly_quota: number
  boost_count: number
  boost_ratio: number
  sample_start: string
  sample_end: string
  sample_users: number
  sample_days: number
  person_days: number
  requests: number
  history_complete: boolean
  hours: ProcurementHour[]
  peak_5h: number
  peak_24h: number
  accounts: ProcurementAccount[]
}

export const offers = ['cheap', 'regular', 'max', 'plus'] as const
export type Offer = typeof offers[number]
export type AccountChoices = Record<number, {
  channel?: string
  recoverAt?: string
  five?: number
  offer?: Offer | 'skip'
  quota?: number
  slots?: number
  remaining?: number
  days?: number
}>
export type StockOverrides = Partial<Record<Offer, {
  count?: number
  balance?: number
  days?: number
  concurrency?: number
}>>
