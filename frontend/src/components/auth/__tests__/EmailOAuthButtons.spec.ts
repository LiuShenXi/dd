import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import EmailOAuthButtons from '@/components/auth/EmailOAuthButtons.vue'

const routeState = vi.hoisted(() => ({
  query: {} as Record<string, unknown>,
}))

vi.mock('vue-router', () => ({
  useRoute: () => routeState,
}))

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string, params?: Record<string, string>) => {
      if (key === 'auth.emailOAuth.signIn') {
        return `使用 ${params?.providerName ?? ''} 登录`
      }
      return key
    },
  }),
}))

describe('EmailOAuthButtons', () => {
  beforeEach(() => {
    routeState.query = { redirect: '/billing?plan=pro', aff: 'AFF123' }
    window.localStorage.clear()
    window.sessionStorage.clear()
  })

  it('emits Google login with redirect, affiliate and promo parameters', async () => {
    const originalHref = window.location.href
    const wrapper = mount(EmailOAuthButtons, {
      props: { googleEnabled: true, promoCode: ' PROMO123 ' }
    })

    expect(wrapper.findAll('button')).toHaveLength(1)
    expect(wrapper.get('button').text()).toContain('使用 Google 登录')
    await wrapper.get('button').trigger('click')

    expect(wrapper.emitted('start')).toEqual([[
      {
        provider: 'google',
        params: { redirect: '/billing?plan=pro', aff_code: 'AFF123', promo_code: 'PROMO123' }
      }
    ]])
    expect(window.sessionStorage.getItem('oauth_aff_code')).toBe('AFF123')
    expect(window.sessionStorage.getItem('email_oauth_pending_provider')).toBe('google')
    expect(window.location.href).toBe(originalHref)
  })

  it('omits an empty promo code from the OAuth request', async () => {
    const wrapper = mount(EmailOAuthButtons, {
      props: { googleEnabled: true, promoCode: '   ' }
    })

    await wrapper.get('button').trigger('click')

    expect(wrapper.emitted('start')?.[0]?.[0]).toEqual({
      provider: 'google',
      params: { redirect: '/billing?plan=pro', aff_code: 'AFF123' }
    })
  })

  it('does not show a divider or login action when Google is disabled', () => {
    const wrapper = mount(EmailOAuthButtons, { props: { googleEnabled: false } })

    expect(wrapper.find('button').exists()).toBe(false)
    expect(wrapper.text()).toBe('')
  })
})
