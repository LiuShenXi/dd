import { sanitizeUrl } from '@/utils/url'

export const DEFAULT_SITE_NAME = '水上列车'
export const DEFAULT_SITE_NAME_EN = 'Sea Train'
export const DEFAULT_SITE_SUBTITLE = 'Subscription to API Conversion Platform'

const BUILT_IN_SITE_NAMES = new Set([
  DEFAULT_SITE_NAME,
  '海上列车',
  'Sea Train',
  'Water Train',
])

const BUILT_IN_SITE_SUBTITLES = new Set([
  DEFAULT_SITE_SUBTITLE,
  'AI API Gateway Platform',
])

export function isBuiltInSiteName(configuredName: string | null | undefined): boolean {
  const name = configuredName?.trim()
  return !name || BUILT_IN_SITE_NAMES.has(name)
}

export function resolveSiteName(
  configuredName: string | null | undefined,
  locale = 'en',
  localizedDefault = '',
): string {
  const name = configuredName?.trim() || ''
  if (!isBuiltInSiteName(name)) {
    return name
  }

  const translated = localizedDefault.trim()
  if (translated && translated !== 'common.siteName') {
    return translated
  }

  return locale.toLowerCase().startsWith('zh') ? '海上列车' : DEFAULT_SITE_NAME_EN
}

export function resolveSiteSubtitle(
  configuredSubtitle: string | null | undefined,
  locale = 'en',
  localizedDefault = '',
): string {
  const subtitle = configuredSubtitle?.trim() || ''
  if (subtitle && !BUILT_IN_SITE_SUBTITLES.has(subtitle)) {
    return subtitle
  }

  const translated = localizedDefault.trim()
  if (translated && translated !== 'common.siteSubtitle') {
    return translated
  }

  return locale.toLowerCase().startsWith('zh') ? 'AI 订阅转 API 平台' : DEFAULT_SITE_SUBTITLE
}

export function updateFavicon(logoUrl: string): void {
  const sanitizedLogoUrl = sanitizeUrl(logoUrl, {
    allowRelative: true,
    allowDataUrl: true,
  })
  if (!sanitizedLogoUrl) {
    return
  }

  let link = document.querySelector<HTMLLinkElement>('link[rel="icon"]')
  if (!link) {
    link = document.createElement('link')
    link.rel = 'icon'
    document.head.appendChild(link)
  }

  link.type = sanitizedLogoUrl.endsWith('.svg') ? 'image/svg+xml' : 'image/x-icon'
  link.href = sanitizedLogoUrl
}
