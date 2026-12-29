import { describe, expect, it, vi } from 'vitest'
import { getAdminPublicPages, getPublicPages, savePublicPage } from '@/api/publicPages'

const apiClient = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn() }))
vi.mock('@/api/client', () => ({ apiClient }))

describe('page permissions API', () => {
  it('keeps drafts on the authenticated endpoint and sends only editable fields', async () => {
    const page = {
      path: '/guides', kind: 'index', title: 'Guide index', description: 'Summary', sections: [],
      updated: '2026-12-01', related: ['/about'], visible: false
    }
    apiClient.get.mockResolvedValueOnce({ data: { pages: [] } }).mockResolvedValueOnce({ data: { pages: [page] } })
    apiClient.put.mockResolvedValueOnce({ data: { pages: [page] } })
    expect(await getPublicPages()).toEqual([])
    expect(apiClient.get).toHaveBeenNthCalledWith(1, '/home/public-pages')
    expect(await getAdminPublicPages()).toEqual([page])
    expect(apiClient.get).toHaveBeenNthCalledWith(2, '/admin/settings/public-pages')
    expect(await savePublicPage(page)).toEqual([page])
    expect(apiClient.put).toHaveBeenCalledWith('/admin/settings/public-pages', {
      path: '/guides', visible: false, title: 'Guide index', description: 'Summary', sections: []
    })
  })
})
