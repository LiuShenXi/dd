import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { reactive } from 'vue'
import { createPinia } from 'pinia'
import { enableAutoUnmount, flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { i18n, loadLocaleMessages } from '@/i18n'
import AppHeader from '@/components/layout/AppHeader.vue'
import RedeemView from '../RedeemView.vue'

const mock = vi.hoisted(() => ({
  getFreeTrialOffer: vi.fn(), claimFreeTrial: vi.fn(), getHistory: vi.fn(), redeem: vi.fn(),
  refreshUser: vi.fn(), fetchActiveSubscriptions: vi.fn(),
  showError: vi.fn(), showWarning: vi.fn(), showSuccess: vi.fn()
}))
const auth = reactive({
  user: { id: 1, username: 'user', role: 'user', balance: 0, concurrency: 2 },
  isAdmin: false, isSimpleMode: false, refreshUser: mock.refreshUser
})
vi.mock('vue-router', () => ({
  useRoute: () => ({ name: 'Redeem', params: {}, meta: { titleKey: 'redeem.title' } }),
  useRouter: () => ({})
}))
vi.mock('@/api/redeem', () => ({ redeemAPI: mock }))
vi.mock('@/api', () => ({ redeemAPI: mock, authAPI: { getPublicSettings: async () => ({}) } }))
vi.mock('@/stores', () => ({
  useAuthStore: () => auth, useAppStore: () => ({ ...mock, docUrl: '', cachedPublicSettings: null }),
  useOnboardingStore: () => ({})
}))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))
vi.mock('@/stores/app', () => ({ useAppStore: () => mock }))
vi.mock('@/stores/subscriptions', () => ({ useSubscriptionStore: () => mock }))
vi.mock('@/stores/adminSettings', () => ({ useAdminSettingsStore: () => ({}) }))
vi.mock('@/stores/carpool', () => ({ useCarpoolStore: () => ({}) }))
vi.mock('@/utils/featureFlags', async importOriginal => ({
  ...await importOriginal<typeof import('@/utils/featureFlags')>(),
  isFeatureFlagEnabled: () => false
}))

const offer = { enabled: true, eligible: true, claimed: false, amount_usd: 7.25, validity_days: 28, group_id: 12, group_name: 'GPT trial' }
const receipt = { ...offer, eligible: false, claimed: true, subscription_id: 5, expires_at: '2027-01-01T00:00:00Z' }
const link = '[data-testid="header-free-trial"]'
const claim = '[data-testid="free-trial-claim"]'
const confirm = '[data-testid="free-trial-confirm"]'

function mountPage() {
  return mount(RedeemView, {
    global: {
      plugins: [createPinia(), i18n],
      stubs: {
        AppLayout: { components: { AppHeader }, template: '<main><AppHeader /><slot /></main>' },
        CarpoolShop: true, RouterLink: RouterLinkStub, Icon: true, AnnouncementBell: true,
        SubscriptionProgressMini: true, LocaleSwitcher: true
      }
    }
  })
}

enableAutoUnmount(afterEach)
beforeAll(async () => {
  await Promise.all([loadLocaleMessages('zh'), loadLocaleMessages('en')])
})
beforeEach(() => {
  vi.clearAllMocks()
  auth.user.id = 1
  auth.isSimpleMode = false
  auth.isAdmin = false
  i18n.global.locale.value = 'zh'
  mock.getFreeTrialOffer.mockResolvedValue(offer)
  mock.claimFreeTrial.mockResolvedValue(receipt)
  mock.getHistory.mockResolvedValue({ items: [], total: 0 })
  mock.refreshUser.mockResolvedValue(auth.user)
  mock.fetchActiveSubscriptions.mockResolvedValue([])
})

