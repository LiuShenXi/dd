import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { createPinia } from 'pinia'

import { getHomeModelEstimates, getHomeProducts, type HomeProducts } from '@/api/homeProducts'
import { getAdminPublicPages, getPublicPages } from '@/api/publicPages'
import { drafts, pages } from '@/__tests__/publicPageFixtures'
import { redeemAPI, type FreeTrialOffer } from '@/api/redeem'
import { deferred } from '@/__tests__/subscriptionQuotaFixtures'
import HomeView from '../HomeView.vue'

vi.mock('@/api/publicPages', () => ({ getPublicPages: vi.fn(), getAdminPublicPages: vi.fn() }))
vi.mock('@/api/homeProducts', () => ({ getHomeProducts: vi.fn(), getHomeModelEstimates: vi.fn() }))
vi.mock('@/api/redeem', () => ({ redeemAPI: { getFreeTrialOffer: vi.fn() } }))

const products: HomeProducts = {
  contact: '',
  gpt_carpool: { enabled: true, status: 'available', tiers: [], rules: [] },
  claude_weekly: {
    enabled: false, status: 'pilot', rules: [], plan_id: 0, plan_name: '',
    price_cny: null, original_price: null, quota_usd: null, rate_multiplier: null, duration_days: 7
  }
}

const { appStore, authStore } = vi.hoisted(() => ({
  appStore: {
    cachedPublicSettings: {} as Record<string, unknown>,
    siteName: 'Fallback site',
    siteLogo: '',
    docUrl: '',
    backendModeEnabled: false,
    publicSettingsLoaded: true,
    fetchPublicSettings: vi.fn(),
  },
  authStore: {
    isAuthenticated: false,
    isSimpleMode: false,
    isAdmin: false,
    user: null as { id: number; email?: string } | null,
    checkAuth: vi.fn(),
  },
}))

vi.mock('@/stores', () => ({
  useAppStore: () => appStore,
  useAuthStore: () => authStore,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => appStore,
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({
      locale: { value: 'zh' },
      t: (key: string, params?: { quota?: string }) => params?.quota ? `${key} ${params.quota}` : key
    }),
  }
})

function mountHome(settings: Record<string, unknown> = {}) {
  appStore.cachedPublicSettings = {
    site_name: 'Test site',
    site_subtitle: 'Test subtitle',
    ...settings,
  }

  return mount(HomeView, {
    global: {
      plugins: [createPinia()],
      stubs: {
        RouterLink: RouterLinkStub,
        I18nT: { template: '<h2><slot name="budget" /></h2>' },
        LocaleSwitcher: { template: '<div data-testid="locale-switcher" />' },
        Icon: { template: '<span data-testid="icon" />' },
      },
    },
  })
}

function compactDestination(wrapper: ReturnType<typeof mountHome>) {
  return wrapper.get('[data-testid="compact-home"]').findComponent(RouterLinkStub).props('to')
}

function hasRedeemLink(wrapper: ReturnType<typeof mountHome>) {
  return wrapper.findAllComponents(RouterLinkStub).some(link => link.props('to') === '/redeem')
}

function modelPlazaDestination(wrapper: ReturnType<typeof mountHome>) {
  return wrapper
    .findAllComponents(RouterLinkStub)
    .find((link) => link.props('to') === '/model-plaza')
    ?.props('to')
}

