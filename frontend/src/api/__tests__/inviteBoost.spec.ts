import { describe, expect, it, vi } from 'vitest'
import { inviteBoostAPI } from '../inviteBoost'

const apiClient = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn(), post: vi.fn() }))
vi.mock('../client', () => ({ apiClient }))

describe('referral boost API', () => {
  const settings = { enabled: true, card_count: 3, min_amount_usd: 75.25, trial_amount_usd: 30.25 }

  it('round-trips only campaign settings through the dedicated endpoint', async () => {
    apiClient.get.mockResolvedValueOnce({ data: settings })
    apiClient.put.mockResolvedValueOnce({ data: settings })
    await expect(inviteBoostAPI.getSettings()).resolves.toEqual(settings)
    await expect(inviteBoostAPI.updateSettings(settings)).resolves.toEqual(settings)
    expect(apiClient.get).toHaveBeenCalledWith('/admin/settings/invite-boost')
    expect(apiClient.put).toHaveBeenCalledWith('/admin/settings/invite-boost', settings)
  })

  it('uses the actual monthly minimum on older servers and preserves issued card values', async () => {
    const legacy = { enabled: true, card_count: 3, min_amount_usd: 65 }
    const cards = [{ id: 101, amount_usd: 50, remaining_usd: 33 }]
    apiClient.get.mockResolvedValueOnce({ data: legacy }).mockResolvedValueOnce({ data: { ...legacy, cards } })
    apiClient.put.mockResolvedValueOnce({ data: legacy })
    const expected = { ...legacy, trial_amount_usd: 65 }
    await expect(inviteBoostAPI.getSettings()).resolves.toEqual(expected)
    await expect(inviteBoostAPI.updateSettings(expected)).resolves.toEqual(expected)
    await expect(inviteBoostAPI.getCards()).resolves.toEqual({ ...expected, cards })
  })

  it('claims a specific issued card without supplying an amount or beneficiary', async () => {
    const overview = { ...settings, cards: [{ id: 101, amount_usd: 80, status: 'available' }] }
    const result = { ...overview.cards[0], status: 'active' }
    apiClient.get.mockResolvedValueOnce({ data: overview })
    apiClient.post.mockResolvedValueOnce({ data: result })
    const detail = await inviteBoostAPI.getCards()
    expect(apiClient.get).toHaveBeenCalledWith('/user/aff/boosts')
    await expect(inviteBoostAPI.claim(detail.cards[0].id)).resolves.toEqual(result)
    expect(apiClient.post).toHaveBeenCalledWith('/user/aff/boosts/101/claim')
  })
})
