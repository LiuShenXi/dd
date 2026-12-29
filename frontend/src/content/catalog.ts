import site from './site.json'

export interface PublicPage {
  path: string
  kind: string
  title: string
  description: string
  updated: string
  sections: { heading: string; paragraphs: string[]; steps?: string[] }[]
  related: string[]
}

// Only the home and product pages are static. Editorial copy lives behind
// the server's publication check and must never enter a browser bundle.
export const catalog = site.pages
export type Page = typeof catalog[number] | PublicPage
export const mainLinks = ['pricing', 'guides', 'faq']
export const footerLinks = ['updates', 'about']

export function pageForPath(path: string, pages: PublicPage[] = []): Page | undefined {
  path = path.replace(/\/$/, '') || '/'
  const key = path === '/home' || path === '/index.html' ? '/' : path
  return catalog.find(page => page.path === key) ?? pages.find(page => page.path === key)
}

// This module is also loaded by Vite's Node build, so keep it free of app imports.
export function isSeaTrainPublicSite(settings?: {
  site_name?: string
  home_content?: string
  compact_home_enabled?: boolean
  backend_mode_enabled?: boolean
} | null): boolean {
  return settings?.site_name === site.brand && !settings.backend_mode_enabled &&
    !settings.compact_home_enabled && !settings.home_content?.trim()
}

export function pageTitle(page: Page): string {
  return page.title.includes(site.brand) ? page.title : page.title + '｜' + site.brand
}
