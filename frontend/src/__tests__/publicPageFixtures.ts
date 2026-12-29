// Tests exercise the real backend template inventory without shipping it to browsers.
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import type { PublicPage } from '@/content/catalog'

export const pages: PublicPage[] = JSON.parse(
  readFileSync(resolve('../backend/internal/service/publicPages.json'), 'utf8')
)
export const drafts = pages.map(page => ({ ...page, visible: false }))
