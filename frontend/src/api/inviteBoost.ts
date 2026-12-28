import { apiClient } from './client'

export interface InviteBoostSettings {
  enabled: boolean
  card_count: number
  min_amount_usd: number
  trial_amount_usd: number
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

// Older servers used the monthly pass minimum for trial holders as well.
type SettingsResponse = Omit<InviteBoostSettings, 'trial_amount_usd'> & { trial_amount_usd?: number }
function normalizeSettings<T extends SettingsResponse>(data: T) {
  return { ...data, trial_amount_usd: data.trial_amount_usd ?? data.min_amount_usd }
}

export const inviteBoostAPI = {
  async getSettings() {
    const { data } = await apiClient.get<SettingsResponse>(settingsPath)
    return normalizeSettings(data)
  },
  async updateSettings(settings: InviteBoostSettings) {
    const { data } = await apiClient.put<SettingsResponse>(settingsPath, settings)
    return normalizeSettings(data)
  },
  async getCards(): Promise<InviteBoostOverview> {
    const { data } = await apiClient.get<SettingsResponse & { cards: InviteBoostCard[] }>(cardsPath)
    return normalizeSettings(data)
  },
  async claim(id: number) {
    const { data } = await apiClient.post<InviteBoostCard>(`${cardsPath}/${id}/claim`)
    return data
  }
}
