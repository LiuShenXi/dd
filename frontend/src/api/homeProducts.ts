/**
 * 首页车次卡片与模型估算 API
 * 公开接口返回真实套餐的价格/额度；管理端接口只读写展示配置（文案、状态、关联套餐）。
 */

import { apiClient } from './client'

export type HomeProductStatus = 'available' | 'pilot' | 'soon' | 'sold_out'

export interface HomeCarpoolTier {
  code: string
  name: string
  seats: number
  price_cny: string
  weekly_quota_usd: string
  duration_days: number
  cycle_days: number
  boost_ratio: string
  boost_count: number
  default_concurrency?: number
}

// 未配置的字段沿用本地化默认文案，显式的空字符串隐藏该项。
export interface HomePageCopy {
  title?: string
  subtitle?: string
  hero_title?: string
  hero_subtitle?: string
  get_started?: string
  go_to_dashboard?: string
  price_tbd?: string
  tier_seats?: string
  tier_price?: string
  tier_quota?: string
  tier_concurrency?: string
  seats?: string
}

export interface HomeProductCopy {
  mark?: string
  name?: string
  tagline?: string
  status_label?: string
  price_unit?: string
  highlight?: string
  highlight_pending?: string
  view_rules?: string
}

export interface HomeProductDisplay {
  enabled: boolean
  status: HomeProductStatus
  rules: string[]
  rules_markdown?: string
  hide_rules?: boolean
  copy?: HomeProductCopy
}

interface HomePageDisplay {
  contact: string
  hide_contact?: boolean
  copy?: HomePageCopy
}

// Combined value of all reward cards for one qualifying invitation.
export interface HomeInviteBoost {
  // Separate from the referrer's boost card totals, only present while the trial is available.
  free_trial_quota_usd?: string
  card_count: number
  trial_total_usd: string
  monthly_min_usd: string
  monthly_max_usd: string
}

export interface HomeProducts extends HomePageDisplay {
  gpt_reset_counts?: { previous_month: number; current_month: number }
  invite_boost?: HomeInviteBoost
  gemini_carpool?: HomeProducts['gpt_carpool']
  dual_carpool?: HomeProducts['gpt_carpool']
  gpt_carpool: HomeProductDisplay & { tiers: HomeCarpoolTier[] }
  claude_weekly: HomeProductDisplay & {
    plan_id: number
    plan_name: string
    price_cny: number | null
    original_price: number | null
    quota_usd: string | null
    rate_multiplier: number | null
    duration_days: number
  }
}

export interface HomeProductsSettings extends HomePageDisplay {
  gemini_carpool: HomeProductDisplay
  dual_carpool: HomeProductDisplay
  gpt_carpool: HomeProductDisplay
  claude_weekly: HomeProductDisplay & { plan_id: number }
}

export interface HomeModelEstimates {
  budget_usd: number
  manual?: boolean
  models: Array<{ model: string; estimated_tokens: number | null }>
}

export interface HomeEstimateSettings {
  automatic: boolean
  models: Array<{ model: string; estimated_tokens: number }>
}

export interface HomeEstimateHistory {
  dates: string[]
  estimates: Record<string, Array<number | null>>
  automatic: HomeModelEstimates['models']
}

const estimateSettingsPath = '/admin/settings/home-model-estimates'

export async function getHomeEstimateSettings(): Promise<HomeEstimateSettings> {
  const { data } = await apiClient.get<HomeEstimateSettings>(estimateSettingsPath)
  return data
}

export async function updateHomeEstimateSettings(settings: HomeEstimateSettings): Promise<HomeEstimateSettings> {
  const { data } = await apiClient.put<HomeEstimateSettings>(estimateSettingsPath, settings)
  return data
}

export async function getHomeEstimateModels(): Promise<string[]> {
  const { data } = await apiClient.get<string[]>(estimateSettingsPath + '/models')
  return data
}

export async function getHomeEstimateHistory(): Promise<HomeEstimateHistory> {
  const { data } = await apiClient.get<HomeEstimateHistory>(estimateSettingsPath + '/history')
  return data
}

export async function getHomeModelEstimates(): Promise<HomeModelEstimates> {
  const { data } = await apiClient.get<HomeModelEstimates>('/home/model-estimates')
  return data
}

export async function getHomeProducts({ includeRules = false } = {}): Promise<HomeProducts> {
  const { data } = await apiClient.get<HomeProducts>('/home/products', {
    params: includeRules ? { include_rules: true } : undefined
  })
  return data
}

export async function getHomeProductsSettings(): Promise<HomeProductsSettings> {
  const { data } = await apiClient.get<HomeProductsSettings>('/admin/settings/home-products')
  return data
}

export async function updateHomeProductsSettings(settings: HomeProductsSettings): Promise<HomeProductsSettings> {
  const { data } = await apiClient.put<HomeProductsSettings>('/admin/settings/home-products', settings)
  return data
}
