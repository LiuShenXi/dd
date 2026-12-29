import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { RouterView } from 'vue-router'
import { i18n, loadLocaleMessages } from '@/i18n'
import { getHomeProducts, type HomeProducts } from '@/api/homeProducts'
import { getAdminPublicPages, getPublicPages } from '@/api/publicPages'
import { drafts, pages } from '@/__tests__/publicPageFixtures'
import router from '@/router'

const { app, auth } = vi.hoisted(() => ({
  app: {
    siteName: '海上列车', backendModeEnabled: false, publicSettingsLoaded: true,
    cachedPublicSettings: { site_name: '海上列车' } as Record<string, unknown>
  },
  auth: { isAuthenticated: false, isAdmin: false, checkAuth: vi.fn() }
}))
vi.mock('@/api/publicPages', () => ({ getPublicPages: vi.fn(), getAdminPublicPages: vi.fn() }))
vi.mock('@/api/homeProducts', () => ({ getHomeProducts: vi.fn() }))
vi.mock('@/stores', () => ({ useAppStore: () => app, useAuthStore: () => auth }))
vi.mock('@/stores/app', () => ({ useAppStore: () => app }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))
vi.mock('@/stores/adminSettings', () => ({ useAdminSettingsStore: () => ({ customMenuItems: [] }) }))
vi.mock('@/composables/useRoutePrefetch', () => ({ useRoutePrefetch: () => ({ triggerPrefetch: vi.fn() }) }))
vi.mock('@/views/auth/LoginView.vue', () => ({ default: { template: '<div>Login</div>' } }))

const products: HomeProducts = {
  contact: '',
  gpt_carpool: { enabled: false, status: 'available', tiers: [], rules: [] },
  dual_carpool: {
    enabled: true, status: 'pilot', rules: [], tiers: [{
      code: 'custom', name: 'Lite', price_cny: '123.50', weekly_quota_usd: '456',
      seats: 4, duration_days: 42, cycle_days: 6, boost_ratio: '0.1', boost_count: 2, default_concurrency: 5
    }]
  },
  claude_weekly: {
    enabled: true, status: 'pilot', rules: [], plan_id: 1, plan_name: 'Weekly', price_cny: null,
    original_price: null, quota_usd: null, rate_multiplier: null, duration_days: 7
  }
}

async function visit(path: string) {
  await router.push(path)
  const wrapper = mount(RouterView, { global: { plugins: [router, i18n] } })
  await flushPromises()
  return wrapper
}

enableAutoUnmount(afterEach)

