import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  claimFreeTrial,
  getFreeTrialOffer,
  getFreeTrialSettings,
  getHistory,
  updateFreeTrialSettings
} from '../redeem'

const { get, post, put } = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn() }))
vi.mock('../client', () => ({ apiClient: { get, post, put } }))

describe('redemption history pagination', () => {
  beforeEach(() => vi.clearAllMocks())

  it.each([[undefined, undefined, 1, 20], [3, 50, 3, 50], [2, 100, 2, 100]])(
    'sends page %s and size %s to the server', async (page, size, expectedPage, expectedSize) => {
      const response = { items: [], total: 105, page: expectedPage, page_size: expectedSize, pages: 6 }
      get.mockResolvedValue({ data: response })
      expect(await getHistory(page, size)).toEqual(response)
      expect(get).toHaveBeenCalledWith('/redeem/history', {
        params: { page: expectedPage, page_size: expectedSize }
      })
    }
  )
})

describe('free GPT trial API', () => {
  beforeEach(() => vi.clearAllMocks())

  it('loads the current user offer', async () => {
    const offer = {
      enabled: true,
      eligible: true,
      claimed: false,
      amount_usd: 7.25,
      validity_days: 7,
      group_id: 12
    }
    get.mockResolvedValue({ data: offer })
    await expect(getFreeTrialOffer()).resolves.toEqual(offer)
    expect(get).toHaveBeenCalledWith('/redeem/free-trial')
  })

  it('claims the offer with an explicit POST', async () => {
    const result = {
      enabled: true,
      eligible: false,
      claimed: true,
      amount_usd: 7.25,
      validity_days: 7,
      group_id: 12,
      subscription_id: 31,
      expires_at: '2027-01-03T00:00:00Z'
    }
    post.mockResolvedValue({ data: result })
    await expect(claimFreeTrial({ ...result, eligible: true, claimed: false })).resolves.toEqual(result)
    expect(post).toHaveBeenCalledWith('/redeem/free-trial/claim', {
      amount_usd: 7.25, validity_days: 7, group_id: 12
    })
  })

  it('round-trips admin trial settings', async () => {
    const settings = { enabled: true, group_id: 12, quota_usd: 7.25, validity_days: 7 }
    get.mockResolvedValue({ data: settings })
    put.mockResolvedValue({ data: settings })
    await expect(getFreeTrialSettings()).resolves.toEqual(settings)
    await expect(updateFreeTrialSettings(settings)).resolves.toEqual(settings)
    expect(get).toHaveBeenCalledWith('/admin/settings/free-trial')
    expect(put).toHaveBeenCalledWith('/admin/settings/free-trial', settings)
  })
})
