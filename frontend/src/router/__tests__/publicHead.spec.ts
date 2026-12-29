import { describe, expect, it } from 'vitest'
import { pages } from '@/__tests__/publicPageFixtures'
import { catalog as staticCatalog, pageTitle } from '@/content/catalog'
import { syncSearchHead } from '@/content/searchHead'
import { resolveRouteDocumentTitle } from '@/router/title'

describe('Sea Train search metadata', () => {
  it('uses the approved title for all homepage aliases and preserves other brands', () => {
    for (const path of ['/', '/home', '/index.html']) {
      const route = { name: 'Home', meta: { title: 'Home' }, path, params: {} }
      expect(resolveRouteDocumentTitle(route, '海上列车')).toBe('海上列车｜AI大模型拼车中转站｜GPT、Gemini、Claude 拼车')
      expect(resolveRouteDocumentTitle(route, 'Example')).toBe('Home - Example')
    }
  })

  it('does not identify hidden pages or put a private guide index in public breadcrumbs', () => {
    const article = pages.find(p => p.kind === 'article')!
    syncSearchHead(article.path, true, [article])
    const schema = JSON.parse(document.head.querySelector('script[type="application/ld+json"]')!.textContent!)
    expect(schema['@graph'][1].itemListElement.map((crumb: { item: string }) => crumb.item))
      .toEqual(['https://seatrainapi.com/', 'https://seatrainapi.com' + article.path])
    syncSearchHead(article.path, true)
    expect(document.head.querySelector('meta[name="robots"]')?.getAttribute('content')).toBe('noindex')
    expect(document.head.querySelector('meta[property="og:title"]')).toBeNull()
    expect(document.head.querySelector('script[data-search]')).toBeNull()
  })

  it('has a unique canonical address, title and description per page', () => {
    expect(staticCatalog).toHaveLength(5)
    const catalog = [...staticCatalog, ...pages]
    expect(catalog).toHaveLength(20)
    expect(pages.filter(page => page.kind === 'article')).toHaveLength(10)
    for (const values of [catalog.map(p => p.path), catalog.map(pageTitle), catalog.map(p => p.description)]) {
      expect(new Set(values).size).toBe(catalog.length)
    }
    for (const page of catalog) {
      syncSearchHead(page.path, true, pages)
      const { head } = document
      expect(head.querySelectorAll('[rel="canonical"]')).toHaveLength(1)
      expect(head.querySelector('link[rel="canonical"]')?.getAttribute('href')).toBe('https://seatrainapi.com' + page.path)
      expect(head.querySelector('meta[property="og:title"]')?.getAttribute('content')).toBe(pageTitle(page))
      expect(head.querySelector('meta[name="description"]')?.getAttribute('content')).toBe(page.description)
      expect(JSON.parse(head.querySelector('script[type="application/ld+json"]')?.textContent || '{}')['@context']).toBe('https://schema.org')
    }
    syncSearchHead('/login', true)
    expect(document.head.querySelector('[rel="canonical"]')).toBeNull()
    expect(document.head.querySelector('meta[name="robots"]')?.getAttribute('content')).toBe('noindex')
    syncSearchHead('/home', false)
    expect(document.head.querySelector('meta[property="og:title"]')).toBeNull()
  })
})
