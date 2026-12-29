import type { PublicPage } from '@/content/catalog'
import { apiClient } from './client'

export interface ManagedPage extends PublicPage {
  visible: boolean
}

export type PageUpdate = Pick<ManagedPage, 'path' | 'visible' | 'title' | 'description' | 'sections'>

const settingsPath = '/admin/settings/public-pages'

export async function getPublicPages(): Promise<PublicPage[]> {
  const { data } = await apiClient.get<{ pages: PublicPage[] }>('/home/public-pages')
  return data.pages
}

export async function getAdminPublicPages(): Promise<ManagedPage[]> {
  const { data } = await apiClient.get<{ pages: ManagedPage[] }>(settingsPath)
  return data.pages
}

export async function savePublicPage(page: PageUpdate): Promise<ManagedPage[]> {
  const { path, visible, title, description, sections } = page
  const { data } = await apiClient.put<{ pages: ManagedPage[] }>(settingsPath, {
    path, visible, title, description, sections
  })
  return data.pages
}
