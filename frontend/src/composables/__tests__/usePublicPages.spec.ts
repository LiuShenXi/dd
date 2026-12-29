import { effectScope, nextTick, reactive, ref } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { expect, it, vi } from 'vitest'
import { drafts, pages } from '@/__tests__/publicPageFixtures'
import { deferred } from '@/__tests__/subscriptionQuotaFixtures'
import { getAdminPublicPages, getPublicPages } from '@/api/publicPages'
import { usePublicPages } from '../usePublicPages'

const auth = reactive({ isAuthenticated: true, isAdmin: true, user: { id: 1 } })
vi.mock('@/stores', () => ({ useAuthStore: () => auth }))
vi.mock('@/api/publicPages', () => ({ getAdminPublicPages: vi.fn(), getPublicPages: vi.fn() }))

it('discards private previews and in-flight admin responses on a session change', async () => {
  const pending = deferred<typeof drafts>()
  vi.mocked(getAdminPublicPages).mockResolvedValueOnce(drafts).mockReturnValueOnce(pending.promise)
  vi.mocked(getPublicPages).mockResolvedValue([pages[0]])
  const scope = effectScope()
  const state = scope.run(() => usePublicPages(ref(true)))!
  try {
    await flushPromises()
    expect(state.pages.value).toHaveLength(15)
    expect(state.published.value).toHaveLength(0)
    auth.user.id = 2
    await nextTick()
    expect(state.pages.value).toEqual([])
    auth.isAdmin = false
    await flushPromises()
    expect(getAdminPublicPages).toHaveBeenCalledTimes(2)
    pending.resolve(drafts)
    await flushPromises()
    expect(state.pages.value).toEqual([pages[0]])
  } finally {
    scope.stop()
  }
})
