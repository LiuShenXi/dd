import { beforeEach, describe, expect, it } from 'vitest'
import { resolveSiteName, resolveSiteSubtitle, updateFavicon } from '@/utils/branding'

describe('localized branding', () => {
  it('translates the built-in Chinese brand for English users', () => {
    expect(resolveSiteName('海上列车', 'en')).toBe('Sea Train')
    expect(resolveSiteName('水上列车', 'en')).toBe('Sea Train')
  })

  it('keeps custom branding unchanged', () => {
    expect(resolveSiteName('My Gateway', 'en')).toBe('My Gateway')
    expect(resolveSiteSubtitle('My API service', 'zh')).toBe('My API service')
  })

  it('localizes built-in subtitle defaults', () => {
    expect(resolveSiteSubtitle('Subscription to API Conversion Platform', 'zh')).toBe('AI 订阅转 API 平台')
    expect(resolveSiteSubtitle('', 'en')).toBe('Subscription to API Conversion Platform')
  })
})

describe('updateFavicon', () => {
  beforeEach(() => {
    document.head.innerHTML = '<link rel="icon" href="/logo.svg">'
  })

  it('replaces the default favicon with the configured logo', () => {
    updateFavicon('https://example.com/custom-logo.png')

    const link = document.querySelector<HTMLLinkElement>('link[rel="icon"]')
    expect(link?.href).toBe('https://example.com/custom-logo.png')
  })

  it('ignores unsafe logo URLs', () => {
    updateFavicon('javascript:alert(1)')

    const link = document.querySelector<HTMLLinkElement>('link[rel="icon"]')
    expect(link?.getAttribute('href')).toBe('/logo.svg')
  })
})
