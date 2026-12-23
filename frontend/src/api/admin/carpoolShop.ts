import { apiClient } from '../client'
import type { CarpoolShopScope, CarpoolShopItem } from '../carpoolShop'

export interface ShopGroups {
  group_id: number
  gemini_group_id: number
}

export interface ShopSettings extends ShopGroups {
  buy_url: string
}

export type ShopPlan = CarpoolShopItem & ShopGroups

export interface ShopBatch extends ShopGroups {
  plan_id: number
  count: number
  expires_in_days: number
}

export interface ShopCode {
  id: number
  plan_id: number
  scope_id: CarpoolShopScope
  plan_name: string
  code_hint: string
  status: 'unused' | 'used' | 'revoked' | 'expired'
  created_at: string
  expires_at: string | null
  used_by: number | null
  used_at: string | null
}

const shop = '/admin/carpool/shop'

export const carpoolShopAPI = {
  async listPlans(): Promise<ShopPlan[]> {
    const { data } = await apiClient.get<{ items: ShopPlan[] | null }>(shop)
    return data.items ?? []
  },

  async save(planId: number, settings: ShopSettings) {
    const { data } = await apiClient.put<{ success: boolean }>(`${shop}/${planId}`, settings)
    if (!data.success) throw new Error('Failed to save carpool shop settings')
  },

  async generate(batch: ShopBatch): Promise<string[]> {
    const { data } = await apiClient.post<{ codes: string[] }>(`${shop}/codes`, batch)
    if (!Array.isArray(data.codes) || !data.codes.length) throw new Error('No codes returned')
    return data.codes
  },

  async listCodes(planId?: number, beforeId?: number): Promise<ShopCode[]> {
    const { data } = await apiClient.get<{ items: ShopCode[] | null }>(`${shop}/codes`, {
      params: { plan_id: planId, before_id: beforeId }
    })
    return data.items ?? []
  },

  async revoke(codeId: number) {
    const { data } = await apiClient.delete<{ success: boolean }>(`${shop}/codes/${codeId}`)
    if (!data.success) throw new Error('Failed to revoke carpool code')
  }
}