describe('public site navigation', () => {
  beforeAll(async () => {
    await loadLocaleMessages('zh')
    i18n.global.locale.value = 'zh'
  })

  beforeEach(() => {
    vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
    vi.mocked(getHomeProducts).mockReset().mockResolvedValue(products)
    app.backendModeEnabled = false
    app.cachedPublicSettings = { site_name: '海上列车' }
    auth.isAuthenticated = false
    auth.isAdmin = false
    vi.mocked(getPublicPages).mockReset().mockResolvedValue(pages)
    vi.mocked(getAdminPublicPages).mockReset().mockResolvedValue(drafts)
  })

  afterEach(() => { vi.restoreAllMocks() })

  it('keeps the root URL and old homepage reachable, without moving signed-in visitors', async () => {
    for (const path of ['/', '/home', '/index.html']) {
      const route = router.resolve(path)
      expect(route.name).toBe('Home')
      expect(route.matched[0].redirect).toBeUndefined()
    }
    auth.isAuthenticated = true
    const view = await visit('/faq')
    expect(view.get('header a[href="/dashboard"]').text()).toBe('控制台')
    expect(view.get('h1').text()).toContain('常见问题')
  })

  it('links all guides and renders each public text page without requesting plan data', async () => {
    const view = await visit('/guides')
    const articles = pages.filter(page => page.kind === 'article')
    expect(articles).toHaveLength(10)
    for (const item of articles) expect(view.get('ol a[href="' + item.path + '"]').text()).toContain(item.title)
    for (const item of pages.filter(page => page.kind !== 'pricing')) {
      await router.push(item.path)
      await flushPromises()
      expect(view.get('h1').text()).toBe(item.title)
      expect(view.get('time').attributes('datetime')).toBe(item.updated)
      for (const section of item.sections) expect(view.text()).toContain(section.heading)
      for (const path of item.related) expect(view.find('aside a[href="' + path + '"]').exists()).toBe(true)
    }
    expect(getHomeProducts).not.toHaveBeenCalled()
  })

  it.each([false, true])('blocks hidden URLs and previews for non-admin signed in = %s', async signedIn => {
    auth.isAuthenticated = signedIn
    vi.mocked(getPublicPages).mockResolvedValue([])
    const view = await visit('/faq?preview=true')
    for (const item of pages) {
      await router.push(item.path + '/')
      await flushPromises()
      expect(view.get('h1').text()).toContain('404')
      expect(view.find('article').exists()).toBe(false)
      expect(view.text()).not.toContain(item.title)
      expect(document.head.querySelector('link[rel="canonical"]')).toBeNull()
    }
    expect(getAdminPublicPages).not.toHaveBeenCalled()
    expect(getHomeProducts).not.toHaveBeenCalled()
  })

  it('allows admins to preview drafts without publishing metadata', async () => {
    auth.isAuthenticated = auth.isAdmin = true
    const view = await visit('/guides')
    expect(view.get('article').text()).toContain('仅管理员可见')
    expect(view.findAll('ol a')).toHaveLength(10)
    expect(document.head.querySelector('meta[name="robots"]')?.getAttribute('content')).toBe('noindex')
    expect(getPublicPages).not.toHaveBeenCalled()
    expect(getAdminPublicPages).toHaveBeenCalled()
  })

  it('filters the index, back links, recommendations and metadata after unpublishing', async () => {
    const first = pages.find(p => p.kind === 'article')!
    const index = pages.find(p => p.kind === 'index')!
    vi.mocked(getPublicPages).mockResolvedValueOnce([index, first]).mockResolvedValueOnce([first]).mockResolvedValue([])
    const view = await visit('/guides')
    expect(view.findAll('ol a')).toHaveLength(1)
    expect(view.get('ol a').attributes('href')).toBe(first.path)
    await router.push(first.path)
    await flushPromises()
    expect(view.get('h1').text()).toBe(first.title)
    expect(view.find('a[href="/guides"]').exists()).toBe(false)
    expect(view.find('a[href="/pricing"]').exists()).toBe(false)
    expect(view.find('a[href="/guides/codex-weekly-quota"]').exists()).toBe(false)
    expect(view.find('a[href="/plans/gpt-carpool"]').exists()).toBe(true)
    document.dispatchEvent(new Event('visibilitychange'))
    await flushPromises()
    expect(view.get('h1').text()).toContain('404')
    expect(document.title).not.toContain(first.title)
    expect(document.head.querySelector('link[rel="canonical"]')).toBeNull()
  })

  it('fails closed on load errors and allows retry', async () => {
    vi.mocked(getPublicPages).mockRejectedValueOnce(new Error('offline'))
    const view = await visit('/faq')
    expect(view.find('article').exists()).toBe(false)
    await view.get('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(view.get('h1').text()).toContain('常见问题')
  })

  it('keeps missing guides on the public 404 page without leaking a different article', async () => {
    const view = await visit('/guides/no-such-article')
    expect(view.get('h1').text()).toContain('404')
    expect(view.find('article').exists()).toBe(false)
  })

  it('keeps anonymous public pages behind the existing backend-only mode switch', async () => {
    app.backendModeEnabled = true
    await router.push('/guides')
    expect(router.currentRoute.value.path).toBe('/login')
  })

  it.each([{ site_name: 'Other' }, { compact_home_enabled: true }, { home_content: '<p>Custom</p>' }])(
    'does not expose Sea Train articles when the deployment uses %o', async settings => {
      Object.assign(app.cachedPublicSettings, settings)
      await router.push('/guides')
      expect(router.currentRoute.value.path).toBe('/')
    }
  )

  it('uses the current public offer, including its quota, term and per-side concurrency', async () => {
    const view = await visit('/pricing')
    const table = view.get('table')
    expect(table.text()).toContain('¥123.5')
    expect(table.text()).toContain('$456 × 2')
    expect(table.text()).toContain('42 天')
    expect(table.text()).toContain('每 6 天')
    expect(table.get('tbody td:last-child').text()).toBe('5')
    expect(view.find('a[href="/plans/gpt-carpool"]').exists()).toBe(false)
    expect(view.find('a[href="/plans/dual-carpool"]').exists()).toBe(true)
    expect(view.text()).toContain('待定')
  })

  it('does not publish fallback prices when fetching fails and supports retry', async () => {
    vi.spyOn(console, 'warn').mockImplementation(() => {})
    vi.mocked(getHomeProducts).mockRejectedValueOnce(new Error('offline'))
    const view = await visit('/pricing')
    expect(view.get('[role="status"]').text()).toContain('暂时无法读取套餐价格')
    expect(view.find('table').exists()).toBe(false)
    await view.get('button').trigger('click')
    await flushPromises()
    expect(view.get('table').text()).toContain('¥123.5')
  })
})