describe('Free GPT trial', () => {
  it('loads the header and redemption card together, requires confirmation and hides the link after claiming once', async () => {
    const view = mountPage()
    await flushPromises()
    expect(mock.getFreeTrialOffer).toHaveBeenCalledOnce()
    expect(view.get(link).text()).toContain('免费领 $7.25')
    expect(view.getComponent(RouterLinkStub).props('to')).toBe('/redeem')
    expect(view.get('#free-trial-title').text()).toBe('免费 GPT 体验卡')
    expect(view.get('[data-testid="free-trial-card"]').text()).toContain('28 天有效')
    await view.get(claim).trigger('click')
    expect(view.get('[data-testid="free-trial-card"]').text()).toContain('28 天后到期')
    await view.get('[data-testid="free-trial-cancel"]').trigger('click')
    expect(mock.claimFreeTrial).not.toHaveBeenCalled()
    await view.get(claim).trigger('click')
    await Promise.all([view.get(confirm).trigger('click'), view.get(confirm).trigger('click')])
    await flushPromises()
    expect(mock.claimFreeTrial).toHaveBeenCalledOnce()
    expect(mock.claimFreeTrial).toHaveBeenCalledWith(offer)
    expect(view.find(link).exists()).toBe(false)
    expect(view.find(claim).exists()).toBe(false)
    expect(view.get('[data-testid="free-trial-receipt"]').text()).toContain('GPT trial')
    expect(view.getComponent(RouterLinkStub).props('to')).toBe('/keys')
    expect(mock.showSuccess).toHaveBeenCalledWith('GPT 体验卡已开通')
    expect(mock.getHistory).toHaveBeenCalledTimes(2)
    expect(mock.fetchActiveSubscriptions).toHaveBeenCalledWith(true)
  })

  it.each([{ eligible: false }, { claimed: true }, { enabled: false }])('hides all offers when %o', async state => {
    mock.getFreeTrialOffer.mockResolvedValue({ ...offer, ...state })
    const view = mountPage()
    await flushPromises()
    expect(view.find(link).exists()).toBe(false)
    expect(view.find(claim).exists()).toBe(false)
  })

  it('skips offer requests for administrators and simple mode', async () => {
    auth.isAdmin = true
    const view = mountPage()
    await flushPromises()
    auth.isSimpleMode = true
    auth.isAdmin = false
    await flushPromises()
    expect(mock.getFreeTrialOffer).not.toHaveBeenCalled()
    expect(view.find(link).exists()).toBe(false)
  })

  it('requires another confirmation after the configured amount changes', async () => {
    i18n.global.locale.value = 'en'
    mock.claimFreeTrial.mockRejectedValueOnce({ reason: 'FREE_TRIAL_CHANGED', status: 409 })
    const view = mountPage()
    await flushPromises()
    mock.getFreeTrialOffer.mockResolvedValueOnce({ ...offer, amount_usd: 4 })
    await view.get(claim).trigger('click')
    await view.get(confirm).trigger('click')
    await flushPromises()
    expect(mock.showWarning).toHaveBeenCalledOnce()
    expect(view.get(link).text()).toContain('Claim $4 free')
    expect(view.find(confirm).exists()).toBe(false)
    expect(view.find(claim).exists()).toBe(true)
  })

  it('discards a stale eligibility response after an account switch', async () => {
    let finish!: () => void
    mock.getFreeTrialOffer.mockImplementationOnce(() => new Promise(resolve => { finish = () => resolve(offer) }))
      .mockResolvedValueOnce({ ...offer, eligible: false })
    const view = mountPage()
    auth.user.id++
    await flushPromises()
    finish()
    await flushPromises()
    expect(mock.getFreeTrialOffer).toHaveBeenCalledTimes(2)
    expect(view.find(link).exists()).toBe(false)
    expect(view.find(claim).exists()).toBe(false)
  })

  it('does not show a receipt or refresh another account after a delayed claim', async () => {
    let finish!: () => void
    mock.claimFreeTrial.mockImplementationOnce(() => new Promise(resolve => { finish = () => resolve(receipt) }))
    const view = mountPage()
    await flushPromises()
    await view.get(claim).trigger('click')
    await view.get(confirm).trigger('click')
    auth.user.id++
    await flushPromises()
    finish()
    await flushPromises()
    expect(view.find(claim).exists()).toBe(true)
    expect(view.find('[data-testid="free-trial-receipt"]').exists()).toBe(false)
    expect(mock.refreshUser).not.toHaveBeenCalled()
    expect(mock.showSuccess).not.toHaveBeenCalled()
  })

  it('keeps ordinary redemption available if the optional offer is offline', async () => {
    mock.getFreeTrialOffer.mockRejectedValue(new Error('offline'))
    const view = mountPage()
    await flushPromises()
    expect(view.find(link).exists()).toBe(false)
    expect(view.find(claim).exists()).toBe(false)
    expect(view.find('#code').exists()).toBe(true)
    expect(mock.showError).not.toHaveBeenCalled()
  })

  it('retains a successful receipt even if subscription refresh fails', async () => {
    mock.fetchActiveSubscriptions.mockRejectedValueOnce(new Error('offline'))
    const view = mountPage()
    await flushPromises()
    await view.get(claim).trigger('click')
    await view.get(confirm).trigger('click')
    await flushPromises()
    expect(view.find(link).exists()).toBe(false)
    expect(view.find('[data-testid="free-trial-receipt"]').exists()).toBe(true)
    expect(mock.showWarning).toHaveBeenCalledOnce()
    expect(mock.showError).not.toHaveBeenCalled()
  })

  it('drops the offer as soon as a paid subscription is redeemed', async () => {
    mock.redeem.mockResolvedValue({ type: 'subscription', value: 7 })
    const view = mountPage()
    await flushPromises()
    await view.get('#code').setValue('EXISTING-CODE')
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(view.find(link).exists()).toBe(false)
    expect(view.find(claim).exists()).toBe(false)
  })
})