describe('HomeView compact mode', () => {
  beforeEach(() => {
    vi.mocked(getPublicPages).mockReset().mockResolvedValue([])
    vi.mocked(getAdminPublicPages).mockReset().mockResolvedValue(drafts)
    authStore.isAuthenticated = false
    authStore.isSimpleMode = false
    appStore.backendModeEnabled = false
    authStore.isAdmin = false
    authStore.user = null
    vi.mocked(redeemAPI.getFreeTrialOffer).mockReset()
    authStore.checkAuth.mockClear()
    appStore.fetchPublicSettings.mockClear()
    vi.mocked(getHomeProducts).mockResolvedValue(products)
    vi.mocked(getHomeModelEstimates).mockClear().mockResolvedValue({
      budget_usd: 500, models: [{ model: 'gpt-6.2-sol', estimated_tokens: 1_200_000_000 }]
    })
    localStorage.clear()
    vi.spyOn(window, 'matchMedia').mockReturnValue({ matches: false } as MediaQueryList)
  })

  describe('default home in December', () => {
    afterEach(() => {
      vi.useRealTimers()
      document.documentElement.classList.remove('dark')
    })

    it.each(['海上列车', 'Sea Train'])('scopes the seaside background to the public brand and keeps the theme switch for %s', async siteName => {
      vi.useFakeTimers({ toFake: ['Date'] })
      vi.setSystemTime(new Date(2026, 11, 22))
      const home = mountHome({ site_name: siteName })
      expect(home.find('.christmas-scene').exists()).toBe(false)
      const branded = siteName === '海上列车'
      expect(home.find('.blur-3xl').exists()).toBe(!branded)
      expect(home.find('.sea-train-scenery').exists()).toBe(branded)
      if (branded) {
        expect(home.get('.sea-train-scenery').attributes('aria-hidden')).toBe('true')
        expect(home.get('.sea-train-scenery canvas').attributes('tabindex')).toBeUndefined()
      }
      expect(home.get('main a').text()).toContain('home.getStarted')
      await home.get('button[title="home.switchToDark"]').trigger('click')
      expect(document.documentElement.classList.contains('dark')).toBe(true)
      await home.get('button[title="home.switchToLight"]').trigger('click')
      expect(document.documentElement.classList.contains('dark')).toBe(false)
      home.unmount()
    })
  })

  it('waits for product settings, then renders the configured homepage as plain text', async () => {
    vi.mocked(getHomeProducts).mockResolvedValueOnce({
      ...products,
      copy: {
        title: '本期车次', subtitle: '限时 95 折', hero_title: '周末专列', hero_subtitle: '',
        get_started: '立即上车'
      },
      contact: '联系客服',
      gpt_carpool: { ...products.gpt_carpool, copy: { name: '特别套餐', view_rules: '' } }
    })
    const wrapper = mountHome()
    expect(wrapper.find('#plans').exists()).toBe(false)
    await flushPromises()
    expect(wrapper.get('h1').text()).toBe('周末专列')
    expect(wrapper.text()).not.toContain('Test subtitle')
    expect(wrapper.get('main a').text()).toContain('立即上车')
    expect(wrapper.get('#model-estimates-title').text()).toContain('$500')
    expect(wrapper.get('main ol').text()).toContain('gpt-6.2-sol')
    expect(getHomeModelEstimates).toHaveBeenCalledOnce()
    const plans = wrapper.get('#plans')
    expect(plans.get('h2').text()).toBe('本期车次')
    expect(plans.text()).toContain('限时 95 折')
    expect(plans.get('h3').text()).toBe('特别套餐')
    expect(plans.text()).toContain('联系客服')
    expect(plans.find('a').exists()).toBe(false)
  })

  it('lets empty fields remove the entire plan heading and contact independently of estimates', async () => {
    authStore.isAuthenticated = true
    vi.mocked(getHomeProducts).mockResolvedValueOnce({
      ...products, contact: '旧联系方式', hide_contact: true,
      copy: {
        title: '', subtitle: '', go_to_dashboard: '我的控制台'
      }
    })
    const wrapper = mountHome()
    await flushPromises()
    expect(wrapper.get('main a').text()).toContain('我的控制台')
    expect(wrapper.get('main ol').text()).toContain('gpt-6.2-sol')
    const plans = wrapper.get('#plans')
    expect(plans.attributes('aria-labelledby')).toBeUndefined()
    expect(plans.find('#plans-title').exists()).toBe(false)
    expect(plans.text()).not.toContain('home.products.subtitle')
    expect(plans.text()).not.toContain('home.products.contact')
    expect(plans.text()).not.toContain('旧联系方式')
  })

  it('keeps localized defaults for legacy settings but omits promotions and contact if loading fails', async () => {
    const legacy = mountHome()
    await flushPromises()
    expect(legacy.get('#plans').text()).toContain('home.products.subtitle')
    expect(legacy.get('#plans').text()).toContain('home.products.contact')
    vi.mocked(getHomeProducts).mockRejectedValueOnce(new Error('offline'))
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})
    const failed = mountHome()
    await flushPromises()
    warn.mockRestore()
    expect(failed.get('#plans').text()).not.toContain('home.products.subtitle')
    expect(failed.get('#plans').text()).not.toContain('home.products.contact')
  })

  describe.each([false, true])('ChatGPT reset note (compact=%s)', compact => {
    const note = '[data-testid="home-gpt-resets"]'
    it('only appears after the counts arrive for a visible GPT product', async () => {
      vi.mocked(getHomeProducts).mockResolvedValueOnce({
        ...products, gpt_reset_counts: { previous_month: 2, current_month: 4 }
      })
      const wrapper = mountHome({ compact_home_enabled: compact })
      expect(wrapper.find(note).exists()).toBe(false)
      await flushPromises()
      expect(wrapper.get(note).findAll('dd')).toHaveLength(2)
      wrapper.unmount()
    })

    it.each([
      ['available', '0.032500', true],
      ['sold_out', '0.018', false],
      ['repriced', '0.018', false],
      ['fewer boosts', '0.018', false],
      ['available', '', false],
      ['available', undefined, false],
      ['available', '0.000', false],
      ['available', '1e2', false],
      ['available', '0.0180001', false],
    ] as const)(
      'only displays a valid configured rate for the matching offer (%s, %s)', async (mode, rate, visible) => {
        vi.mocked(getHomeProducts).mockResolvedValueOnce({
          ...products,
          gpt_reset_counts: { previous_month: 4, current_month: 9 },
          gpt_carpool: {
            ...products.gpt_carpool, status: mode === 'sold_out' ? 'sold_out' : 'available',
            tiers: [{
              code: 'two_seat', name: 'Ultra', seats: 2, price_cny: mode === 'repriced' ? '710' : '690',
              weekly_quota_usd: '1000', duration_days: 28, cycle_days: 7, boost_ratio: '0.1',
              boost_count: mode === 'fewer boosts' ? 1 : 2
            }]
          }
        })
        const wrapper = mountHome({ compact_home_enabled: compact, home_full_use_rate: rate })
        await flushPromises()
        expect(wrapper.get(note).findAll('dd')).toHaveLength(2)
        expect(wrapper.get(note).find('p').exists()).toBe(visible)
        if (visible) expect(wrapper.get(note).get('strong').text()).toBe(rate)
        wrapper.unmount()
      }
    )

    it.each(['missing', 'hidden', 'custom'])('omits the note when %s', async mode => {
      vi.mocked(getHomeProducts).mockResolvedValueOnce({
        ...products,
        gpt_carpool: { ...products.gpt_carpool, enabled: mode !== 'hidden' },
        gpt_reset_counts: mode === 'missing' ? undefined : { previous_month: 8, current_month: 4 }
      })
      const wrapper = mountHome({
        compact_home_enabled: compact, home_content: mode === 'custom' ? '<p>Custom</p>' : ''
      })
      await flushPromises()
      expect(wrapper.find(note).exists()).toBe(false)
      wrapper.unmount()
    })
  })

  describe.each([false, true])('monthly pass notice (compact=%s)', compact => {
    it.each(['guest', 'user', 'simple', 'backend'])('handles %s access', async mode => {
      authStore.isAuthenticated = mode !== 'guest'
      authStore.isSimpleMode = mode === 'simple'
      appStore.backendModeEnabled = mode === 'backend'
      const wrapper = mountHome({ compact_home_enabled: compact })
      await flushPromises()
      expect(hasRedeemLink(wrapper)).toBe(mode === 'guest' || mode === 'user')
      wrapper.unmount()
    })
  })

  describe.each([false, true])('invite rewards (compact=%s)', compact => {
    const banner = '[data-testid="home-invite-boost"]'
    const reward = { card_count: 3, trial_total_usd: '37.5', monthly_min_usd: '180', monthly_max_usd: '180' }

    it.each(['guest', 'member'])('shows configured totals and links a %s to the invite route', async mode => {
      authStore.isAuthenticated = mode === 'member'
      vi.mocked(getHomeProducts).mockResolvedValueOnce({ ...products, invite_boost: reward })
      const home = mountHome({ compact_home_enabled: compact, invite_boost_enabled: true })
      expect(home.find(banner).exists()).toBe(false)
      await flushPromises()
      const promo = home.get(banner)
      expect(promo.find('.welcome').exists()).toBe(false)
      expect(promo.text()).not.toContain('home.inviteBoost.newUser')
      expect(promo.findAll('strong').map(amount => amount.text())).toEqual(['$37.5', '$180'])
      expect(promo.getComponent(RouterLinkStub).props('to')).toBe('/affiliate')
      home.unmount()
    })

    it('shows the configured new user credit to guests without checking personal eligibility', async () => {
      vi.mocked(getHomeProducts).mockResolvedValueOnce({
        ...products, invite_boost: { ...reward, free_trial_quota_usd: '7.25' }
      })
      const home = mountHome({ compact_home_enabled: compact, invite_boost_enabled: true })
      await flushPromises()
      const promo = home.get(banner)
      expect(promo.text()).toContain('home.inviteBoost.newUser')
      expect(promo.text()).toContain('$7.25')
      expect(promo.get('dl').text()).not.toContain('$7.25')
      expect(redeemAPI.getFreeTrialOffer).not.toHaveBeenCalled()
      home.unmount()
    })

    it.each(['eligible', 'claimed', 'ineligible', 'disabled', 'offline'])(
      'waits for personal eligibility and shares the header request (status=%s)', async mode => {
        authStore.isAuthenticated = true
        authStore.user = { id: 42 }
        vi.mocked(getHomeProducts).mockClear().mockResolvedValueOnce({
          ...products, invite_boost: { ...reward, free_trial_quota_usd: '5' }
        })
        const request = deferred<FreeTrialOffer>()
        vi.mocked(redeemAPI.getFreeTrialOffer).mockReturnValueOnce(request.promise)
        const home = mountHome({ compact_home_enabled: compact, invite_boost_enabled: true })
        const expectOriginalRewards = () => {
          const promo = home.get(banner)
          expect(promo.find('.welcome').exists()).toBe(false)
          expect(promo.text()).not.toContain('home.inviteBoost.newUser')
          expect(promo.text()).not.toContain('$5')
          expect(promo.text()).not.toContain('$7.25')
          expect(promo.findAll('dt').map(item => item.text())).toEqual(['home.inviteBoost.trial', 'home.inviteBoost.paid'])
          expect(promo.findAll('strong').map(item => item.text())).toEqual(['$37.5', '$180'])
          expect(promo.getComponent(RouterLinkStub).props('to')).toBe('/affiliate')
        }
        await flushPromises()
        expectOriginalRewards()

        if (mode === 'offline') request.reject(new Error('offline'))
        else request.resolve({
          enabled: mode !== 'disabled', eligible: mode !== 'ineligible', claimed: mode === 'claimed',
          amount_usd: 7.25, validity_days: 28, group_id: 11
        })
        await flushPromises()
        if (mode === 'eligible') {
          const promo = home.get(banner)
          expect(promo.get('.welcome').text()).toContain('home.inviteBoost.newUser')
          expect(promo.get('.welcome').text()).toContain('$7.25')
          expect(promo.text()).not.toContain('$5')
          expect(home.get('[data-testid="home-free-trial"]').text()).toContain('$7.25')
        } else {
          expectOriginalRewards()
        }
        expect(redeemAPI.getFreeTrialOffer).toHaveBeenCalledOnce()
        expect(getHomeProducts).toHaveBeenCalledOnce()
        home.unmount()
      }
    )

    it.each(['closed', 'missing', 'simple', 'backend', 'custom'])('hides rewards when %s', async mode => {
      authStore.isSimpleMode = mode === 'simple'
      appStore.backendModeEnabled = mode === 'backend'
      vi.mocked(getHomeProducts).mockResolvedValueOnce({
        ...products, invite_boost: mode === 'missing' ? undefined : reward
      })
      const home = mountHome({
        compact_home_enabled: compact,
        invite_boost_enabled: mode !== 'closed',
        home_content: mode === 'custom' ? '<h1>Custom</h1>' : ''
      })
      await flushPromises()
      expect(home.find(banner).exists()).toBe(false)
      home.unmount()
    })
  })

  describe.each([false, true])('trial card entry (compact=%s)', compact => {
    const offer = {
      enabled: true, eligible: true, claimed: false, amount_usd: 7.25, validity_days: 28, group_id: 11
    }
    const entry = '[data-testid="home-free-trial"]'

    it('links eligible members to redemption with the configured amount', async () => {
      authStore.isAuthenticated = true
      authStore.user = { id: 42 }
      vi.mocked(redeemAPI.getFreeTrialOffer).mockResolvedValue(offer)
      const wrapper = mountHome({ compact_home_enabled: compact })
      expect(wrapper.find(entry).exists()).toBe(false)
      await flushPromises()
      expect(redeemAPI.getFreeTrialOffer).toHaveBeenCalledOnce()
      const link = wrapper.findAllComponents(RouterLinkStub).find(item => item.attributes('data-testid') === 'home-free-trial')
      expect(link?.props('to')).toBe('/redeem')
      expect(wrapper.get(entry).text()).toContain('$7.25')
      wrapper.unmount()
    })

    it.each(['guest', 'admin', 'simple', 'backend', 'claimed', 'ineligible', 'disabled', 'offline'])(
      'hides the trial entry for %s', async mode => {
        authStore.isAuthenticated = mode !== 'guest'
        authStore.user = authStore.isAuthenticated ? { id: 42 } : null
        authStore.isAdmin = mode === 'admin'
        authStore.isSimpleMode = mode === 'simple'
        appStore.backendModeEnabled = mode === 'backend'
        const request = vi.mocked(redeemAPI.getFreeTrialOffer)
        if (mode === 'offline') request.mockRejectedValue(new Error('offline'))
        else request.mockResolvedValue({
          ...offer, enabled: mode !== 'disabled', eligible: mode !== 'ineligible', claimed: mode === 'claimed'
        })
        const wrapper = mountHome({ compact_home_enabled: compact })
        await flushPromises()
        expect(wrapper.find(entry).exists()).toBe(false)
        if (['guest', 'admin', 'simple', 'backend'].includes(mode)) expect(request).not.toHaveBeenCalled()
        if (mode === 'offline') expect(hasRedeemLink(wrapper)).toBe(true)
        wrapper.unmount()
      }
    )
  })

  it('renders custom HTML ahead of compact mode', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      home_content: '<section id="custom-home">Custom home</section>',
    })

    expect(getHomeModelEstimates).not.toHaveBeenCalled()
    expect(wrapper.get('#custom-home').text()).toBe('Custom home')
    expect(hasRedeemLink(wrapper)).toBe(false)
    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
  })

  it('renders custom URL content ahead of compact mode', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      home_content: ' https://example.com/home ',
    })

    expect(getHomeModelEstimates).not.toHaveBeenCalled()
    expect(wrapper.get('iframe').attributes('src')).toBe('https://example.com/home')
    expect(hasRedeemLink(wrapper)).toBe(false)
    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
  })

  it('treats whitespace-only custom content as empty and selects compact mode', () => {
    const wrapper = mountHome({ compact_home_enabled: true, home_content: ' \n\t ' })

    expect(getHomeModelEstimates).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="compact-home"]').text()).toContain('Test site')
  })

  it.each([undefined, false])('selects the default home when compact mode is %s', (enabled) => {
    const settings = enabled === undefined ? {} : { compact_home_enabled: enabled }
    const wrapper = mountHome(settings)

    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
    expect(wrapper.find('.terminal-container').exists()).toBe(false)
    expect(getHomeModelEstimates).toHaveBeenCalledOnce()
  })

  it('links unauthenticated visitors to login', () => {
    expect(compactDestination(mountHome({ compact_home_enabled: true }))).toBe('/login')
  })

  it.each([false, true])('hides unapproved links and GitHub by default, signed in = %s', async signedIn => {
    authStore.isAuthenticated = signedIn
    const home = mountHome({ site_name: '海上列车' })
    await flushPromises()
    const paths = home.findAllComponents(RouterLinkStub).map(link => link.props('to'))
    expect(paths.filter(path => pages.some(p => p.path === path))).toEqual([])
    expect(home.find('a[href*="github.com"]').exists()).toBe(false)
    expect(getAdminPublicPages).not.toHaveBeenCalled()
    expect(getPublicPages).toHaveBeenCalledOnce()
    expect(home.find('.sea-train-scenery').exists()).toBe(true)
    home.unmount()
  })

  it('shows only published entries while keeping admin review links available', async () => {
    vi.mocked(getPublicPages).mockResolvedValueOnce(pages.filter(p => ['/about', '/faq'].includes(p.path)))
    const home = mountHome({ site_name: '海上列车' })
    await flushPromises()
    const paths = home.findAllComponents(RouterLinkStub).map(link => link.props('to'))
    expect(paths.filter(path => pages.some(p => p.path === path))).toEqual(['/faq', '/about'])
    home.unmount()
    authStore.isAuthenticated = authStore.isAdmin = true
    const admin = mountHome({ site_name: '海上列车' })
    await flushPromises()
    expect(getAdminPublicPages).toHaveBeenCalledOnce()
    expect(admin.findAllComponents(RouterLinkStub).map(link => link.props('to')))
      .toEqual(expect.arrayContaining(['/guides', '/pricing', '/faq', '/about', '/updates']))
    expect(admin.find('a[href*="github.com"]').exists()).toBe(false)
    admin.unmount()
  })

  it('links public resources only on the standard Sea Train homepage', async () => {
    vi.mocked(getPublicPages).mockResolvedValue(pages)
    const home = mountHome({ site_name: '海上列车' })
    await flushPromises()
    const paths = home.findAllComponents(RouterLinkStub).map(link => link.props('to'))
    expect(paths).toEqual(expect.arrayContaining(['/guides', '/pricing', '/faq', '/about', '/updates']))
    home.unmount()
    for (const settings of [{ site_name: 'Custom' }, { site_name: '海上列车', compact_home_enabled: true }]) {
      const other = mountHome(settings)
      await flushPromises()
      expect(other.findAllComponents(RouterLinkStub).map(link => link.props('to'))).not.toContain('/guides')
      other.unmount()
    }
  })

  it('links authenticated users to their dashboard', () => {
    authStore.isAuthenticated = true

    expect(compactDestination(mountHome({ compact_home_enabled: true }))).toBe('/dashboard')
  })

  it('links administrators to the admin dashboard', () => {
    authStore.isAuthenticated = true
    authStore.isAdmin = true

    const wrapper = mountHome({ compact_home_enabled: true })
    expect(compactDestination(wrapper)).toBe('/admin/dashboard')
    expect(authStore.checkAuth).toHaveBeenCalledOnce()
    expect(appStore.fetchPublicSettings).not.toHaveBeenCalled()
  })

  it('shows the model plaza link to anonymous visitors when public access is enabled', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: false,
    })

    expect(modelPlazaDestination(wrapper)).toBe('/model-plaza')
  })

  it('hides the model plaza link from anonymous visitors when sign-in is required', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: true,
    })

    expect(modelPlazaDestination(wrapper)).toBeUndefined()
  })

  it('shows the model plaza link to authenticated visitors when sign-in is required', () => {
    authStore.isAuthenticated = true

    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: true,
    })

    expect(modelPlazaDestination(wrapper)).toBe('/model-plaza')
  })

  it('shows the model plaza link in the default home header', () => {
    const wrapper = mountHome({
      model_plaza_enabled: true,
      model_plaza_require_auth: false,
    })

    expect(modelPlazaDestination(wrapper)).toBe('/model-plaza')
  })

  it('hides the model plaza link when the feature is disabled', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: false,
      model_plaza_require_auth: false,
    })

    expect(modelPlazaDestination(wrapper)).toBeUndefined()
  })
})
