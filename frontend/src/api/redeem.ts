/**
 * Redeem code API endpoints
 * Handles redeem code redemption for users
 */

import { apiClient } from './client'
import type { PaginatedResponse, RedeemCodeRequest } from '@/types'

export interface RedeemHistoryItem {
  id: number
  code: string
  type: string
  value: number
  status: string
  used_at: string
  created_at: string
  // Notes from admin for admin_balance/admin_concurrency types
  notes?: string
  // Subscription-specific fields
  group_id?: number
  validity_days?: number
  group?: {
    id: number
    name: string
  }
}

/** The currently configured free GPT trial card and the current user's eligibility. */
export interface FreeTrialOffer {
  enabled: boolean
  eligible: boolean
  claimed: boolean
  amount_usd: number
  validity_days: number
  group_id: number
  group_name?: string
}

export interface FreeTrialClaimResult extends FreeTrialOffer {
  subscription_id: number
  expires_at: string
}

export interface FreeTrialSettings {
  enabled: boolean
  group_id: number
  quota_usd: number
  validity_days: number
}

/**
 * Redeem a code
 * @param code - Redeem code string
 * @returns Redemption result with updated balance or concurrency
 */
export async function redeem(code: string): Promise<{
  message: string
  type: string
  value: number
  new_balance?: number
  new_concurrency?: number
}> {
  const payload: RedeemCodeRequest = { code }

  const { data } = await apiClient.post<{
    message: string
    type: string
    value: number
    new_balance?: number
    new_concurrency?: number
  }>('/redeem', payload)

  return data
}

/**
 * Get user's redemption history
 * @returns The requested page of redeemed codes and the total count
 */
export async function getHistory(page = 1, pageSize = 20): Promise<PaginatedResponse<RedeemHistoryItem>> {
  const { data } = await apiClient.get<PaginatedResponse<RedeemHistoryItem>>('/redeem/history', {
    params: { page, page_size: pageSize }
  })
  return data
}

export async function getFreeTrialOffer(): Promise<FreeTrialOffer> {
  const { data } = await apiClient.get<FreeTrialOffer>('/redeem/free-trial')
  return data
}

export async function claimFreeTrial(offer: FreeTrialOffer): Promise<FreeTrialClaimResult> {
  const { amount_usd, validity_days, group_id } = offer
  const { data } = await apiClient.post<FreeTrialClaimResult>('/redeem/free-trial/claim', {
    amount_usd, validity_days, group_id
  })
  return data
}

export async function getFreeTrialSettings(): Promise<FreeTrialSettings> {
  const { data } = await apiClient.get<FreeTrialSettings>('/admin/settings/free-trial')
  return data
}

export async function updateFreeTrialSettings(settings: FreeTrialSettings): Promise<FreeTrialSettings> {
  const { data } = await apiClient.put<FreeTrialSettings>('/admin/settings/free-trial', settings)
  return data
}

export const redeemAPI = {
  redeem,
  getHistory,
  getFreeTrialOffer,
  claimFreeTrial,
  getFreeTrialSettings,
  updateFreeTrialSettings
}

export default redeemAPI
