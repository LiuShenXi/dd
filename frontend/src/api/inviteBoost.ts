import { apiClient } from './client'

export interface InviteBoostSettings {
  enabled: boolean
  card_count: number
  min_amount_usd: number
}

export interface InviteBoostCard {
  id: number
  amount_usd: number
  remaining_usd: number
  created_at: string
  expires_at: string
  claimed_at: string | null
  status: 'available' | 'active' | 'used' | 'expired'
  group_name: string
}

export interface InviteBoostOverview extends InviteBoostSettings {
  cards: InviteBoostCard[]
}

const settingsPath = '/admin/settings/invite-boost'
const cardsPath = '/user/aff/boosts'

export const inviteBoostAPI = {
  async getSettings() {
    const { data } = await apiClient.get<InviteBoostSettings>(settingsPath)
    return data
  },
  async updateSettings(settings: InviteBoostSettings) {
    const { data } = await apiClient.put<InviteBoostSettings>(settingsPath, settings)
    return data
  },
  async getCards() {
    const { data } = await apiClient.get<InviteBoostOverview>(cardsPath)
    return data
  },
  async claim(id: number) {
    const { data } = await apiClient.post<InviteBoostCard>(`${cardsPath}/${id}/claim`)
    return data
  }
}
