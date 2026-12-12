import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useAnnouncementStore } from '../announcements'
import type { UserAnnouncement } from '@/types'

const { list, markRead, getVersion } = vi.hoisted(() => ({
  list: vi.fn(), markRead: vi.fn(), getVersion: vi.fn()
}))
vi.mock('@/api', () => ({ announcementsAPI: { list, markRead, getVersion } }))

const notice = (id: number): UserAnnouncement => ({
  id, title: `Notice ${id}`, content: 'Content', notify_mode: 'popup',
  created_at: '2026-09-18T00:00:00Z', updated_at: '2026-09-18T00:00:00Z'
})

function pendingList() {
  let resolve!: (value: UserAnnouncement[]) => void
  let reject!: (reason: Error) => void
  const promise = new Promise<UserAnnouncement[]>((res, rej) => { resolve = res; reject = rej })
  return { promise, resolve, reject }
}

beforeEach(() => {
  setActivePinia(createPinia())
  vi.resetAllMocks()
  vi.spyOn(console, 'error').mockImplementation(() => {})
})
afterEach(() => vi.restoreAllMocks())

describe('announcement fetch ownership', () => {
  it('does not restore announcements or popups after logout resets the store', async () => {
    const store = useAnnouncementStore()
    const old = pendingList()
    list.mockReturnValueOnce(old.promise)
    const request = store.fetchAnnouncements()
    store.reset()
    old.resolve([notice(1)])
    await request
    expect(store.announcements).toEqual([])
    expect(store.currentPopup).toBeNull()
    expect(store.loading).toBe(false)
  })

  it('keeps the new session loading when an old request finishes', async () => {
    const store = useAnnouncementStore()
    const old = pendingList()
    const current = pendingList()
    list.mockReturnValueOnce(old.promise).mockReturnValueOnce(current.promise)
    const oldRequest = store.fetchAnnouncements()
    store.reset()
    const currentRequest = store.fetchAnnouncements()
    old.resolve([])
    await oldRequest
    expect(store.loading).toBe(true)
    current.resolve([notice(2)])
    await currentRequest
    expect(store.announcements.map(a => a.id)).toEqual([2])
    expect(store.loading).toBe(false)
  })

  it('keeps the latest forced refresh when responses arrive out of order', async () => {
    const store = useAnnouncementStore()
    const old = pendingList()
    list.mockReturnValueOnce(old.promise).mockResolvedValueOnce([notice(2)])
    const oldRequest = store.fetchAnnouncements()
    await store.fetchAnnouncements(true)
    old.resolve([notice(1)])
    await oldRequest
    expect(store.announcements.map(a => a.id)).toEqual([2])
    expect(store.currentPopup?.id).toBe(2)
  })

  it('does not clear the new session throttle when an old request rejects', async () => {
    const store = useAnnouncementStore()
    const old = pendingList()
    list.mockReturnValueOnce(old.promise).mockResolvedValue([notice(2)])
    const oldRequest = store.fetchAnnouncements()
    store.reset()
    await store.fetchAnnouncements()
    old.reject(new Error('old request failed'))
    await oldRequest
    await store.fetchAnnouncements()
    expect(list).toHaveBeenCalledTimes(2)
    expect(store.announcements.map(a => a.id)).toEqual([2])
  })

  it('still retries a failed current request', async () => {
    const store = useAnnouncementStore()
    list.mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce([notice(1)])
    await store.fetchAnnouncements()
    await store.fetchAnnouncements()
    expect(list).toHaveBeenCalledTimes(2)
    expect(store.currentPopup?.id).toBe(1)
  })

  it('still throttles ordinary concurrent fetches', async () => {
    const store = useAnnouncementStore()
    const current = pendingList()
    list.mockReturnValueOnce(current.promise)
    const request = store.fetchAnnouncements()
    await store.fetchAnnouncements()
    expect(list).toHaveBeenCalledTimes(1)
    expect(store.loading).toBe(true)
    current.resolve([])
    await request
    expect(store.loading).toBe(false)
  })
})

