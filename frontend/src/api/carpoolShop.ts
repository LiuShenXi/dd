import { isCarpoolBuyURL } from '@/utils/carpoolShop'
import { apiClient } from './client'
import type { CarpoolPlan } from '@/types/carpool'

export type CarpoolShopScope = 1 | 2 | 3

export interface CarpoolShopItem extends Pick<CarpoolPlan,
  'plan_id' | 'code' | 'name' | 'weekly_quota_usd' | 'duration_days' | 'boost_count'> {
  scope_id: CarpoolShopScope
  price_cny: string
  buy_url: string
  blocked_reason?: 'balance' | 'group' | 'plan'
}

export interface CarpoolShopReceipt {
  scope_id: CarpoolShopScope
  plan_id: number
  term_id: number
  plan_name: string
  starts_at: string
  expires_at: string
  renewed: boolean
}

export interface CarpoolShopHistoryItem extends CarpoolShopReceipt {
  used_at: string
  code_hint: string
}

export async function getCarpoolShop() {
  const { data } = await apiClient.get<{
    items: CarpoolShopItem[] | null
    recent?: CarpoolShopHistoryItem[] | null
  }>('/user/carpool/shop')
  return {
    items: (data.items ?? []).filter(item => item.blocked_reason || isCarpoolBuyURL(item.buy_url)),
    recent: (data.recent ?? []).slice(0, 10)
  }
}

export async function redeemCarpoolVoucher(code: string): Promise<CarpoolShopReceipt> {
  const { data } = await apiClient.post<CarpoolShopReceipt>('/user/carpool/shop/redeem', { code })
  return data
}
