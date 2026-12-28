import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { reactive } from 'vue'

import AffiliateView from '../AffiliateView.vue'

const { copyToClipboard, getAffiliateDetail } = vi.hoisted(() => ({
  copyToClipboard: vi.fn(),
  getAffiliateDetail: vi.fn(),
}))

const boosts = vi.hoisted(() => ({
  getCards: vi.fn(), claim: vi.fn(), fetchActiveSubscriptions: vi.fn(), fetchDetails: vi.fn(),
  showError: vi.fn(), showSuccess: vi.fn()
}))
const flags = { affiliate_enabled: true, invite_boost_enabled: false }
const auth = reactive({ user: { id: 1 }, refreshUser: vi.fn() })
vi.mock('@/api/inviteBoost', () => ({ inviteBoostAPI: boosts }))
vi.mock('@/stores/subscriptions', () => ({ useSubscriptionStore: () => boosts }))
vi.mock('@/stores/carpool', () => ({ useCarpoolStore: () => boosts }))

vi.mock('@/api/user', () => ({
  default: {
    getAffiliateDetail,
    transferAffiliateQuota: vi.fn(),
  },
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError: boosts.showError,
    showSuccess: boosts.showSuccess,
    cachedPublicSettings: flags
  }),
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => auth,
}))

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({ copyToClipboard }),
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, unknown>) => params ? key + JSON.stringify(params) : key,
    }),
  }
})

enableAutoUnmount(afterEach)
function mountView() {
  return mount(AffiliateView, {
    global: { stubs: { AppLayout: { template: '<main><slot /></main>' }, Icon: true } }
  })
}

