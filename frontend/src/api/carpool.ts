import { apiClient } from './client'
import type { CarpoolBoostStatus, CarpoolDetails } from '@/types/carpool'

export async function getDetails(): Promise<CarpoolDetails> {
  const { data } = await apiClient.get<CarpoolDetails>('/user/carpool/details')
  return data
}

export async function getBoosts(gemini = false): Promise<CarpoolBoostStatus> {
  const { data } = await apiClient.get<CarpoolBoostStatus>(gemini ? '/user/carpool/boosts?scope_id=2' : '/user/carpool/boosts')
  return data
}

export async function claimBoost(idempotencyKey: string, gemini = false): Promise<CarpoolBoostStatus> {
  const { data } = await apiClient.post<CarpoolBoostStatus>(
    gemini ? '/user/carpool/boosts?scope_id=2' : '/user/carpool/boosts',
    {},
    { headers: { 'Idempotency-Key': idempotencyKey } }
  )
  return data
}

export const carpoolAPI = { getDetails, getBoosts, claimBoost }

export default carpoolAPI
