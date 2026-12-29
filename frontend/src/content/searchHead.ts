import { pageForPath, pageTitle, type Page, type PublicPage } from './catalog'
import site from './site.json'

function structuredData(page: Page, pages: PublicPage[]) {
  const url = site.origin + page.path
  if (page.kind === 'home') {
    return { '@context': 'https://schema.org', '@type': 'WebSite', name: site.brand, url }
  }
  const index = page.kind === 'article' && pageForPath('/guides', pages)
  const crumbs = [pageForPath('/'), ...(index ? [index] : []), page]
  return {
    '@context': 'https://schema.org',
    '@graph': [
      {
        '@type': page.kind === 'article' ? 'Article' : page.kind === 'plan' ? 'Service' : 'WebPage',
        name: page.title, description: page.description, url, image: site.origin + site.image,
        ...('updated' in page && { dateModified: page.updated }),
        ...(page.kind === 'article' && {
          headline: page.title, author: { '@type': 'Organization', name: site.brand, url: site.origin + '/' },
        }),
      },
      {
        '@type': 'BreadcrumbList',
        itemListElement: crumbs.map((item, index) => ({
          '@type': 'ListItem', position: index + 1, name: index ? item?.title : site.brand,
          item: site.origin + item?.path,
        })),
      },
    ],
  }
}

export function searchHead(page: Page, pages: PublicPage[] = []) {
  const title = pageTitle(page)
  const canonical = site.origin + page.path
  return {
    title, canonical,
    properties: {
      'og:site_name': site.brand, 'og:title': title, 'og:description': page.description,
      'og:url': canonical, 'og:type': page.kind === 'article' ? 'article' : 'website',
      'og:image': site.origin + site.image, 'og:image:alt': site.brand, 'og:locale': 'zh_CN',
    },
    schema: structuredData(page, pages),
  }
}

// The Go renderer writes these same fields on first paint. Remove only our own
// tags on client navigation, including when leaving a guide for a private view.
export function syncSearchHead(path: string, enabled: boolean, pages: PublicPage[] = []) {
  const page = enabled ? pageForPath(path, pages) : undefined
  const head = document.head
  const initial = head.querySelector<HTMLLinkElement>('link[data-search][rel="canonical"]')
  if (page && !('updated' in page) && initial?.href === site.origin + page.path) return
  head.querySelectorAll('[data-search]').forEach(el => el.remove())
  function tag(name: string, attrs: Record<string, string>, text?: string) {
    const node = document.createElement(name)
    node.setAttribute('data-search', '')
    Object.entries(attrs).forEach(([key, value]) => node.setAttribute(key, value))
    if (text) node.textContent = text
    head.append(node)
  }
  if (!page) {
    tag('meta', { name: 'robots', content: 'noindex' })
    return
  }
  const { canonical, properties, schema } = searchHead(page)
  tag('link', { rel: 'canonical', href: canonical })
  tag('meta', { name: 'description', content: page.description })
  for (const [property, content] of Object.entries(properties)) tag('meta', { property, content })
  tag('script', { type: 'application/ld+json' }, JSON.stringify(schema))
}