describe('AffiliateView', () => {
  const affiliateCode = 'affiliate-code-that-is-long-enough-to-overflow-a-mobile-viewport'
  const card = {
    id: 12, amount_usd: 75, remaining_usd: 75, status: 'available', group_name: 'GPT',
    created_at: '2026-12-01T00:00:00Z', expires_at: '2027-01-01T00:00:00Z', claimed_at: null
  }
  const overview = { enabled: true, card_count: 2, min_amount_usd: 50, trial_amount_usd: 30, cards: [card] }
  const claim = '[data-testid="boost-card-12"] button'

  beforeEach(() => {
    vi.clearAllMocks()
    auth.user.id = 1
    flags.affiliate_enabled = true
    flags.invite_boost_enabled = false
    boosts.getCards.mockResolvedValue({ ...overview, enabled: false, cards: [] })
    boosts.claim.mockResolvedValue({ ...card, status: 'active', remaining_usd: 61.25 })
    copyToClipboard.mockResolvedValue(true)
    getAffiliateDetail.mockResolvedValue({
      user_id: 1,
      aff_code: affiliateCode,
      inviter_id: null,
      aff_count: 0,
      aff_quota: 0,
      aff_frozen_quota: 0,
      aff_history_quota: 0,
      effective_rebate_rate_percent: 10,
      invitees: [],
    })
  })

  it('stacks long values and copy controls on mobile while retaining desktop rows', async () => {
    const wrapper = mountView()

    await flushPromises()

    const values = wrapper.findAll('code')
    expect(wrapper.text()).toContain('affiliate.transfer.title')
    expect(wrapper.text()).not.toContain('affiliate.boost.title')
    expect(values).toHaveLength(2)
    for (const value of values) {
      expect(value.classes()).toEqual(expect.arrayContaining([
        'min-w-0',
        'break-all',
        'sm:flex-1',
        'sm:truncate',
      ]))
      expect(Array.from(value.element.parentElement?.classList ?? [])).toEqual(expect.arrayContaining([
        'flex-col',
        'items-stretch',
        'sm:flex-row',
        'sm:items-center',
      ]))
    }

    const copyButtons = wrapper.findAll('button').filter((button) =>
      ['affiliate.copyCode', 'affiliate.copyLink'].includes(button.text()),
    )
    expect(copyButtons).toHaveLength(2)
    for (const button of copyButtons) {
      expect(button.classes()).toEqual(expect.arrayContaining([
        'w-full',
        'sm:w-auto',
        'sm:shrink-0',
      ]))
    }

    await copyButtons[0].trigger('click')
    await copyButtons[1].trigger('click')
    await flushPromises()

    expect(copyToClipboard).toHaveBeenNthCalledWith(1, affiliateCode, 'affiliate.codeCopied')
    expect(copyToClipboard).toHaveBeenNthCalledWith(
      2,
      `${window.location.origin}/register?aff=${encodeURIComponent(affiliateCode)}`,
      'affiliate.linkCopied',
    )
  })

  it('offers individual cards without showing cash rebates and protects the claim from double clicks', async () => {
    flags.affiliate_enabled = false
    flags.invite_boost_enabled = true
    boosts.getCards.mockResolvedValue({
      ...overview, cards: [{ ...card }, { ...card, id: 13, status: 'used' }, { ...card, id: 14, status: 'expired' }]
    })
    const view = mountView()
    await flushPromises()
    expect(view.text()).toContain('/register?aff=' + affiliateCode)
    expect(view.text()).toContain('affiliate.boost.reward')
    expect(view.text()).toContain('"monthly":"$50.00"')
    expect(view.text()).toContain('"trial":"$30.00"')
    expect(view.get('[data-testid="boost-card-12"]').text()).toContain('$75.00')
    expect(view.text()).not.toMatch(/affiliate\.(stats|tips|transfer)/)
    expect(view.get('[data-testid="boost-card-13"]').text()).toContain('affiliate.boost.used')
    expect(view.get('[data-testid="boost-card-14"]').text()).toContain('affiliate.boost.expired')
    expect(view.findAll('li button')).toHaveLength(1)
    const button = view.get(claim)
    await Promise.all([button.trigger('click'), button.trigger('click')])
    await flushPromises()
    expect(boosts.claim).toHaveBeenCalledOnce()
    expect(boosts.claim).toHaveBeenCalledWith(12)
    expect(view.find(claim).exists()).toBe(false)
    expect(view.get('[data-testid="boost-card-12"]').text()).toContain('61.25')
    expect(boosts.fetchActiveSubscriptions).toHaveBeenCalledWith(true)
    expect(boosts.fetchDetails).toHaveBeenCalledOnce()
  })

  it('allows existing cards to be claimed after the promotion closes, even when rebates are off', async () => {
    flags.affiliate_enabled = false
    boosts.getCards.mockResolvedValue({ ...overview, enabled: false, cards: [{ ...card }] })
    const view = mountView()
    await flushPromises()
    expect(getAffiliateDetail).not.toHaveBeenCalled()
    expect(view.find('code').exists()).toBe(false)
    expect(view.text()).toContain('affiliate.boost.closed')
    await view.get(claim).trigger('click')
    await flushPromises()
    expect(boosts.claim).toHaveBeenCalledOnce()
    expect(view.text()).toContain('affiliate.boost.active')
  })

  it('rechecks the card instead of retrying a claim with an unknown result', async () => {
    boosts.getCards.mockResolvedValueOnce(overview).mockResolvedValueOnce({
      ...overview, cards: [{ ...card, status: 'active' }]
    })
    boosts.claim.mockRejectedValueOnce(new Error('timeout'))
    const view = mountView()
    await flushPromises()
    expect(view.text()).toContain('affiliate.transfer.title')
    await view.get(claim).trigger('click')
    await flushPromises()
    expect(boosts.claim).toHaveBeenCalledOnce()
    expect(boosts.getCards).toHaveBeenCalledTimes(2)
    expect(view.find(claim).exists()).toBe(false)
    expect(view.text()).toContain('affiliate.boost.active')
  })

  it('discards late claims on account switch', async () => {
    let finish!: () => void
    boosts.getCards.mockResolvedValueOnce(overview)
    boosts.claim.mockImplementationOnce(() => new Promise(resolve => {
      finish = () => resolve({ ...card, status: 'active' })
    }))
    const view = mountView()
    await flushPromises()
    await view.get(claim).trigger('click')
    auth.user.id = 2
    await flushPromises()
    finish()
    await flushPromises()
    expect(view.find(claim).exists()).toBe(false)
    expect(boosts.fetchActiveSubscriptions).not.toHaveBeenCalled()
    expect(boosts.showSuccess).not.toHaveBeenCalled()
  })

  it('keeps cash rebates usable if the card service fails', async () => {
    boosts.getCards.mockRejectedValueOnce(new Error('offline'))
    const view = mountView()
    await flushPromises()
    expect(view.text()).toContain('affiliate.transfer.title')
    expect(view.text()).toContain('affiliate.boost.loadFailed')
    await view.get('section button').trigger('click')
    await flushPromises()
    expect(view.text()).not.toContain('affiliate.boost.loadFailed')
  })
})