describe('announcement visibility and popup expiry', () => {
  const expiring = (id: number, ms: number) => ({
    ...notice(id), ends_at: new Date(Date.now() + ms).toISOString()
  })

  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-09-18T12:00:00Z'))
  })
  afterEach(() => {
    useAnnouncementStore().reset()
    vi.useRealTimers()
  })

  it('reconciles the current and queued popups against the full refreshed list', async () => {
    const store = useAnnouncementStore()
    const silent = Array.from({ length: 20 }, (_, i) => ({ ...notice(100 + i), notify_mode: 'silent' }))
    list.mockResolvedValueOnce([notice(1), notice(2), notice(3)])
      .mockResolvedValueOnce([...silent, expiring(1, 100), notice(3)])
    await store.fetchAnnouncements()
    await store.fetchAnnouncements(true)
    expect(store.announcements).toHaveLength(20)
    expect(store.currentPopup?.id).toBe(1)
    getVersion.mockResolvedValue({ version: 'v1', unread_count: 22 })
    await store.checkForUpdates()
    vi.advanceTimersByTime(100)
    expect(store.currentPopup?.id).toBe(3)
    expect(list).toHaveBeenCalledTimes(2)

    list.mockResolvedValueOnce([])
    await store.fetchAnnouncements(true)
    expect(store.currentPopup).toBeNull()
    expect(markRead).not.toHaveBeenCalled()
  })

  it('removes expired items at the deadline and advances without marking them read or refetching', async () => {
    const store = useAnnouncementStore()
    list.mockResolvedValueOnce([expiring(1, 0), expiring(2, 200), expiring(3, 100), expiring(4, 300)])
    await store.fetchAnnouncements()
    expect(store.unreadCount).toBe(3)
    vi.advanceTimersByTime(199)
    expect(store.currentPopup?.id).toBe(2)
    expect(store.unreadCount).toBe(2)
    vi.advanceTimersByTime(1)
    expect(store.currentPopup?.id).toBe(4)
    vi.advanceTimersByTime(100)
    expect(store.announcements).toEqual([])
    expect(store.currentPopup).toBeNull()
    expect(vi.getTimerCount()).toBe(0)
    expect(markRead).not.toHaveBeenCalled()
    expect(list).toHaveBeenCalledTimes(1)
  })

  it('preserves the dismissal delay across a refresh and skips a queued expiry', async () => {
    const store = useAnnouncementStore()
    list.mockResolvedValueOnce([notice(1), notice(2)])
      .mockResolvedValueOnce([expiring(2, 100), notice(3), notice(4)])
    await store.fetchAnnouncements()
    await store.dismissPopup()
    await store.fetchAnnouncements(true)
    vi.advanceTimersByTime(299)
    expect(store.currentPopup).toBeNull()
    vi.advanceTimersByTime(1)
    expect(store.currentPopup?.id).toBe(3)
    expect(markRead.mock.calls).toEqual([[1]])
  })

  it('replaces stale timers and cancels expiry and dismissal on identity changes', async () => {
    const store = useAnnouncementStore()
    list.mockResolvedValueOnce([expiring(1, 50)])
      .mockResolvedValueOnce([expiring(1, 500), notice(2)])
      .mockResolvedValueOnce([notice(3)])
    await store.fetchAnnouncements()
    await store.fetchAnnouncements(true)
    vi.advanceTimersByTime(50)
    expect(store.currentPopup?.id).toBe(1)
    await store.dismissPopup()
    store.setIdentity(42)
    expect(vi.getTimerCount()).toBe(0)
    await store.fetchAnnouncements()
    vi.advanceTimersByTime(500)
    expect(store.currentPopup?.id).toBe(3)
  })

  it('bounds long delays and ignores invalid dates without a timer loop', async () => {
    const store = useAnnouncementStore()
    const limit = 2_147_483_647
    list.mockResolvedValueOnce([expiring(1, limit + 100), { ...notice(2), ends_at: 'invalid' }])
    await store.fetchAnnouncements()
    vi.advanceTimersByTime(limit)
    expect(store.currentPopup?.id).toBe(1)
    vi.advanceTimersByTime(100)
    expect(store.currentPopup?.id).toBe(2)
    expect(vi.getTimerCount()).toBe(0)
    expect(list).toHaveBeenCalledTimes(1)
  })
})
